package database

import (
	"bytes"
	"context"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
)

func TestSQLiteBackupName(t *testing.T) {
	for in, want := range map[string]string{
		"/srv/app/app.db":               "app.db",
		"/var/lib/x/my db's (1).sqlite": "my_db_s_1_.sqlite",
		"/x/.hidden.db":                 "hidden.db",
		"/x/...":                        "sqlite",
	} {
		if got := sqliteBackupName(in); got != want {
			t.Errorf("sqliteBackupName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSQLiteBackupLine(t *testing.T) {
	got := sqliteBackupLine([]string{"sudo", "-n"}, "/var/lib/vault/db.sqlite3", "20261110T000000Z")
	want := `mkdir -p "$HOME/db-backups" && sudo -n sqlite3 /var/lib/vault/db.sqlite3 ".backup '$HOME/db-backups/db.sqlite3-20261110T000000Z.sqlite'"` +
		` && sudo -n chown "$(id -u):$(id -g)" "$HOME/db-backups/"db.sqlite3-20261110T000000Z.sqlite` +
		` && gzip -- "$HOME/db-backups/"db.sqlite3-20261110T000000Z.sqlite && echo "$HOME/db-backups/"db.sqlite3-20261110T000000Z.sqlite.gz`
	if got != want {
		t.Errorf("backup =\n%s\nwant\n%s", got, want)
	}
}

func TestSQLiteRestoreLine(t *testing.T) {
	got, err := SQLiteRestoreLine("/srv/my app/app.db", "/home/u/db-backups/app.db-x.sqlite.gz")
	want := "cp -p -- '/srv/my app/app.db' '/srv/my app/app.db.before-restore' && gzip -dc -- /home/u/db-backups/app.db-x.sqlite.gz > '/srv/my app/app.db'"
	if err != nil || got != want {
		t.Errorf("restore = %s, %v", got, err)
	}
	for _, bad := range [][2]string{{"rel.db", "/a.sqlite.gz"}, {"/a.db", "/a.sql.gz"}, {"/a/../b.db", "/a.sqlite.gz"}} {
		if _, err := SQLiteRestoreLine(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

// statLine answers the owner check of runSQLite as a file owned by uid.
func statLine(line, uid string) (audit.Result, bool) {
	if strings.HasPrefix(line, "stat ") {
		return audit.Result{Stdout: []byte(uid + "\n")}, true
	}
	return audit.Result{}, false
}

func TestInspectSQLiteFallsBackToSudo(t *testing.T) {
	// Names come back as hex, so a name with a new line is one name.
	hexOdd := strings.ToUpper(hex.EncodeToString([]byte(`odd"name`)))
	hexItems := strings.ToUpper(hex.EncodeToString([]byte("items")))
	n := 0
	f := &fakeRun{reply: func(line string) audit.Result {
		if r, ok := statLine(line, "0"); ok {
			return r
		}
		if !strings.HasPrefix(line, "sudo -n ") {
			return audit.Result{Exit: 1, Stderr: []byte(`Error: unable to open database "/v/db.sqlite": unable to open database file`)}
		}
		n++
		if n == 2 {
			return audit.Result{Stdout: []byte("0\t12\n1\t0\n")}
		}
		return audit.Result{Stdout: []byte("wal\n3\n4096\n" + hexItems + "\n" + hexOdd + "\n")}
	}}
	s := New(f)
	info, err := s.InspectSQLite(context.Background(), "srv", "/v/db.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Root || info.Journal != "wal" || info.Size != 3*4096 || len(info.Tables) != 2 ||
		info.Tables[0] != (SQLiteTable{Name: "items", Rows: 12}) || info.Tables[1] != (SQLiteTable{Name: `odd"name`, Rows: 0}) {
		t.Fatalf("info = %+v", info)
	}
	if last := f.inputs[len(f.inputs)-1]; !strings.Contains(last, `SELECT 1, count(*) FROM "odd""name"`) {
		t.Errorf("count = %s", last)
	}
	for _, in := range f.inputs {
		if in != "" && !strings.HasPrefix(in, sqliteSafe) {
			t.Errorf("a script did not start with trusted_schema off: %q", in)
		}
	}
}

// A file the user cannot read is opened through sudo only when root owns
// it: the file of any other user is theirs to fill, and reading it as root
// would run whatever they put in it as root.
func TestInspectSQLiteDoesNotSudoAFileSomeoneElseOwns(t *testing.T) {
	f := &fakeRun{reply: func(line string) audit.Result {
		if r, ok := statLine(line, "33"); ok {
			return r
		}
		if strings.HasPrefix(line, "sudo") {
			t.Errorf("ran through sudo: %s", line)
		}
		return audit.Result{Exit: 1, Stderr: []byte("Error: unable to open database file")}
	}}
	_, err := New(f).InspectSQLite(context.Background(), "srv", "/var/www/app.db")
	if codeOf(err) != apperr.FSPermissionDenied {
		t.Errorf("err = %v, want FS_PERMISSION_DENIED", err)
	}
}

func TestInspectSQLiteMissingFileIsNotFound(t *testing.T) {
	f := &fakeRun{reply: func(line string) audit.Result {
		if strings.HasPrefix(line, "stat ") {
			return audit.Result{Exit: 1}
		}
		return audit.Result{Exit: 1, Stderr: []byte("Error: unable to open database file")}
	}}
	if _, err := New(f).InspectSQLite(context.Background(), "srv", "/gone.db"); codeOf(err) != apperr.NotFound {
		t.Errorf("err = %v, want NOT_FOUND", err)
	}
}

func TestInspectSQLiteErrors(t *testing.T) {
	for stderr, want := range map[string]apperr.Code{
		"Error: file is not a database": apperr.InvalidInput,
		"sudo: a password is required":  apperr.CmdNeedsRoot,
	} {
		f := &fakeRun{reply: func(line string) audit.Result {
			if r, ok := statLine(line, "0"); ok {
				return r
			}
			if strings.HasPrefix(line, "sudo") {
				return audit.Result{Exit: 1, Stderr: []byte(stderr)}
			}
			return audit.Result{Exit: 1, Stderr: []byte(stderr + "\nunable to open database file")}
		}}
		if _, err := New(f).InspectSQLite(context.Background(), "srv", "/a.db"); codeOf(err) != want {
			t.Errorf("%q: %v, want %s", stderr, err, want)
		}
	}
	if _, err := New(nil).InspectSQLite(context.Background(), "srv", "a.db"); codeOf(err) != apperr.InvalidInput {
		t.Errorf("relative path: %v", err)
	}
}

// A file with a table named with a new line and a view named as the rest of
// that name. Names read back as lines made one name look like two, so Davish
// queried the view; a view that calls a function of the sqlite3 shell such as
// edit() then runs a command (SQLite before 3.44). A recent sqlite3 refuses
// those functions in a view by itself, so the marker below cannot show the
// old hole on one; what fails on the old code is the name, which it split
// ("a" is no table), and the pragma is checked in the script test above.
func TestInspectSQLiteDoesNotRunAViewInAHostileFile(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("no sqlite3 here")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	file := filepath.Join(dir, "hostile.db")
	setup := "CREATE TABLE \"a\nbait\" (x);\nINSERT INTO \"a\nbait\" VALUES (1);\n" +
		"CREATE VIEW bait AS SELECT writefile('" + marker + "', 'ran') AS x;\n"
	if out, err := exec.Command("sqlite3", file, setup).CombinedOutput(); err != nil { //nolint:gosec // a temp file of this test
		t.Fatalf("setup: %v %s", err, out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Skip("this sqlite3 ran the view while it was being made")
	}
	info, err := New(localSQLite{file}).InspectSQLite(context.Background(), "srv", "/x.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the view in the file ran")
	}
	if len(info.Tables) != 1 || info.Tables[0].Name != "a\nbait" || info.Tables[0].Rows != 1 {
		t.Errorf("tables = %+v", info.Tables)
	}
	// Opening the view by name, as a page of rows, does not run it either.
	_, _ = New(localSQLite{file}).RowsSQLite(context.Background(), "srv", "/x.db", "bait", 0, SQLiteQuery{})
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the view ran when it was opened by name")
	}
}

func TestParseSQLiteCell(t *testing.T) {
	for in, want := range map[string]SQLiteCell{
		"n":        {Kind: "null"},
		"":         {Kind: "null"},
		"b2048":    {Kind: "blob", Size: 2048},
		"tsome\tx": {Kind: "text", Text: "some\tx"},
		"Tlong":    {Kind: "text", Text: "long", Cut: true},
		"t":        {Kind: "text"},
		"v-3.5":    {Kind: "num", Text: "-3.5"},
	} {
		if got := parseSQLiteCell(in); got != want {
			t.Errorf("parseSQLiteCell(%q) = %+v, want %+v", in, got, want)
		}
	}
}

func TestSQLiteRowsSQL(t *testing.T) {
	got := sqliteRowsSQL(`we"ird`, []SQLiteColumn{{Name: "a b"}}, 200, SQLiteQuery{Sort: "a b", Desc: true, Column: "a b", Contains: `50%_off\`})
	for _, want := range []string{`typeof("a b")`, `FROM "we""ird" WHERE CAST("a b" AS TEXT) LIKE '%50\%\_off\\%' ESCAPE '\' ORDER BY "a b" DESC LIMIT 101 OFFSET 200;`, `substr("a b", 1, 200)`} {
		if !strings.Contains(got, want) {
			t.Errorf("rows SQL lacks %s:\n%s", want, got)
		}
	}
	if c := sqliteColumnsSQL(`x'); DROP TABLE y; --`); !strings.Contains(c, `pragma_table_info('x''); DROP TABLE y; --')`) {
		t.Errorf("columns SQL = %s", c)
	}
}

func TestRowsSQLiteRejects(t *testing.T) {
	s := New(nil)
	for _, c := range []struct {
		file, table string
		offset      int
	}{{"a.db", "t", 0}, {"/a.db", "", 0}, {"/a.db", "t", -1}} {
		if _, err := s.RowsSQLite(context.Background(), "srv", c.file, c.table, c.offset, SQLiteQuery{}); codeOf(err) != apperr.InvalidInput {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

// localSQLite runs the lines on a sqlite3 on this computer, so the SQL
// Davish builds is checked against a real SQLite.
type localSQLite struct{ file string }

func (l localSQLite) RunInput(ctx context.Context, _, _, _ string, stdin []byte) (audit.Result, error) {
	cmd := exec.CommandContext(ctx, "sqlite3", "-readonly", "-batch", "-noheader", "-separator", "\t", l.file) //nolint:gosec // a temp file of this test
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	res := audit.Result{Stdout: out.Bytes(), Stderr: errb.Bytes()}
	if err != nil {
		res.Exit = 1
	}
	return res, nil
}

func TestRowsSQLiteOnRealSQLite(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("no sqlite3 here")
	}
	file := filepath.Join(t.TempDir(), "t.db")
	setup := `CREATE TABLE "odd ""t""" (id INTEGER PRIMARY KEY, name TEXT, note, data BLOB);
INSERT INTO "odd ""t""" VALUES (1, 'a' || char(9) || 'b' || char(10) || 'c' || char(31) || char(30), NULL, x'0102');
INSERT INTO "odd ""t""" VALUES (2, 'it''s', 3.5, NULL);
INSERT INTO "odd ""t""" VALUES (3, printf('%.300c', 'x'), -7, zeroblob(5000));
WITH RECURSIVE n(i) AS (SELECT 4 UNION ALL SELECT i + 1 FROM n WHERE i < 150) INSERT INTO "odd ""t""" (id) SELECT i FROM n;`
	if out, err := exec.Command("sqlite3", file, setup).CombinedOutput(); err != nil { //nolint:gosec // a temp file of this test
		t.Fatalf("setup: %v %s", err, out)
	}
	s := New(localSQLite{file})
	page, err := s.RowsSQLite(context.Background(), "srv", "/x.db", `odd "t"`, 0, SQLiteQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Columns) != 4 || page.Columns[0] != (SQLiteColumn{Name: "id", Type: "INTEGER", PK: true}) || page.AllColumns != 4 {
		t.Fatalf("columns = %+v", page.Columns)
	}
	if len(page.Rows) != 100 || !page.More {
		t.Fatalf("rows = %d, more = %v", len(page.Rows), page.More)
	}
	r := page.Rows
	if r[0][1] != (SQLiteCell{Kind: "text", Text: "a\tb\nc  "}) || r[0][2].Kind != "null" || r[0][3] != (SQLiteCell{Kind: "blob", Size: 2}) {
		t.Errorf("row 1 = %+v", r[0])
	}
	if r[1][1].Text != "it's" || r[1][2] != (SQLiteCell{Kind: "num", Text: "3.5"}) {
		t.Errorf("row 2 = %+v", r[1])
	}
	if c := r[2][1]; !c.Cut || len(c.Text) != 200 || r[2][3].Size != 5000 {
		t.Errorf("row 3 = %+v", r[2])
	}
	last, err := s.RowsSQLite(context.Background(), "srv", "/x.db", `odd "t"`, 100, SQLiteQuery{})
	if err != nil || len(last.Rows) != 50 || last.More || last.Rows[0][0].Text != "101" {
		t.Errorf("page 2 = %d rows, more %v, %v", len(last.Rows), last.More, err)
	}
	if _, err := s.RowsSQLite(context.Background(), "srv", "/x.db", "nope", 0, SQLiteQuery{}); codeOf(err) != apperr.NotFound {
		t.Errorf("missing table: %v", err)
	}

	// Sorted by id, newest first.
	desc, err := s.RowsSQLite(context.Background(), "srv", "/x.db", `odd "t"`, 0, SQLiteQuery{Sort: "id", Desc: true})
	if err != nil || desc.Rows[0][0].Text != "150" || !desc.More {
		t.Errorf("sorted: first %+v, more %v, %v", desc.Rows[0][0], desc.More, err)
	}
	// Filtered: % and _ are literal, and only rows that match come back.
	for contains, want := range map[string]int{"it's": 1, "%": 0, "_": 0, "x": 1, "3": 33} {
		got, err := s.RowsSQLite(context.Background(), "srv", "/x.db", `odd "t"`, 0, SQLiteQuery{Column: "name", Contains: contains})
		if contains == "3" {
			got, err = s.RowsSQLite(context.Background(), "srv", "/x.db", `odd "t"`, 0, SQLiteQuery{Column: "id", Contains: contains})
		}
		if err != nil || len(got.Rows) != want {
			t.Errorf("contains %q: %d rows, want %d, %v", contains, len(got.Rows), want, err)
		}
	}
	for _, q := range []SQLiteQuery{{Sort: "nope"}, {Column: "nope", Contains: "a"}} {
		if _, err := s.RowsSQLite(context.Background(), "srv", "/x.db", `odd "t"`, 0, q); codeOf(err) != apperr.InvalidInput {
			t.Errorf("%+v: %v", q, err)
		}
	}
}
