package database

import (
	"context"
	"path"
	"regexp"
	"strings"
	"time"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// dumpDir is where dumps go, in the user's home.
const dumpDir = `"$HOME/db-backups"`

var dumpTools = map[string][]string{
	MySQL:    {"mysqldump", "--single-transaction", "--routines", "--triggers"},
	Postgres: {"pg_dump", "--no-owner"},
}

// way returns the prefix that reaches kind's client, finding it once.
func (s *Service) way(ctx context.Context, serverID, kind string) ([]string, error) {
	key := serverID + "/" + kind
	s.mu.Lock()
	p, ok := s.access[key]
	s.mu.Unlock()
	if ok {
		return p, nil
	}
	if _, err := s.exec(ctx, serverID, kind, "SELECT 1;"); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.access[key], nil
}

// errInContainer refuses a dump or a restore of PostgreSQL in a container,
// and errReadOnlyContainer a new database or a drop there: Davish only reads
// a database it reaches through docker exec for now (#676).
var (
	errInContainer       = apperr.New(apperr.InvalidInput, "dump and restore do not work for a database in a container yet")
	errReadOnlyContainer = apperr.New(apperr.InvalidInput, "Davish only reads a database in a container for now")
)

func withPrefix(prefix []string, args ...string) string {
	all := append(append([]string{}, prefix...), args...)
	return shellx.Cmd(all[0], all[1:]...).String()
}

// dumpLine writes db to dumpDir/<db>-<stamp>.sql, compresses it, and
// prints the file's path. The dump goes to a file before gzip, since sh
// has no pipefail and a failed dump must not leave a good-looking file.
func dumpLine(prefix []string, kind, db, stamp string) string {
	return dumpLineWith(withPrefix(prefix, dumpArgs(kind, db)...), db, stamp)
}

// dumpArgs is the dump tool and its options, then the database after "--",
// so a name is never read as an option.
func dumpArgs(kind, db string) []string {
	return append(append(append([]string{}, dumpTools[kind]...), "--"), db)
}

// dumpLineWith is dumpLine with the dump tool's own line.
func dumpLineWith(tool, db, stamp string) string {
	f := `"$HOME/db-backups/"` + shellx.Quote(db+"-"+stamp+".sql")
	return "mkdir -p " + dumpDir + " && " + tool + " > " + f +
		" && gzip -- " + f + " && echo " + f + ".gz"
}

// Dump writes db to a compressed file in ~/db-backups and returns its path.
func (s *Service) Dump(ctx context.Context, serverID, kind, db string) (string, error) {
	if !safeName.MatchString(db) {
		return "", apperr.New(apperr.InvalidInput, "not a database name")
	}
	if kind == Mongo {
		return s.dumpMongo(ctx, serverID, db)
	}
	if _, ok := dumpTools[kind]; !ok {
		return "", apperr.New(apperr.InvalidInput, "unknown engine")
	}
	prefix, err := s.way(ctx, serverID, kind)
	if err != nil {
		return "", err
	}
	if containerOf(prefix) != "" {
		return "", errInContainer
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	line, in := dumpLine(prefix, kind, db, stamp), []byte(nil)
	if isRoot(prefix) {
		// The dump tool runs as root; the file is the user's, in their
		// home, written by their own shell.
		root, pw, err := s.rootLine(ctx, serverID, kind, dumpArgs(kind, db)...)
		if err != nil {
			return "", err
		}
		defer wipe(pw)
		line, in = dumpLineWith(root, db, stamp), pw
	}
	res, err := s.run.RunInput(ctx, serverID, app, line, in)
	if err != nil {
		return "", err
	}
	if res.Exit != 0 {
		return "", sqlError(res)
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// Dumps lists the dumps of kind's db in ~/db-backups, newest first.
func (s *Service) Dumps(ctx context.Context, serverID, kind, db string) ([]string, error) {
	if !safeName.MatchString(db) {
		return nil, apperr.New(apperr.InvalidInput, "not a database name")
	}
	ext := ".sql.gz"
	switch kind {
	case Mongo:
		ext = mongoDumpExt
	case SQLite:
		ext = sqliteDumpExt
	}
	line := `ls -1t "$HOME/db-backups"/` + shellx.Quote(db) + `-*` + ext + ` 2>/dev/null; true`
	res, err := s.run.RunInput(ctx, serverID, app, line, nil)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for l := range strings.Lines(string(res.Stdout)) {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "/") {
			out = append(out, l)
		}
	}
	return out, nil
}

var dumpFile = regexp.MustCompile(`^/[^\x00\n\r]*\.sql(\.gz)?$`)

var restoreTools = map[string][]string{
	MySQL:    {"mysql", "--batch"},
	Postgres: {"psql", "-X", "-q", "-v", "ON_ERROR_STOP=1", "-d"},
}

// RestoreCommand is the line that loads file into db, for the
// confirmation. A .gz file is tested before it is read.
func (s *Service) RestoreCommand(ctx context.Context, serverID, kind, db, file string) (string, error) {
	if !safeName.MatchString(db) {
		return "", apperr.New(apperr.InvalidInput, "not a database name")
	}
	if kind == Mongo {
		return mongoRestoreLine(db, file)
	}
	if !dumpFile.MatchString(file) || path.Clean(file) != file {
		return "", apperr.New(apperr.InvalidInput, "a dump is a .sql or .sql.gz file")
	}
	tool, ok := restoreTools[kind]
	if !ok {
		return "", apperr.New(apperr.InvalidInput, "unknown engine")
	}
	line, pw, err := s.restore(ctx, serverID, kind, tool, db, file)
	wipe(pw)
	return line, err
}

// restore gives the line that loads file into db and what to write on
// its stdin first: sudo's password line when the client is reached as
// root with one, nil otherwise. The caller wipes it.
func (s *Service) restore(ctx context.Context, serverID, kind string, tool []string, db, file string) (string, []byte, error) {
	prefix, err := s.way(ctx, serverID, kind)
	if err != nil {
		return "", nil, err
	}
	if containerOf(prefix) != "" {
		return "", nil, errInContainer
	}
	if !isRoot(prefix) {
		return restoreLine(prefix, tool, db, file), nil, nil
	}
	client, pw, err := s.rootLine(ctx, serverID, kind, append(append([]string{}, tool...), db)...)
	if err != nil {
		return "", nil, err
	}
	return rootRestoreLine(client, file, pw != nil), pw, nil
}

// rootRestoreLine feeds file to client, which runs through sudo. With a
// password, sudo reads it as the first line of its stdin, so head passes
// the session's stdin (the password line, nothing else) on before the
// dump: the password is never on a command line.
func rootRestoreLine(client, file string, password bool) string {
	read := shellx.Cmd("cat", "--", file).String()
	test := ""
	if strings.HasSuffix(file, ".gz") {
		read = shellx.Cmd("gzip", "-dc", "--", file).String()
		test = shellx.Cmd("gzip", "-t", "--", file).String() + " && "
	}
	if password {
		return test + "{ head -n 1; " + read + "; } | " + client
	}
	return test + read + " | " + client
}

func restoreLine(prefix, tool []string, db, file string) string {
	client := withPrefix(prefix, append(append([]string{}, tool...), db)...)
	if strings.HasSuffix(file, ".gz") {
		return shellx.Cmd("gzip", "-t", "--", file).String() + " && " +
			shellx.Cmd("gzip", "-dc", "--", file).String() + " | " + client
	}
	return client + " < " + shellx.Quote(file)
}

// Restore runs command, which must be what RestoreCommand gives now.
func (s *Service) Restore(ctx context.Context, serverID, kind, db, file, command string) error {
	want, err := s.RestoreCommand(ctx, serverID, kind, db, file)
	if err != nil {
		return err
	}
	if want != command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	if kind == Mongo {
		_, err := s.runMongoTool(ctx, serverID, command)
		return err
	}
	// Prepared again, for the password line to write; RestoreCommand
	// above already checked the line is the confirmed one.
	_, pw, err := s.restore(ctx, serverID, kind, restoreTools[kind], db, file)
	if err != nil {
		return err
	}
	defer wipe(pw)
	res, err := s.run.RunInput(ctx, serverID, app, command, pw)
	if err != nil {
		return err
	}
	if res.Exit != 0 {
		return sqlError(res)
	}
	return nil
}
