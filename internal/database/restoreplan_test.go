package database

import (
	"reflect"
	"testing"
)

func TestParseDumpTables(t *testing.T) {
	my := "DROP TABLE IF EXISTS `orders`;\nCREATE TABLE `orders` (\nDROP TABLE IF EXISTS `we``ird.name`;\n" +
		"/*!50001 DROP VIEW IF EXISTS `cheap`*/;\nnot a table line\n"
	if got, want := parseDumpTables(MySQL, my), []string{"orders", "we`ird.name", "cheap"}; !reflect.DeepEqual(got, want) {
		t.Errorf("mysql = %q, want %q", got, want)
	}
	pg := "CREATE TABLE public.orders (\nCREATE TABLE app.\"Mixed \"\"Case\" (\nCREATE VIEW public.cheap AS\nCREATE TABLE plain (\n"
	if got, want := parseDumpTables(Postgres, pg), []string{"public.orders", `app.Mixed "Case`, "public.cheap", "public.plain"}; !reflect.DeepEqual(got, want) {
		t.Errorf("postgres = %q, want %q", got, want)
	}
}

// What a restore would do, sorted: MySQL replaces what it drops; PostgreSQL
// stops at a table that is already there.
func TestPlanRestore(t *testing.T) {
	have := []Table{{Name: "orders"}, {Name: "users"}}
	p := planRestore(MySQL, []string{"orders", "logs"}, have)
	if !reflect.DeepEqual(p.Replaced, []string{"orders"}) || !reflect.DeepEqual(p.Added, []string{"logs"}) ||
		!reflect.DeepEqual(p.Kept, []string{"users"}) || len(p.Clash) != 0 {
		t.Errorf("mysql = %+v", p)
	}
	pgHave := []Table{{Schema: "public", Name: "orders"}}
	p = planRestore(Postgres, []string{"public.orders", "public.new"}, pgHave)
	if !reflect.DeepEqual(p.Clash, []string{"public.orders"}) || !reflect.DeepEqual(p.Added, []string{"public.new"}) || len(p.Replaced) != 0 {
		t.Errorf("postgres = %+v", p)
	}
}
