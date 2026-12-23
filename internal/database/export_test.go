package database

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// tricky is text that a careless export would change: separators the page
// reader replaces, quotes, a backslash, a newline, a comma, and non-ASCII.
const tricky = "a,b \"q\" 'sq' \\back\x1fsep\x1erow\nline Việt"

// newExportDB makes an SQLite file with n rows of every kind of value.
func newExportDB(t *testing.T, n int) string {
	t.Helper()
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("no sqlite3 here")
	}
	file := filepath.Join(t.TempDir(), "x.db")
	var sql strings.Builder
	sql.WriteString(`CREATE TABLE "we""ird" (id INTEGER PRIMARY KEY, name TEXT, score REAL, data BLOB, note TEXT);` + "\nBEGIN;\n")
	for i := 1; i <= n; i++ {
		name := fmt.Sprintf("row %d", i)
		if i%7 == 0 {
			name = tricky
		}
		note := "NULL"
		if i%3 == 0 {
			note = "'n" + fmt.Sprint(i) + "'"
		}
		fmt.Fprintf(&sql, "INSERT INTO \"we\"\"ird\" VALUES (%d, '%s', %d.5, X'00ff%04x', %s);\n", i, strings.ReplaceAll(name, "'", "''"), i, i, note)
	}
	sql.WriteString("COMMIT;\n")
	cmd := exec.Command("sqlite3", file) //nolint:gosec // a temp file of this test
	cmd.Stdin = strings.NewReader(sql.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make db: %v %s", err, out)
	}
	return file
}

func exportFile(t *testing.T, db, format string, q SQLiteQuery) (string, ExportResult) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out."+ExportExt(format))
	res, err := New(localSQLite{db}).ExportToFile(context.Background(), "srv",
		ExportRequest{Kind: SQLite, DB: "/x.db", Table: `we"ird`, Format: format, Query: q}, path, nil)
	if err != nil {
		t.Fatalf("%s: %v", format, err)
	}
	return path, res
}

func TestExportSQLiteCSVKeepsEveryValue(t *testing.T) {
	const n = 2500 // more than two batches
	db := newExportDB(t, n)
	path, res := exportFile(t, db, FormatCSV, SQLiteQuery{})
	if res.Rows != n || res.Capped {
		t.Fatalf("result = %+v", res)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", fi.Mode().Perm())
	}
	f, _ := os.Open(path) //nolint:gosec // a temp file of this test
	defer f.Close()       //nolint:errcheck // read only
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != n+1 || strings.Join(recs[0], ",") != "id,name,score,data,note" {
		t.Fatalf("got %d records, header %v", len(recs), recs[0])
	}
	for i := 1; i <= n; i++ {
		r := recs[i]
		if r[0] != fmt.Sprint(i) {
			t.Fatalf("row %d has id %s: batches overlap or skip", i, r[0])
		}
		if i%7 == 0 && r[1] != tricky {
			t.Fatalf("row %d name = %q", i, r[1])
		}
		blob, _ := base64.StdEncoding.DecodeString(r[3])
		want := []byte{0, 0xff, byte(i >> 8), byte(i)} //nolint:gosec // i is at most 2500
		if !bytes.Equal(blob, want) {
			t.Fatalf("row %d blob = %x", i, blob)
		}
		if (i%3 == 0) != (r[4] != "") {
			t.Fatalf("row %d note = %q", i, r[4])
		}
	}
}

func TestExportSQLiteJSONAndXML(t *testing.T) {
	db := newExportDB(t, 30)
	path, _ := exportFile(t, db, FormatJSON, SQLiteQuery{Sort: "score", Desc: true})
	raw, _ := os.ReadFile(path) //nolint:gosec // a temp file of this test
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw[:200])
	}
	if len(rows) != 30 || rows[0]["id"] != float64(30) || rows[29]["id"] != float64(1) {
		t.Fatalf("order or count wrong: %d rows, first %v", len(rows), rows[0]["id"])
	}
	if rows[2]["name"] != tricky || rows[0]["note"] != "n30" || rows[1]["note"] != nil {
		t.Errorf("values = %v / %v / %v", rows[2]["name"], rows[0]["note"], rows[1]["note"])
	}

	path, _ = exportFile(t, db, FormatXML, SQLiteQuery{})
	raw, _ = os.ReadFile(path) //nolint:gosec // a temp file of this test
	var doc struct {
		Name string `xml:"name,attr"`
		Rows []struct {
			Cols []struct {
				Name string `xml:"name,attr"`
				Null string `xml:"null,attr"`
				Enc  string `xml:"encoding,attr"`
				Text string `xml:",chardata"`
			} `xml:"column"`
		} `xml:"row"`
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("not XML: %v", err)
	}
	if doc.Name != `we"ird` || len(doc.Rows) != 30 {
		t.Fatalf("table %q, %d rows", doc.Name, len(doc.Rows))
	}
	r7 := doc.Rows[6].Cols
	// XML cannot hold \x1f or \x1e; they become U+FFFD, the rest is kept.
	if want := strings.NewReplacer("\x1f", "\uFFFD", "\x1e", "\uFFFD").Replace(tricky); r7[1].Text != want {
		t.Errorf("name = %q, want %q", r7[1].Text, want)
	}
	if r7[3].Enc != "base64" || r7[4].Null != "true" {
		t.Errorf("blob/null columns = %+v", r7)
	}
}

func TestExportSQLiteInsertsLoadBack(t *testing.T) {
	db := newExportDB(t, 1200)
	path, _ := exportFile(t, db, FormatSQL, SQLiteQuery{})
	inserts, _ := os.ReadFile(path) //nolint:gosec // a temp file of this test
	copyDB := filepath.Join(t.TempDir(), "copy.db")
	load := `CREATE TABLE "we""ird" (id INTEGER PRIMARY KEY, name TEXT, score REAL, data BLOB, note TEXT);` + "\n" + string(inserts)
	cmd := exec.Command("sqlite3", copyDB) //nolint:gosec // a temp file of this test
	cmd.Stdin = strings.NewReader(load)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the inserts do not load: %v %s", err, out)
	}
	// Both files dumped the same way must match, value for value.
	dump := func(f string) string {
		out, err := exec.Command("sqlite3", f, `SELECT id, hex(name), score, hex(data), quote(note) FROM "we""ird" ORDER BY id;`).Output() //nolint:gosec // temp files of this test
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if a, b := dump(db), dump(copyDB); a != b {
		t.Fatal("the loaded copy differs from the original")
	}
}

func TestExportSQLiteFilter(t *testing.T) {
	db := newExportDB(t, 50)
	_, res := exportFile(t, db, FormatCSV, SQLiteQuery{Column: "name", Contains: "Việt"})
	if res.Rows != 7 { // rows 7, 14 … 49
		t.Errorf("filtered rows = %d, want 7", res.Rows)
	}
}

func TestExportCancelLeavesNothing(t *testing.T) {
	db := newExportDB(t, 10)
	dir := t.TempDir()
	path := filepath.Join(dir, "out.csv")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := New(localSQLite{db}).ExportToFile(ctx, "srv",
		ExportRequest{Kind: SQLite, DB: "/x.db", Table: `we"ird`, Format: FormatCSV}, path, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestExportRejects(t *testing.T) {
	s := New(nil)
	ctx := context.Background()
	for _, r := range []ExportRequest{
		{Kind: "oracle", DB: "d", Table: "t", Format: FormatCSV},
		{Kind: MySQL, DB: "", Table: "t", Format: FormatCSV},
		{Kind: SQLite, DB: "relative.db", Table: "t", Format: FormatCSV},
	} {
		if _, err := s.exportSource(ctx, "srv", r); err == nil {
			t.Errorf("%+v was accepted", r)
		}
	}
	if _, err := s.ExportToFile(ctx, "srv", ExportRequest{Kind: SQLite, DB: "/x.db", Table: "t", Format: FormatCSV}, "out.csv", nil); err == nil {
		t.Error("a relative path was accepted")
	}
}

func TestExportRowsSQL(t *testing.T) {
	cols := []column{
		{SQLiteColumn: SQLiteColumn{Name: "i`d", PK: true}, as: "num"},
		{SQLiteColumn: SQLiteColumn{Name: "pic"}, as: "blob"},
		{SQLiteColumn: SQLiteColumn{Name: "name"}, as: "text"},
	}
	my := exportRowsSQL(ExportRequest{Kind: MySQL, DB: "d`b", Table: "t"}, cols, 2000)
	for _, want := range []string{"FROM `d``b`.`t`", "ORDER BY `i``d`", "LIMIT 1000 OFFSET 2000", "CONCAT('b', HEX(`pic`))", "CONCAT('t', `name`)"} {
		if !strings.Contains(my, want) {
			t.Errorf("mysql: no %q in %s", want, my)
		}
	}
	noPK := []column{{SQLiteColumn: SQLiteColumn{Name: "a"}, as: "text"}}
	pg := exportRowsSQL(ExportRequest{Kind: Postgres, DB: "d", Schema: "s", Table: "t"}, noPK, 0)
	if !strings.Contains(pg, `FROM "s"."t" ORDER BY ctid LIMIT`) {
		t.Errorf("postgres table without a key: %s", pg)
	}
	view := exportRowsSQL(ExportRequest{Kind: Postgres, DB: "d", Schema: "s", Table: "v", View: true}, noPK, 0)
	if strings.Contains(view, "ORDER BY") {
		t.Errorf("a view cannot be ordered by ctid: %s", view)
	}
	sorted := exportRowsSQL(ExportRequest{Kind: Postgres, DB: "d", Schema: "s", Table: "t", Query: SQLiteQuery{Sort: "name", Desc: true}}, cols, 0)
	if !strings.Contains(sorted, `ORDER BY "name" DESC, "i`+"`"+`d"`) {
		t.Errorf("ties of a sort are broken by the key: %s", sorted)
	}
	// The export filters as the table view does, before it orders.
	filtered := exportRowsSQL(ExportRequest{Kind: Postgres, DB: "d", Schema: "s", Table: "t", Query: SQLiteQuery{Column: "name", Contains: "x"}}, cols, 0)
	if !strings.Contains(filtered, `FROM "s"."t" WHERE "name"::text ILIKE `) || !strings.Contains(filtered, ` ESCAPE '!' ORDER BY "i`+"`"+`d"`) {
		t.Errorf("filtered export: %s", filtered)
	}
}

func TestParseExportRow(t *testing.T) {
	row, ok := parseExportRow(`["v12", null, "tline\nbreak", "b00ff", ""]`, 5)
	if !ok {
		t.Fatal("not read")
	}
	want := []xval{{kind: 'v', s: "12"}, {kind: 'n'}, {kind: 't', s: "line\nbreak"}, {kind: 'b', s: "\x00\xff"}, {kind: 'n'}}
	for i := range want {
		if row[i] != want[i] {
			t.Errorf("cell %d = %+v, want %+v", i, row[i], want[i])
		}
	}
	for _, bad := range []string{`["x1"]`, `["bzz"]`, `[1]`, `nope`} {
		if _, ok := parseExportRow(bad, 1); ok {
			t.Errorf("%s was read", bad)
		}
	}
}

func TestSQLLiteral(t *testing.T) {
	cases := []struct {
		kind string
		v    xval
		want string
	}{
		{MySQL, xval{kind: 'n'}, "NULL"},
		{MySQL, xval{kind: 'v', s: "-1.5e3"}, "-1.5e3"},
		{MySQL, xval{kind: 'v', s: "NaN"}, "'NaN'"},
		{MySQL, xval{kind: 't', s: "it's"}, "'it''s'"},
		{MySQL, xval{kind: 't', s: `a\b`}, "_utf8mb4 X'615c62'"},
		{MySQL, xval{kind: 'b', s: "\x00\x01"}, "X'0001'"},
		{Postgres, xval{kind: 't', s: `a\b'`}, `'a\b'''`},
		{Postgres, xval{kind: 'b', s: "\xff"}, "decode('ff', 'hex')"},
		{SQLite, xval{kind: 'b', s: "\xff"}, "X'ff'"},
	}
	for _, c := range cases {
		if got := sqlLiteral(c.kind, c.v); got != c.want {
			t.Errorf("sqlLiteral(%s, %+v) = %s, want %s", c.kind, c.v, got, c.want)
		}
	}
}

func TestInsertTarget(t *testing.T) {
	if got := insertTarget(ExportRequest{Kind: Postgres, Schema: "public", Table: "t"}); got != `"t"` {
		t.Errorf("public schema: %s", got)
	}
	if got := insertTarget(ExportRequest{Kind: Postgres, Schema: "app", Table: "t"}); got != `"app"."t"` {
		t.Errorf("other schema: %s", got)
	}
}

func TestExportFilename(t *testing.T) {
	for table, want := range map[string]string{
		"users":          "users.csv",
		`a/b\c:d*e?"<>|`: "a_b_c_d_e_____.csv",
		"..":             "export.csv",
		"line\nbreak":    "line_break.csv",
	} {
		if got := ExportFilename(table, FormatCSV); got != want {
			t.Errorf("ExportFilename(%q) = %q, want %q", table, got, want)
		}
	}
	if got := ExportFilename("t", FormatSQL); got != "t.sql" {
		t.Errorf("sql: %s", got)
	}
}

func TestOneExportAtATime(t *testing.T) {
	s := New(nil)
	s.cancelExport = func() {}
	if _, err := s.Export(context.Background(), "srv", ExportRequest{}, "/tmp/x", nil); codeOf(err) != apperr.InvalidInput {
		t.Errorf("a second export: %v", err)
	}
}
