package database

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// RestorePlan is what restoring a dump into a database would do to its
// tables, worked out before anything runs (INCIDENT-296): the tables the
// dump holds, read from the file, against the tables the database has.
type RestorePlan struct {
	// Replaced are tables of the database the dump drops and writes again
	// (MySQL: mysqldump's DROP TABLE IF EXISTS).
	Replaced []string `json:"replaced"`
	// Clash are tables the database has and the dump creates without
	// dropping (PostgreSQL): the restore stops at the first one, after
	// what came before it in the dump is in.
	Clash []string `json:"clash"`
	// Added are tables the dump creates that the database lacks.
	Added []string `json:"added"`
	// Kept are tables of the database the dump does not name.
	Kept []string `json:"kept"`
}

// maxDumpTables bounds what is read from a dump's table lines.
const maxDumpTables = 5000

// PlanRestore reads which tables file creates and compares them with db's
// (MySQL and PostgreSQL). The file is read as the user, or as root when
// only root can (a dump made as root); nothing is written.
func (s *Service) PlanRestore(ctx context.Context, serverID, kind, db, file string) (RestorePlan, error) {
	if kind == Mongo {
		return s.planMongo(ctx, serverID, db, file)
	}
	if err := checkKind(kind); err != nil {
		return RestorePlan{}, err
	}
	if !safeName.MatchString(db) {
		return RestorePlan{}, apperr.New(apperr.InvalidInput, "not a database name")
	}
	if !dumpFile.MatchString(file) || path.Clean(file) != file {
		return RestorePlan{}, apperr.New(apperr.InvalidInput, "a dump is a .sql or .sql.gz file")
	}
	line := dumpTablesLine(file)
	res, err := s.run.RunInput(ctx, serverID, app, line, nil)
	if err != nil {
		return RestorePlan{}, err
	}
	// A dump made as root sits in root's folder: read it the way the
	// restore will, as root, when the user cannot.
	if res.Exit > 1 && s.root != nil {
		if res, err = s.root.Run(ctx, serverID, app, line, nil); err != nil {
			return RestorePlan{}, err
		}
	}
	if res.Exit > 1 { // grep: 1 is "no line", more is an error
		return RestorePlan{}, apperr.New(apperr.CmdFailed, "the dump could not be read")
	}
	inDump := parseDumpTables(kind, string(res.Stdout))
	have, err := s.Tables(ctx, serverID, kind, db)
	if err != nil {
		return RestorePlan{}, err
	}
	return planRestore(kind, inDump, have), nil
}

// dumpTablesLine prints the lines of file that create or drop a table.
func dumpTablesLine(file string) string {
	// The pipeline's status is grep's, so a file that cannot be read would
	// look like a dump with no table: check it first, with a status above
	// grep's 0 and 1 (and test it is whole, as the restore does).
	check := shellx.Cmd("test", "-r", file).String() + " || exit 3; "
	read := shellx.Cmd("cat", "--", file).String()
	if strings.HasSuffix(file, ".gz") {
		check += shellx.Cmd("gzip", "-t", "--", file).String() + " 2>/dev/null || exit 4; "
		read = shellx.Cmd("gzip", "-dc", "--", file).String()
	}
	read = check + read
	// mysqldump writes a view's DROP inside a /*!50001 … */ comment, so
	// those lines are matched anywhere, the others at the start.
	return read + " | " + shellx.Cmd("grep", "-a", "-E", "^(DROP TABLE IF EXISTS|CREATE TABLE|CREATE VIEW) |DROP VIEW IF EXISTS ").String()
}

// parseDumpTables reads the table names of dumpTablesLine's output, as
// "name" for MySQL and "schema.name" for PostgreSQL, each once.
func parseDumpTables(kind, out string) []string {
	var names []string
	for line := range strings.SplitSeq(out, "\n") {
		var rest string
		switch {
		case kind == MySQL && strings.HasPrefix(line, "DROP TABLE IF EXISTS "):
			rest = strings.TrimPrefix(line, "DROP TABLE IF EXISTS ")
		case kind == MySQL && strings.Contains(line, "DROP VIEW IF EXISTS "):
			_, rest, _ = strings.Cut(line, "DROP VIEW IF EXISTS ")
		case kind == Postgres && strings.HasPrefix(line, "CREATE TABLE "):
			rest = strings.TrimPrefix(line, "CREATE TABLE ")
		case kind == Postgres && strings.HasPrefix(line, "CREATE VIEW "):
			rest = strings.TrimPrefix(line, "CREATE VIEW ")
		default:
			continue
		}
		name, ok := dumpIdent(kind, rest)
		if ok && !slices.Contains(names, name) {
			names = append(names, name)
			if len(names) == maxDumpTables {
				break
			}
		}
	}
	return names
}

// dumpIdent reads the (possibly schema-qualified) table name at the start
// of s, as the dump tools write it: `a“b` for MySQL, schema."a""b" or
// plain words for PostgreSQL.
func dumpIdent(kind, s string) (string, bool) {
	q := byte('`')
	if kind == Postgres {
		q = '"'
	}
	var parts []string
	for {
		var part string
		if s != "" && s[0] == q {
			var b strings.Builder
			i := 1
			for ; i < len(s); i++ {
				if s[i] == q {
					if i+1 < len(s) && s[i+1] == q {
						b.WriteByte(q)
						i++
						continue
					}
					break
				}
				b.WriteByte(s[i])
			}
			if i >= len(s) {
				return "", false
			}
			part, s = b.String(), s[i+1:]
		} else {
			end := strings.IndexAny(s, " .(;*")
			if end <= 0 {
				return "", false
			}
			part, s = s[:end], s[end:]
		}
		parts = append(parts, part)
		if s == "" || s[0] != '.' {
			break
		}
		s = s[1:]
	}
	if kind == Postgres && len(parts) == 1 {
		parts = []string{"public", parts[0]}
	}
	return strings.Join(parts, "."), len(parts) > 0 && parts[len(parts)-1] != ""
}

// planRestore sorts the dump's tables against the database's.
func planRestore(kind string, inDump []string, have []Table) RestorePlan {
	p := RestorePlan{Replaced: []string{}, Clash: []string{}, Added: []string{}, Kept: []string{}}
	name := func(t Table) string {
		if kind == Postgres {
			return t.Schema + "." + t.Name
		}
		return t.Name
	}
	existing := map[string]bool{}
	for _, t := range have {
		existing[name(t)] = true
	}
	for _, n := range inDump {
		switch {
		case !existing[n]:
			p.Added = append(p.Added, n)
		case kind == MySQL:
			p.Replaced = append(p.Replaced, n)
		default:
			p.Clash = append(p.Clash, n)
		}
	}
	for _, t := range have {
		if !slices.Contains(inDump, name(t)) {
			p.Kept = append(p.Kept, name(t))
		}
	}
	return p
}

// mongoFound is a collection mongorestore's dry run would write, as
// "found collection `a.b` bson to restore to `db.coll`".
var mongoFound = regexp.MustCompile("found collection `[^`]*` bson to restore to `([^`]+)`")

// planMongo runs the restore's own line with --dryRun, which writes
// nothing, to learn the collections it would write; with --drop, those
// the database has are replaced.
func (s *Service) planMongo(ctx context.Context, serverID, db, file string) (RestorePlan, error) {
	if !safeName.MatchString(db) {
		return RestorePlan{}, apperr.New(apperr.InvalidInput, "not a database name")
	}
	line, err := mongoRestoreLine(db, file)
	if err != nil {
		return RestorePlan{}, err
	}
	uri := s.mongoURI(serverID)
	res, err := s.run.RunInput(ctx, serverID, app, line+" --dryRun -v", mongoConfig(uri))
	if err != nil {
		return RestorePlan{}, err
	}
	if res.Exit == 127 {
		return RestorePlan{}, apperr.New(apperr.CmdMissing, "mongorestore is not installed (mongodb-database-tools)")
	}
	if res.Exit != 0 {
		return RestorePlan{}, mongoError(string(res.Stderr) + string(res.Stdout))
	}
	var inDump []string
	for _, m := range mongoFound.FindAllStringSubmatch(string(res.Stderr)+string(res.Stdout), maxDumpTables) {
		if c, ok := strings.CutPrefix(m[1], db+"."); ok && !slices.Contains(inDump, c) {
			inDump = append(inDump, c)
		}
	}
	name, _ := json.Marshal(db)
	out, err := s.runMongo(ctx, serverID, uri, "for (const c of d.getSiblingDB("+string(name)+").getCollectionNames()) print(c);")
	if err != nil {
		return RestorePlan{}, err
	}
	var have []Table
	for c := range strings.SplitSeq(out, "\n") {
		if c = strings.TrimSpace(c); c != "" {
			have = append(have, Table{Name: c})
		}
	}
	// --drop: what the dump holds replaces a collection of the same name,
	// as MySQL's DROP TABLE does.
	return planRestore(MySQL, inDump, have), nil
}
