// Package database lists, creates and drops MariaDB/MySQL, PostgreSQL and
// MongoDB databases through their command line clients on the server. Statements
// that carry a password go on stdin, so they are neither in the audit log
// nor in a shell history.
package database

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/desktop"
	"davish/internal/shellx"
	"davish/internal/store"
	"davish/internal/sudo"
)

// app is the name commands are recorded under in the audit log.
const app = "database"

// Engines.
const (
	MySQL    = "mysql" // MariaDB or MySQL
	Postgres = "postgres"
)

// Runner runs a command on a server and records it in the audit log.
type Runner interface {
	RunInput(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error)
}

// Service talks to the database servers of each server.
type Service struct {
	run  Runner
	root Root
	// reveal shows an exported file (UseReveal).
	reveal func(ctx context.Context, path string) error
	mu     sync.Mutex
	// access is the prefix that worked last, per server and engine.
	access map[string][]string
	// mongo is each server's MongoDB connection string as read from
	// logins; "" when it has none.
	mongo  map[string]string
	logins Logins
	// cancelExport stops the export running, if any (one at a time).
	cancelExport context.CancelFunc
	// exported holds the files this run's exports wrote; only those can be
	// shown or revealed afterwards.
	exported map[string]bool
	// files saves exports on the server; nil until UseServerFiles.
	files ServerFiles
}

// Logins keeps MongoDB connection strings between runs: the OS keychain
// (store.Secrets).
type Logins interface {
	Get(serverID string, kind store.SecretKind) (string, error)
	Set(serverID string, kind store.SecretKind, value string) error
	Delete(serverID string, kind store.SecretKind) error
}

// UseLogins keeps connection strings in l.
func (s *Service) UseLogins(l Logins) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logins = l
}

// New creates the service.
func New(run Runner) *Service {
	return &Service{run: run, reveal: desktop.Reveal, access: map[string][]string{}, mongo: map[string]string{}}
}

// DB is one database.
type DB struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	// Collections is MongoDB's count of collections.
	Collections int `json:"collections,omitempty"`
}

// Engine is what one database server holds.
type Engine struct {
	Kind      string `json:"kind"`
	Installed bool   `json:"installed"`
	// NeedsRoot is set when only root may connect and sudo asks for a
	// password; Terminal then opens the client.
	NeedsRoot bool `json:"needsRoot"`
	// AskSudo is set with NeedsRoot when sudo would let the user in once
	// given the session's password: the UI offers to ask (ADR 0018).
	AskSudo bool `json:"askSudo,omitempty"`
	// NeedsAuth is set when MongoDB wants a login Davish does not have.
	NeedsAuth bool `json:"needsAuth,omitempty"`
	// Container is set when the engine only answers as root but the server
	// has no such system user: PostgreSQL that runs in a container, whose
	// peer login lives inside it and is reached with docker exec, not with
	// sudo -u postgres (#676).
	Container bool `json:"container,omitempty"`
	// Via names the container the engine is reached in, with docker exec
	// (#676); "" for a server installed on the host. Dump and restore are
	// not offered there.
	Via string `json:"via,omitempty"`
	// Login is the connection string in use, its password masked.
	Login  string `json:"login,omitempty"`
	Client string `json:"client"`
	DBs    []DB   `json:"dbs"`
	Error  string `json:"error,omitempty"`
}

// How each engine's client is reached: as the user, then through sudo
// without a password. PostgreSQL's admin is the postgres system user.
var prefixes = map[string][][]string{
	MySQL:    {{}, {"sudo", "-n"}},
	Postgres: {{"runuser", "-u", "postgres", "--"}, {"sudo", "-n", "-u", "postgres"}},
}

// psql's -0 ends each row with a zero byte, the one character a name
// cannot hold; mysql --batch escapes tabs and newlines in a value.
var clients = map[string][]string{
	MySQL:    {"mysql", "--batch", "--skip-column-names"},
	Postgres: {"psql", "-X", "-q", "-At", "-0", "-v", "ON_ERROR_STOP=1", "-d", "postgres"},
}

// listSQL gives one database per row. PostgreSQL's row is the size, a
// unit separator, then the name, whatever it holds, up to the zero byte.
var listSQL = map[string]string{
	MySQL: `SELECT s.schema_name, COALESCE(SUM(t.data_length + t.index_length), 0)
FROM information_schema.schemata s LEFT JOIN information_schema.tables t ON t.table_schema = s.schema_name
WHERE s.schema_name NOT IN ('information_schema', 'performance_schema', 'mysql', 'sys')
GROUP BY s.schema_name;`,
	Postgres: `SELECT pg_database_size(datname) || chr(31) || datname FROM pg_database
WHERE NOT datistemplate AND datname <> 'postgres';`,
}

var parsers = map[string]func(string) []DB{MySQL: parseList, Postgres: parsePostgres}

func line(prefix []string, kind string) string {
	return lineWith(prefix, clients[kind])
}

func lineWith(prefix, client []string) string {
	args := append(append([]string{}, prefix...), client...)
	return shellx.Cmd(args[0], args[1:]...).String()
}

// exec runs sql with kind's client, trying each way in until one gets in.
func (s *Service) exec(ctx context.Context, serverID, kind, sql string) (audit.Result, error) {
	return s.execClient(ctx, serverID, kind, clients[kind], sql)
}

// execClient is exec with the client's command line given: the same ways in,
// remembered the same way.
func (s *Service) execClient(ctx context.Context, serverID, kind string, client []string, sql string) (audit.Result, error) {
	key := serverID + "/" + kind
	s.mu.Lock()
	known := s.access[key]
	s.mu.Unlock()
	tries := s.tries(kind)
	if known != nil {
		tries = [][]string{known}
	} else if kind == Postgres {
		// No postgres user on the server and one PostgreSQL container:
		// sudo -u postgres leads nowhere, docker exec does (#676).
		if p := s.containerWay(ctx, serverID); p != nil {
			tries = [][]string{p}
		}
	}
	var last audit.Result
	missing := true
	for _, p := range tries {
		var res audit.Result
		var err error
		if isRoot(p) {
			// The SQL goes in on stdin after sudo's password line, if any.
			res, err = s.root.Run(ctx, serverID, app, lineWith(rootPrefixes[kind], client), []byte(sql))
			if codeOf(err) == apperr.CmdNeedsRoot {
				continue
			}
		} else {
			res, err = s.run.RunInput(ctx, serverID, app, lineWith(p, client), []byte(sql))
		}
		if err != nil {
			return res, err
		}
		if res.Exit == 127 {
			continue
		}
		missing = false
		if res.Exit == 0 {
			s.mu.Lock()
			s.access[key] = p
			s.mu.Unlock()
			return res, nil
		}
		last = res
		if !denied(string(res.Stderr)) {
			return res, sqlError(res)
		}
	}
	s.mu.Lock()
	delete(s.access, key)
	s.mu.Unlock()
	if missing {
		return last, apperr.New(apperr.CmdMissing, kind+" is not installed")
	}
	return last, apperr.New(apperr.CmdNeedsRoot, "only root may connect")
}

// denied tells a refused login or sudo from an error in the statement.
func denied(out string) bool {
	for _, s := range []string{"Access denied", "password is required", "non-root", "runuser:", "sudo:", "Permission denied", "not allowed", "must be root", "Peer authentication failed", "role \"", "Operation not permitted", "can't connect", "Can't connect", "No such file", "No such container", "is not running"} {
		if strings.Contains(out, s) {
			return true
		}
	}
	return false
}

func sqlError(res audit.Result) error {
	msg := strings.TrimSpace(string(res.Stderr))
	if i := strings.IndexByte(msg, '\n'); i > 0 {
		msg = msg[:i]
	}
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return apperr.New(apperr.CmdFailed, msg)
}

// List reads every engine the server has.
func (s *Service) List(ctx context.Context, serverID string) ([]Engine, error) {
	var out []Engine
	for _, kind := range []string{MySQL, Postgres} {
		e := Engine{Kind: kind, DBs: []DB{}, Client: rootClient(kind)}
		res, err := s.exec(ctx, serverID, kind, listSQL[kind])
		switch {
		case err == nil:
			e.Installed = true
			e.DBs = parsers[kind](string(res.Stdout))
			if c := s.containerIn(serverID, kind); c != nil {
				e.Via, e.Client = containerOf(c), containerClient(c)
			}
		case codeOf(err) == apperr.CmdMissing:
		case (codeOf(err) == apperr.CmdNeedsRoot || codeOf(err) == apperr.SudoPasswordRequired ||
			codeOf(err) == apperr.SudoPasswordWrong) && s.inContainer(ctx, serverID, kind):
			// No postgres system user to become, and something answers on the
			// engine's port: the server runs in a container Davish could not
			// reach (two of them, another image, a docker that wants a
			// password), and sudo -u postgres would send the person nowhere.
			e.Installed, e.Container, e.Client = true, true, ""
		case codeOf(err) == apperr.CmdNeedsRoot:
			e.Installed, e.NeedsRoot = true, true
		case codeOf(err) == apperr.SudoPasswordRequired || codeOf(err) == apperr.SudoPasswordWrong:
			// Only offered to who may well use sudo.
			e.Installed, e.NeedsRoot = true, true
			if st, err := s.root.State(ctx, serverID); err == nil && st == sudo.Password {
				e.AskSudo = true
			}
		default:
			if ctx.Err() != nil {
				return nil, err
			}
			e.Installed, e.Error = true, err.Error()
		}
		out = append(out, e)
	}
	m := s.listMongo(ctx, serverID)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return append(out, m), nil
}

// containerProbe asks whether adminUser exists on the server and whether the
// engine's port is listening. A server installed from packages has the user;
// one in a container answers on the port and has no user at all (#676).
var containerProbe = map[string]string{
	Postgres: `echo USER; getent passwd postgres >/dev/null 2>&1 && echo yes || echo no; ` +
		`echo PORT; (ss -ltn 2>/dev/null || netstat -ltn 2>/dev/null) | grep -c ':5432 '`,
	MySQL: `echo USER; getent passwd mysql >/dev/null 2>&1 && echo yes || echo no; ` +
		`echo PORT; (ss -ltn 2>/dev/null || netstat -ltn 2>/dev/null) | grep -c ':3306 '`,
}

// inContainer tells whether the engine answers on its port while the system
// user that owns a package install does not exist.
func (s *Service) inContainer(ctx context.Context, serverID, kind string) bool {
	line, ok := containerProbe[kind]
	if !ok {
		return false
	}
	res, err := s.run.RunInput(ctx, serverID, app, line, nil)
	if err != nil {
		return false
	}
	var user, port string
	field := ""
	for _, l := range strings.Split(string(res.Stdout), "\n") {
		l = strings.TrimSpace(l)
		switch l {
		case "USER", "PORT":
			field = strings.ToLower(l)
		case "":
		default:
			switch field {
			case "user":
				user = l
			case "port":
				port = l
			}
		}
	}
	// Port must have answered with a count that is not zero: an empty
	// answer means nothing was listening, not a container.
	return user == "no" && port != "" && port != "0"
}

// containerIn is the way in that worked last for kind when it runs in a
// container, else nil.
func (s *Service) containerIn(serverID, kind string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.access[serverID+"/"+kind]; containerOf(p) != "" {
		return p
	}
	return nil
}

func codeOf(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// rootClient opens kind's client as its admin, for a terminal.
func rootClient(kind string) string {
	if kind == Postgres {
		return "sudo -u postgres psql"
	}
	return "sudo mysql"
}

// parseList reads mysql's "name<TAB>size" lines.
func parseList(out string) []DB {
	dbs := []DB{}
	for l := range strings.Lines(out) {
		l = strings.TrimRight(l, "\r\n")
		name, size, ok := strings.Cut(l, "\t")
		if !ok || name == "" {
			continue
		}
		n, _ := strconv.ParseInt(strings.TrimSpace(size), 10, 64)
		dbs = append(dbs, DB{Name: name, Size: n})
	}
	return sortDBs(dbs)
}

// parsePostgres reads psql's "size<US>name" rows, each ended by a zero
// byte. The name is everything after the first separator, so a separator,
// newline or | in it stays in it; safeName then keeps such a name from
// Drop and Dump.
func parsePostgres(out string) []DB {
	dbs := []DB{}
	for row := range strings.SplitSeq(out, "\x00") {
		size, name, ok := strings.Cut(row, "\x1f")
		n, err := strconv.ParseInt(size, 10, 64)
		if !ok || err != nil || name == "" {
			continue
		}
		dbs = append(dbs, DB{Name: name, Size: n})
	}
	return sortDBs(dbs)
}

func sortDBs(dbs []DB) []DB {
	sort.Slice(dbs, func(i, j int) bool { return dbs[i].Name < dbs[j].Name })
	return dbs
}

// ident is a database or user name Davish creates: plain enough to need no
// quoting in either engine.
var ident = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// CreateResult is a new database's login, shown once and never stored.
type CreateResult struct {
	Database string `json:"database"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// CreateSQL is the statement that makes database and its user, with the
// password masked, for the preview.
func CreateSQL(kind, db, user string) (string, error) {
	return createSQL(kind, db, user, "••••••••")
}

func createSQL(kind, db, user, pw string) (string, error) {
	if !ident.MatchString(db) || !ident.MatchString(user) {
		return "", apperr.New(apperr.InvalidInput, "names are lowercase letters, digits and _")
	}
	switch kind {
	case MySQL:
		return "CREATE DATABASE `" + db + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;\n" +
			"CREATE USER '" + user + "'@'localhost' IDENTIFIED BY '" + pw + "';\n" +
			"GRANT ALL PRIVILEGES ON `" + db + "`.* TO '" + user + "'@'localhost';\n" +
			"FLUSH PRIVILEGES;\n", nil
	case Postgres:
		return `CREATE USER "` + user + `" WITH PASSWORD '` + pw + "';\n" +
			`CREATE DATABASE "` + db + `" OWNER "` + user + "\";\n", nil
	case Mongo:
		return mongoCreate(db, user, pw), nil
	}
	return "", apperr.New(apperr.InvalidInput, "unknown engine")
}

const pwChars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func password() (string, error) {
	b := make([]byte, 24)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(pwChars))))
		if err != nil {
			return "", err
		}
		b[i] = pwChars[n.Int64()]
	}
	return string(b), nil
}

// Create makes db and user with a random password, returned only here.
func (s *Service) Create(ctx context.Context, serverID, kind, db, user string) (CreateResult, error) {
	if s.containerIn(serverID, kind) != nil {
		return CreateResult{}, errReadOnlyContainer
	}
	pw, err := password()
	if err != nil {
		return CreateResult{}, err
	}
	sql, err := createSQL(kind, db, user, pw)
	if err != nil {
		return CreateResult{}, err
	}
	if kind == Mongo {
		_, err = s.runMongo(ctx, serverID, s.mongoURI(serverID), mongoCreateJS(db, user, pw))
		if err != nil {
			return CreateResult{}, err
		}
		return CreateResult{Database: db, User: user, Password: pw}, nil
	}
	if _, err := s.exec(ctx, serverID, kind, sql); err != nil {
		return CreateResult{}, err
	}
	return CreateResult{Database: db, User: user, Password: pw}, nil
}

// safeName accepts an existing database's name that can be quoted
// safely: Davish may not have created it, so it is less strict than ident.
//
// It may not start with a dash: a name goes to mysqldump and pg_dump as an
// argument, and "-Ar<file>" would be read as options, dumping every database
// into a file in the user's home.
var safeName = regexp.MustCompile(`^[A-Za-z0-9_$][A-Za-z0-9_$.-]{0,63}$`)

// systemDatabases are the ones the lists hide: the engine needs them to
// run, so a drop of one is refused even if a caller asks for it.
var systemDatabases = map[string][]string{
	MySQL:    {"information_schema", "performance_schema", "mysql", "sys"},
	Postgres: {"postgres", "template0", "template1"},
	Mongo:    {"admin", "config", "local"},
}

// DropSQL is the statement that deletes db, for the confirmation.
func DropSQL(kind, db string) (string, error) {
	if !safeName.MatchString(db) {
		return "", apperr.New(apperr.InvalidInput, "not a database name")
	}
	if slices.Contains(systemDatabases[kind], strings.ToLower(db)) {
		return "", apperr.New(apperr.DBSystem, "a system database cannot be dropped")
	}
	switch kind {
	case MySQL:
		return "DROP DATABASE `" + db + "`;", nil
	case Postgres:
		return `DROP DATABASE "` + db + `";`, nil
	case Mongo:
		return mongoDrop(db), nil
	}
	return "", apperr.New(apperr.InvalidInput, "unknown engine")
}

// Drop runs sql, which must be what DropSQL gives for db.
func (s *Service) Drop(ctx context.Context, serverID, kind, db, sql string) error {
	if s.containerIn(serverID, kind) != nil {
		return errReadOnlyContainer
	}
	want, err := DropSQL(kind, db)
	if err != nil {
		return err
	}
	if want != sql {
		return apperr.New(apperr.FSStale, "the statement changed since it was confirmed")
	}
	if kind == Mongo {
		_, err = s.runMongo(ctx, serverID, s.mongoURI(serverID), mongoDropJS(db))
		return err
	}
	_, err = s.exec(ctx, serverID, kind, sql)
	return err
}
