//go:build integration

package database_test

import (
	"context"
	"slices"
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
		// A filter keeps the rows whose column contains the text, whatever
		// its case; "%" is a percent sign, not "anything"; a number is read
		// as its text.
		for _, c := range []struct {
			q    database.SQLiteQuery
			want []string
		}{
			{database.SQLiteQuery{Column: "note", Contains: "FIR"}, []string{"1"}},
			{database.SQLiteQuery{Column: "note", Contains: "%"}, nil},
			{database.SQLiteQuery{Column: "note", Contains: "_"}, nil},
			{database.SQLiteQuery{Column: "price", Contains: "9.5", Sort: "id"}, []string{"1"}},
			{database.SQLiteQuery{Column: "id", Contains: "2"}, []string{"2"}},
		} {
			p, err := s.Rows(ctx, id, kind, "shop", o.Schema, "orders", 0, c.q)
			if err != nil {
				t.Fatalf("%s filter %+v: %v", kind, c.q, err)
			}
			var ids []string
			for _, r := range p.Rows {
				ids = append(ids, r[0].Text)
			}
			if !slices.Equal(ids, c.want) {
				t.Errorf("%s filter %+v = %v, want %v", kind, c.q, ids, c.want)
			}
		}
		if odd := strings.TrimPrefix(odd, "/"); kind == database.MySQL {
			p, err := s.Rows(ctx, id, kind, "shop", "", odd, 0, database.SQLiteQuery{})
			if err != nil || len(p.Rows) != 1 || p.Columns[0].Name != `a"b` {
				t.Errorf("strange table = %+v, %v", p, err)
			}
		}
	}
}

// A restore is worked out before it runs: on the real shop database, a
// MySQL dump replaces the tables it drops, a PostgreSQL dump stops at a
// table that is already there, and what the dump does not name is kept.
func TestPlanRestore(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.Connect(t)
	waitSQL(t, m, id)
	s := database.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})))
	dump := "/tmp/davish-plan-test.sql"
	testsshd.Run(t, m, id, "printf '%s\\n' 'DROP TABLE IF EXISTS `orders`;' 'CREATE TABLE `orders` (id int);' "+
		"'DROP TABLE IF EXISTS `fresh`;' '/*!50001 DROP VIEW IF EXISTS `cheap`*/;' > "+dump+" && gzip -f "+dump)
	t.Cleanup(func() { testsshd.Run(t, m, id, "rm -f "+dump+".gz") })

	p, err := s.PlanRestore(ctx, id, database.MySQL, "shop", dump+".gz")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Replaced, ",") != "orders,cheap" || strings.Join(p.Added, ",") != "fresh" ||
		strings.Join(p.Kept, ",") != "we`ird.name" {
		t.Fatalf("plan = %+v", p)
	}
	if _, err := s.PlanRestore(ctx, id, database.MySQL, "shop", "/tmp/../etc/x.sql"); err == nil {
		t.Error("a path with .. was read")
	}
}

// A MongoDB restore drops each collection the archive holds: the plan,
// from mongorestore's own dry run, says which, and writes nothing.
func TestPlanRestoreMongo(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.Connect(t)
	waitMongo(t, m, id)
	s := database.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})))
	s.SetMongoURI(id, mongoAdmin)
	file, err := s.Dump(ctx, id, database.Mongo, "shop")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { testsshd.Run(t, m, id, "rm -f "+file) })
	testsshd.Run(t, m, id, "mongosh --quiet '"+mongoAdmin+"' --eval 'db.getSiblingDB(\"shop\").extra.insertOne({x: 1})'")
	t.Cleanup(func() {
		testsshd.Run(t, m, id, "mongosh --quiet '"+mongoAdmin+"' --eval 'db.getSiblingDB(\"shop\").extra.drop()'")
	})

	p, err := s.PlanRestore(ctx, id, database.Mongo, "shop", file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Replaced, ",") != "orders" || strings.Join(p.Kept, ",") != "extra" || len(p.Added) != 0 {
		t.Fatalf("plan = %+v", p)
	}
	count := testsshd.Run(t, m, id, "mongosh --quiet '"+mongoAdmin+"' --eval 'print(db.getSiblingDB(\"shop\").orders.countDocuments())'")
	if count != "3" {
		t.Fatalf("the dry run changed orders: %s documents", count)
	}
}

// On the real PostgreSQL, a pg_dump-style file: a table the database has
// stops the restore (it is created again without a drop), a new one is
// added, the rest is kept. The dump sits in root's folder, as one made as
// root does, so the plan reads it as root.
func TestPlanRestorePostgres(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	if out := testsshd.Run(t, m, id, "for i in $(seq 1 60); do (echo > /dev/tcp/127.0.0.1/5432) 2>/dev/null && { echo up; exit 0; }; sleep 1; done; echo down"); out != "up" {
		t.Fatal("PostgreSQL is not listening")
	}
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	k := sudo.New(run)
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	s := database.New(run)
	s.UseRoot(k)
	dump := "/root/davish-plan-pg.sql"
	write := "printf '%s\\n' 'CREATE TABLE public.orders (' '    id integer' ');' 'CREATE TABLE public.fresh (' ');' > " + dump + " && chmod 600 " + dump
	if _, err := k.Run(ctx, id, "test", "sh -c "+shellQuote(write), nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = k.Run(ctx, id, "test", "rm -f "+dump, nil) })

	p, err := s.PlanRestore(ctx, id, database.Postgres, "shop", dump)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Clash, ",") != "public.orders" || strings.Join(p.Added, ",") != "public.fresh" || len(p.Replaced) != 0 {
		t.Fatalf("plan = %+v", p)
	}
	for _, want := range []string{"public.cheap", "app.Mixed Case"} {
		if !slicesContains(p.Kept, want) {
			t.Errorf("kept %v lacks %s", p.Kept, want)
		}
	}
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func slicesContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
