package database

import (
	"context"
	"encoding/hex"
	"strings"
	"testing"

	"davish/internal/audit"
)

func hx(s string) string { return hex.EncodeToString([]byte(s)) }

// Names reach SQL only in hex or quoted for their engine; a strange name
// cannot end a literal or an identifier.
func TestQuotingStrangeNames(t *testing.T) {
	for _, name := range []string{"a`b", `a"b`, "a'b", "a\nb", "Mixed.Case", "x; DROP TABLE y; --"} {
		if l := lit(MySQL, name); strings.Contains(l, name) && name != "" {
			t.Errorf("mysql literal of %q holds it raw: %s", name, l)
		}
		if l := lit(Postgres, name); strings.Contains(l, name) {
			t.Errorf("postgres literal of %q holds it raw: %s", name, l)
		}
	}
	if got := sqlIdent(MySQL, "a`b"); got != "`a``b`" {
		t.Errorf("mysql ident = %s", got)
	}
	if got := sqlIdent(Postgres, `a"b`); got != `"a""b"` {
		t.Errorf("postgres ident = %s", got)
	}
	if got := pgConninfo(`we'ird\db`); got != `dbname='we\'ird\\db'` {
		t.Errorf("conninfo = %s", got)
	}
}

// Every read is in a read-only transaction that is rolled back, with a time
// limit on each engine.
func TestReadsAreReadOnly(t *testing.T) {
	for _, kind := range []string{MySQL, Postgres} {
		sql := readOnly(kind, "SELECT 1;")
		if !strings.Contains(sql, "READ ONLY") || !strings.HasSuffix(strings.TrimSpace(sql), "ROLLBACK;") {
			t.Errorf("%s: %q", kind, sql)
		}
		if !strings.Contains(sql, "MAX_EXECUTION_TIME") && !strings.Contains(sql, "statement_timeout") {
			t.Errorf("%s: no time limit in %q", kind, sql)
		}
	}
}

func TestParseTables(t *testing.T) {
	my := hx("orders") + "\tr\t42\t16384\n" + hx("we\tird\nname") + "\tv\t-1\t0\n" + "nothex\tr\t1\t1\n"
	got := parseTables(MySQL, my)
	if len(got) != 2 || got[0].Name != "orders" || got[0].Rows != 42 || got[0].Size != 16384 ||
		got[1].Name != "we\tird\nname" || !got[1].View || got[1].Rows != -1 {
		t.Fatalf("mysql = %+v", got)
	}
	pg := hx("public") + "\t" + hx("Users") + "\tr\t-1\t8192\x00" + hx("app") + "\t" + hx("logs") + "\tr\t7\t0\x00"
	got = parseTables(Postgres, pg)
	if len(got) != 2 || got[0].Schema != "public" || got[0].Name != "Users" || got[0].Rows != -1 || got[1].Rows != 7 {
		t.Fatalf("postgres = %+v", got)
	}
}

func TestParseRow(t *testing.T) {
	cells, ok := parseRow(`["v42", null, "thello", "b1024", "Tlong…"]`, 5)
	if !ok || cells[0].Kind == "null" || cells[1].Kind != "null" {
		t.Fatalf("cells = %+v", cells)
	}
	if _, ok := parseRow(`["v1"]`, 2); ok {
		t.Error("a row with the wrong number of cells was taken")
	}
	if _, ok := parseRow(`not json`, 1); ok {
		t.Error("a line that is not JSON was taken")
	}
}

// Rows sorts only by a column the table has, and never filters.
func TestRowsChecksSortAndFilter(t *testing.T) {
	cols := hx("id") + "\t" + hx("int(11)") + "\t1\tint\n" + hx("name") + "\t" + hx("varchar(20)") + "\t0\tvarchar\n"
	f := &fakeRun{reply: func(string) audit.Result { return audit.Result{Stdout: []byte(cols)} }}
	s := New(f)
	ctx := context.Background()
	if _, err := s.Rows(ctx, "srv", MySQL, "shop", "", "users", 0, SQLiteQuery{Sort: "nope"}); err == nil {
		t.Error("sorted by a column the table does not have")
	}
	if _, err := s.Rows(ctx, "srv", MySQL, "shop", "", "users", 0, SQLiteQuery{Column: "nope", Contains: "x"}); err == nil {
		t.Error("filtered by a column the table does not have")
	}
	if _, err := s.Rows(ctx, "srv", MySQL, "shop", "", "users", 0, SQLiteQuery{Column: "name", Contains: strings.Repeat("x", maxFilter+1)}); err == nil {
		t.Error("a filter longer than the limit was accepted")
	}
	if _, err := s.Rows(ctx, "srv", "mongo", "shop", "", "users", 0, SQLiteQuery{}); err == nil {
		t.Error("another engine was accepted")
	}
	f.inputs = nil
	if _, err := s.Rows(ctx, "srv", MySQL, "shop", "", "us`ers", 0, SQLiteQuery{Sort: "name", Desc: true}); err != nil {
		t.Fatal(err)
	}
	last := f.inputs[len(f.inputs)-1]
	if !strings.Contains(last, "FROM `shop`.`us``ers` ORDER BY `name` DESC LIMIT 101 OFFSET 0") || !strings.Contains(last, "READ ONLY") {
		t.Errorf("read = %s", last)
	}
	if _, err := s.Rows(ctx, "srv", MySQL, "shop", "", "users", 0, SQLiteQuery{Sort: "id", Column: "name", Contains: "an"}); err != nil {
		t.Fatal(err)
	}
	last = f.inputs[len(f.inputs)-1]
	if !strings.Contains(last, "FROM `shop`.`users` WHERE CONVERT(`name` USING utf8mb4) LIKE ") || !strings.Contains(last, " ORDER BY `id` LIMIT") {
		t.Errorf("filtered read = %s", last)
	}
}

// The text a filter looks for reaches SQL only in hex, with LIKE's own
// wildcards escaped, so "%" finds a percent sign and nothing is run.
func TestFilterSQL(t *testing.T) {
	if got := filterSQL(MySQL, SQLiteQuery{Column: "a"}); got != "" {
		t.Errorf("no text = %q", got)
	}
	if got := filterSQL(Postgres, SQLiteQuery{Contains: "x"}); got != "" {
		t.Errorf("no column = %q", got)
	}
	text := `50%_off!'; DROP TABLE t; --`
	escaped := "%" + `50!%!_off!!'; DROP TABLE t; --` + "%"
	for _, kind := range []string{MySQL, Postgres} {
		got := filterSQL(kind, SQLiteQuery{Column: `we"i` + "`rd", Contains: text})
		if !strings.Contains(got, lit(kind, escaped)) || !strings.HasSuffix(got, " ESCAPE '!'") {
			t.Errorf("%s: %s", kind, got)
		}
		if strings.Contains(got, "DROP") || strings.Contains(got, "50%") {
			t.Errorf("%s: the text reached SQL as text: %s", kind, got)
		}
	}
	if got := filterSQL(Postgres, SQLiteQuery{Column: `a"b`, Contains: "x"}); !strings.HasPrefix(got, ` WHERE "a""b"::text ILIKE `) {
		t.Errorf("postgres: %s", got)
	}
	if got := filterSQL(MySQL, SQLiteQuery{Column: "a`b", Contains: "x"}); !strings.HasPrefix(got, " WHERE CONVERT(`a``b` USING utf8mb4) LIKE ") {
		t.Errorf("mysql: %s", got)
	}
}
