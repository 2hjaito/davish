package database

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"davish/internal/audit"
)

type fakeRun struct {
	lines  []string
	inputs []string
	reply  func(line string) audit.Result
}

func (f *fakeRun) RunInput(_ context.Context, _, _, line string, stdin []byte) (audit.Result, error) {
	f.lines = append(f.lines, line)
	f.inputs = append(f.inputs, string(stdin))
	return f.reply(line), nil
}

func TestListFallsBackToSudo(t *testing.T) {
	f := &fakeRun{reply: func(line string) audit.Result {
		switch {
		case strings.HasPrefix(line, "mysql"):
			return audit.Result{Exit: 1, Stderr: []byte("ERROR 1698 (28000): Access denied for user 'dev'@'localhost'")}
		case strings.HasPrefix(line, "sudo -n mysql"):
			return audit.Result{Stdout: []byte("shop\t1048576\nblog\t0\n")}
		case strings.HasPrefix(line, "runuser"):
			return audit.Result{Exit: 1, Stderr: []byte("runuser: may not be used by non-root users")}
		default:
			return audit.Result{Exit: 1, Stderr: []byte("sudo: a password is required")}
		}
	}}
	s := New(f)
	es, err := s.List(context.Background(), "srv")
	if err != nil {
		t.Fatal(err)
	}
	if !es[0].Installed || len(es[0].DBs) != 2 || es[0].DBs[1].Name != "shop" || es[0].DBs[1].Size != 1048576 {
		t.Errorf("mysql = %+v", es[0])
	}
	if !es[1].NeedsRoot {
		t.Errorf("postgres = %+v", es[1])
	}
	// The way in that worked is remembered.
	f.lines, f.inputs = nil, nil
	_, _ = s.Create(context.Background(), "srv", MySQL, "app", "app")
	if len(f.lines) != 1 || !strings.HasPrefix(f.lines[0], "sudo -n mysql") {
		t.Errorf("create ran %v", f.lines)
	}
	if strings.Contains(f.lines[0], "IDENTIFIED") || !strings.Contains(f.inputs[0], "IDENTIFIED BY '") {
		t.Error("the password must go on stdin, not the command line")
	}
}

func TestMissing(t *testing.T) {
	s := New(&fakeRun{reply: func(string) audit.Result { return audit.Result{Exit: 127} }})
	es, _ := s.List(context.Background(), "srv")
	if es[0].Installed || es[1].Installed {
		t.Errorf("engines = %+v", es)
	}
}

func TestSQL(t *testing.T) {
	sql, err := CreateSQL(Postgres, "shop", "shop_app")
	if err != nil || sql != "CREATE USER \"shop_app\" WITH PASSWORD '••••••••';\nCREATE DATABASE \"shop\" OWNER \"shop_app\";\n" {
		t.Errorf("create = %q, %v", sql, err)
	}
	if _, err := CreateSQL(MySQL, "Shop", "x"); err == nil {
		t.Error("uppercase name accepted")
	}
	if d, _ := DropSQL(MySQL, "my-db"); d != "DROP DATABASE `my-db`;" {
		t.Errorf("drop = %s", d)
	}
	if _, err := DropSQL(MySQL, "a`; DROP"); err == nil {
		t.Error("quote accepted")
	}
	pw, _ := password()
	if len(pw) != 24 {
		t.Errorf("password %q", pw)
	}
}

func TestDropSQLRefusesSystemDatabases(t *testing.T) {
	for kind, names := range systemDatabases {
		for _, n := range names {
			if _, err := DropSQL(kind, n); err == nil {
				t.Errorf("%s %s: dropping a system database was allowed", kind, n)
			}
		}
	}
	if _, err := DropSQL(MySQL, "MySQL"); err == nil {
		t.Error("the check must ignore case")
	}
	if sql, err := DropSQL(MySQL, "shop"); err != nil || sql != "DROP DATABASE `shop`;" {
		t.Errorf("shop: %q, %v", sql, err)
	}
}

// psqlRows is what psql prints for a list query over rows: the one
// column the query joins with ||, each row ended by a newline or, with -0
// on the command line, a zero byte.
func psqlRows(t *testing.T, line, sql string, rows []DB) string {
	t.Helper()
	_, expr, _ := strings.Cut(sql, "SELECT ")
	expr, _, ok := strings.Cut(expr, " FROM ")
	if !ok {
		t.Fatalf("not a list query: %q", sql)
	}
	end := "\n"
	if strings.Contains(" "+line+" ", " -0 ") {
		end = "\x00"
	}
	var b strings.Builder
	for _, r := range rows {
		for term := range strings.SplitSeq(expr, "||") {
			switch term = strings.TrimSpace(term); {
			case term == "datname":
				b.WriteString(r.Name)
			case term == "pg_database_size(datname)":
				b.WriteString(strconv.FormatInt(r.Size, 10))
			case term == "chr(31)":
				b.WriteString("\x1f")
			case len(term) >= 2 && term[0] == '\'' && term[len(term)-1] == '\'':
				b.WriteString(term[1 : len(term)-1])
			default:
				t.Fatalf("psqlRows does not know %q", term)
			}
		}
		b.WriteString(end)
	}
	return b.String()
}

// A PostgreSQL name may hold any character but a zero byte: none may
// make one database read as another.
func TestPipeInDatabaseNameIsNotSplit(t *testing.T) {
	rows := []DB{{Name: "prod|1", Size: 7}, {Name: "prod", Size: 5}, {Name: "x\nprod|3", Size: 3}, {Name: "a\x1f9", Size: 2}}
	f := &fakeRun{}
	f.reply = func(line string) audit.Result {
		if strings.HasPrefix(line, "runuser -u postgres -- psql ") {
			return audit.Result{Stdout: []byte(psqlRows(t, line, f.inputs[len(f.inputs)-1], rows))}
		}
		return audit.Result{Exit: 127}
	}
	es, err := New(f).List(context.Background(), "srv")
	if err != nil {
		t.Fatal(err)
	}
	want := []DB{{Name: "a\x1f9", Size: 2}, {Name: "prod", Size: 5}, {Name: "prod|1", Size: 7}, {Name: "x\nprod|3", Size: 3}}
	if !slices.Equal(es[1].DBs, want) {
		t.Errorf("postgres = %#v, want %#v", es[1].DBs, want)
	}
	// Such a name is never one Drop or Dump acts on.
	for _, n := range []string{"prod|1", "x\nprod|3", "a\x1f9", "prod\n"} {
		if _, err := DropSQL(Postgres, n); err == nil {
			t.Errorf("drop %q allowed", n)
		}
		if _, err := New(f).Dump(context.Background(), "srv", Postgres, n); err == nil {
			t.Errorf("dump %q allowed", n)
		}
	}
}
