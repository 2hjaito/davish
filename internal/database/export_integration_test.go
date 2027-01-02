//go:build integration

package database_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/database"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

// A whole table of the test server's shop database, exported from MariaDB
// and PostgreSQL in every format: NULL, binary and text longer than the
// table view shows come through whole, numbers stay numbers, and a view
// and a strangely named table export too (test/sshd/Dockerfile).
func TestExportShop(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.Connect(t)
	waitSQL(t, m, id)
	mysqlSvc := database.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})))
	ma, ida := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(audit.SSHSource(ma), audit.New(discard{}))
	k := sudo.New(run)
	if err := k.SetPassword(ctx, ida, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	pgSvc := database.New(run)
	pgSvc.UseRoot(k)

	for _, kind := range []string{database.MySQL, database.Postgres} {
		s, sid, schema := mysqlSvc, id, ""
		if kind == database.Postgres {
			s, sid, schema = pgSvc, ida, "public"
		}
		export := func(table, format string, view bool) (string, database.ExportResult) {
			t.Helper()
			path := filepath.Join(t.TempDir(), database.ExportFilename(table, format))
			res, err := s.Export(ctx, sid, database.ExportRequest{
				Kind: kind, DB: "shop", Schema: schema, Table: table, View: view, Format: format,
			}, path, nil)
			if err != nil {
				t.Fatalf("%s %s %s: %v", kind, table, format, err)
			}
			if res.Path != path {
				t.Fatalf("%s: path %q", kind, res.Path)
			}
			return path, res
		}

		path, res := export("orders", database.FormatJSON, false)
		raw, _ := os.ReadFile(path) //nolint:gosec // a temp file of this test
		var rows []map[string]any
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatalf("%s: not JSON: %v\n%s", kind, err, raw)
		}
		want := 2
		if kind == database.MySQL {
			want = 3
		}
		if len(rows) != want || res.Rows != int64(want) {
			t.Fatalf("%s: %d rows, result %+v", kind, len(rows), res)
		}
		if rows[0]["note"] != "first" || rows[0]["photo"] != nil || rows[0]["price"] != 9.5 {
			t.Errorf("%s row 1 = %v", kind, rows[0])
		}
		if rows[1]["note"] != nil || rows[1]["photo"] != "AP8Q" { // 00ff10 in base64
			t.Errorf("%s row 2 = %v", kind, rows[1])
		}
		if kind == database.MySQL {
			if note, _ := rows[2]["note"].(string); note != strings.Repeat("x", 400) {
				t.Errorf("long text cut: %d characters", len(note))
			}
		}

		path, _ = export("orders", database.FormatCSV, false)
		f, _ := os.Open(path) //nolint:gosec // a temp file of this test
		recs, err := csv.NewReader(f).ReadAll()
		f.Close() //nolint:errcheck,gosec // read only
		if err != nil || len(recs) != want+1 || strings.Join(recs[0], ",") != "id,note,price,photo,made" {
			t.Errorf("%s CSV = %v, %v", kind, recs, err)
		}

		path, _ = export("orders", database.FormatSQL, false)
		sql, _ := os.ReadFile(path) //nolint:gosec // a temp file of this test
		if got := strings.Count(string(sql), "INSERT INTO "); got != want {
			t.Errorf("%s: %d INSERTs", kind, got)
		}

		if _, res := export("cheap", database.FormatXML, true); res.Rows < 1 {
			t.Errorf("%s: the view exported %d rows", kind, res.Rows)
		}
	}

	// A table named with a backtick and a dot, whose column has a quote.
	path := filepath.Join(t.TempDir(), "odd.json")
	res, err := mysqlSvc.Export(ctx, id, database.ExportRequest{Kind: database.MySQL, DB: "shop", Table: "we`ird.name", Format: database.FormatJSON}, path, nil)
	raw, _ := os.ReadFile(path) //nolint:gosec // a temp file of this test
	if err != nil || res.Rows != 1 || !strings.Contains(string(raw), `"a\"b": "quoted"`) {
		t.Errorf("strange table: %+v %v %s", res, err, raw)
	}
}
