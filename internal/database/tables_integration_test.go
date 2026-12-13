//go:build integration

package database_test

import (
	"context"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/conn"
	"davish/internal/database"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

// waitSQL waits for MariaDB and PostgreSQL, which may still be starting
// after the containers restarted.
func waitSQL(t *testing.T, m *conn.Manager, id string) {
	t.Helper()
	out := testsshd.Run(t, m, id, "for i in $(seq 1 60); do "+
		"mysql -e 'SELECT 1' >/dev/null 2>&1 && (echo > /dev/tcp/127.0.0.1/5432) 2>/dev/null && { echo up; exit 0; }; sleep 1; done; "+
		"systemctl status mariadb postgresql --no-pager 2>&1 | tail -20; true")
	if out != "up" {
		t.Fatalf("MariaDB or PostgreSQL is not up:\n%s", out)
	}
}

// The tables of the test server's shop database in MariaDB and PostgreSQL,
// a strange name and a view among them, and a page of rows with NULL,
// binary and long text, sorted, read-only (test/sshd/Dockerfile).
func TestTablesAndRows(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.Connect(t)
	waitSQL(t, m, id)
	// MariaDB as tester, through its own login; PostgreSQL as root, by an
	// admin whose sudo asks for a password, as Davish reads it.
	mysqlSvc := database.New(audit.NewRunner(m, audit.New(discard{})))
	ma, ida := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(ma, audit.New(discard{}))
	k := sudo.New(run)
	if err := k.SetPassword(ctx, ida, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	pgSvc := database.New(run)
	pgSvc.UseRoot(k)

	for _, kind := range []string{database.MySQL, database.Postgres} {
		s, id := mysqlSvc, id
		if kind == database.Postgres {
			s, id = pgSvc, ida
		}
		tables, err := s.Tables(ctx, id, kind, "shop")
		if err != nil {
			t.Fatalf("%s tables: %v", kind, err)
		}
		names := map[string]database.Table{}
		for _, x := range tables {
			names[x.Schema+"/"+x.Name] = x
		}
		odd, view := "/we`ird.name", "/cheap"
		orders := "/orders"
		if kind == database.Postgres {
			odd, view, orders = "app/Mixed Case", "public/cheap", "public/orders"
		}
		if _, ok := names[odd]; !ok {
			t.Errorf("%s: no %q in %v", kind, odd, names)
		}
		if v, ok := names[view]; !ok || !v.View {
			t.Errorf("%s: view %q = %+v", kind, view, v)
		}
		o := names[orders]
		page, err := s.Rows(ctx, id, kind, "shop", o.Schema, "orders", 0, database.SQLiteQuery{Sort: "id", Desc: true})
		if err != nil {
			t.Fatalf("%s rows: %v", kind, err)
		}
		if len(page.Rows) < 2 || len(page.Columns) != 5 || page.Columns[0].Name != "id" || !page.Columns[0].PK {
			t.Fatalf("%s page = %+v", kind, page)
		}
		last := page.Rows[len(page.Rows)-1] // id 1, sorted descending
		if last[0].Text != "1" || last[1].Text != "first" || last[3].Kind != "null" {
			t.Errorf("%s row 1 = %+v", kind, last)
		}
		var blob bool
		for _, r := range page.Rows {
			if r[3].Kind == "blob" {
				blob = true
			}
		}
		if !blob {
			t.Errorf("%s: no binary cell in %+v", kind, page.Rows)
		}
		if odd := strings.TrimPrefix(odd, "/"); kind == database.MySQL {
			p, err := s.Rows(ctx, id, kind, "shop", "", odd, 0, database.SQLiteQuery{})
			if err != nil || len(p.Rows) != 1 || p.Columns[0].Name != `a"b` {
				t.Errorf("strange table = %+v, %v", p, err)
			}
		}
	}
}
