package database

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"davish/internal/apperr"
)

// Reading the tables of a MariaDB/MySQL or PostgreSQL database, a page at a
// time, read-only (M71). Names travel to and from the server in hex, so a
// quote, newline or separator in a name never reaches SQL or the parser as
// itself; identifiers in a SELECT are quoted for their engine. Each row comes
// back as one JSON array of cells encoded as the SQLite reader's are, so the
// same page type and view serve both.

// Table is one table or view of a database.
type Table struct {
	// Schema is PostgreSQL's schema; "" for MySQL.
	Schema string `json:"schema,omitempty"`
	Name   string `json:"name"`
	View   bool   `json:"view,omitempty"`
	// Rows is the engine's estimate, -1 when it has none (a view, or a
	// PostgreSQL table never analyzed).
	Rows int64 `json:"rows"`
	Size int64 `json:"size"`
}

const (
	// maxTables bounds the list; a database with more lists the first.
	maxTables = 2000
	// maxName bounds a database, schema, table or column name from the UI.
	maxName = 1024
	// readTimeout bounds one read; PostgreSQL also stops the statement.
	readTimeout = 30 * time.Second
)

// readClient is the client for reads: --raw keeps mysql from escaping
// what the JSON already escapes; psql ends each row with a zero byte.
func readClient(kind, db string) []string {
	if kind == MySQL {
		return []string{"mysql", "--batch", "--skip-column-names", "--raw", "--default-character-set=utf8mb4"}
	}
	return []string{"psql", "-X", "-q", "-At", "-0", "-v", "ON_ERROR_STOP=1", "-d", pgConninfo(db)}
}

// pgConninfo names db for psql's -d as a connection string, so a database
// whose name holds "=" or looks like a URI is still only a name.
func pgConninfo(db string) string {
	r := strings.NewReplacer(`\`, `\\`, `'`, `\'`)
	return "dbname='" + r.Replace(db) + "'"
}

// readOnly wraps sql in a read-only transaction that is rolled back.
func readOnly(kind, sql string) string {
	if kind == MySQL {
		// The time limit two ways, each a comment to the other server:
		// MariaDB runs /*M! … */ (max_statement_time, in seconds), MySQL
		// reads the MAX_EXECUTION_TIME hint (ms) of the SELECT.
		sql = strings.Replace(sql, "SELECT ", "SELECT /*+ MAX_EXECUTION_TIME(15000) */ ", 1)
		return "/*M!100100 SET SESSION max_statement_time = 15 */;\nSET SESSION TRANSACTION READ ONLY;\nSTART TRANSACTION READ ONLY;\n" + sql + "\nROLLBACK;\n"
	}
	return "SET statement_timeout = '15s';\nBEGIN READ ONLY;\n" + sql + "\nROLLBACK;\n"
}

// lit is a string literal of s for kind's SQL, written in hex.
func lit(kind, s string) string {
	h := hex.EncodeToString([]byte(s))
	if kind == MySQL {
		return "CONVERT(X'" + h + "' USING utf8mb4)"
	}
	return "convert_from(decode('" + h + "', 'hex'), 'UTF8')"
}

// sqlIdent quotes a name as an identifier for kind.
func sqlIdent(kind, s string) string {
	if kind == MySQL {
		return "`" + strings.ReplaceAll(s, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func badName(s string) bool {
	return s == "" || len(s) > maxName || strings.ContainsRune(s, 0)
}

func checkKind(kind string) error {
	if kind != MySQL && kind != Postgres {
		return apperr.New(apperr.InvalidInput, "tables are read from MySQL or PostgreSQL only")
	}
	return nil
}

// read runs sql read-only in db with kind's client, the same ways in as
// List, bounded by readTimeout.
func (s *Service) read(ctx context.Context, serverID, kind, db, sql string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	res, err := s.execClient(ctx, serverID, kind, readClient(kind, db), readOnly(kind, sql))
	if err != nil {
		return "", err
	}
	return string(res.Stdout), nil
}

// tablesSQL lists db's tables and views with their estimates.
func tablesSQL(kind, db string) string {
	lim := " LIMIT " + strconv.Itoa(maxTables+1) + ";"
	if kind == MySQL {
		return "SELECT HEX(table_name), IF(table_type = 'VIEW', 'v', 'r'), COALESCE(table_rows, -1), " +
			"COALESCE(data_length + index_length, 0) FROM information_schema.tables WHERE table_schema = " +
			lit(MySQL, db) + " ORDER BY table_name" + lim
	}
	return `SELECT encode(convert_to(n.nspname, 'UTF8'), 'hex') || chr(9) || encode(convert_to(c.relname, 'UTF8'), 'hex')` +
		` || chr(9) || CASE WHEN c.relkind = 'v' THEN 'v' ELSE 'r' END` +
		` || chr(9) || CASE WHEN c.relkind = 'v' THEN -1 ELSE c.reltuples::bigint END` +
		` || chr(9) || CASE WHEN c.relkind IN ('r', 'm') THEN pg_total_relation_size(c.oid) ELSE 0 END` +
		` FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace` +
		` WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f') AND n.nspname NOT IN ('pg_catalog', 'information_schema')` +
		` AND n.nspname NOT LIKE 'pg\_toast%' AND n.nspname NOT LIKE 'pg\_temp%'` +
		` ORDER BY n.nspname, c.relname` + lim
}

// rowsOf splits a read's output into rows: lines for mysql, zero bytes for
// psql.
func rowsOf(kind, out string) []string {
	sep := "\n"
	if kind == Postgres {
		sep = "\x00"
	}
	var rows []string
	for r := range strings.SplitSeq(out, sep) {
		if r = strings.TrimRight(r, "\r\n"); r != "" {
			rows = append(rows, r)
		}
	}
	return rows
}

func unhex(s string) (string, bool) {
	b, err := hex.DecodeString(strings.TrimSpace(s))
	return string(b), err == nil
}

// parseTables reads tablesSQL's rows: [schema<TAB>]name<TAB>kind<TAB>rows<TAB>size.
func parseTables(kind, out string) []Table {
	tables := []Table{}
	for _, r := range rowsOf(kind, out) {
		f := strings.Split(r, "\t")
		var t Table
		if kind == Postgres {
			if len(f) != 5 {
				continue
			}
			schema, ok := unhex(f[0])
			if !ok {
				continue
			}
			t.Schema, f = schema, f[1:]
		} else if len(f) != 4 {
			continue
		}
		name, ok := unhex(f[0])
		if !ok || name == "" {
			continue
		}
		t.Name, t.View = name, f[1] == "v"
		t.Rows, _ = strconv.ParseInt(strings.TrimSpace(f[2]), 10, 64)
		t.Size, _ = strconv.ParseInt(strings.TrimSpace(f[3]), 10, 64)
		if t.View || t.Rows < 0 {
			t.Rows = -1
		}
		tables = append(tables, t)
		if len(tables) == maxTables {
			break
		}
	}
	return tables
}

// Tables lists the tables and views of database db, read-only.
func (s *Service) Tables(ctx context.Context, serverID, kind, db string) ([]Table, error) {
	if err := checkKind(kind); err != nil {
		return nil, err
	}
	if badName(db) {
		return nil, apperr.New(apperr.InvalidInput, "no such database")
	}
	out, err := s.read(ctx, serverID, kind, db, tablesSQL(kind, db))
	if err != nil {
		return nil, err
	}
	return parseTables(kind, out), nil
}

// column is a column with how its values are read.
type column struct {
	SQLiteColumn
	// as is how a value is shown: "num", "text" or "blob" (its size only).
	as string
}

// columnsSQL lists the columns of schema.table (schema "" for MySQL, where
// db holds the table): name, type, primary key, how to read.
func columnsSQL(kind, db, schema, table string) string {
	if kind == MySQL {
		return "SELECT HEX(column_name), HEX(column_type), column_key = 'PRI', data_type " +
			"FROM information_schema.columns WHERE table_schema = " + lit(MySQL, db) +
			" AND table_name = " + lit(MySQL, table) + " ORDER BY ordinal_position;"
	}
	return `SELECT encode(convert_to(a.attname, 'UTF8'), 'hex') || chr(9)` +
		` || encode(convert_to(format_type(a.atttypid, a.atttypmod), 'UTF8'), 'hex') || chr(9)` +
		` || CASE WHEN EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = c.oid AND i.indisprimary AND a.attnum = ANY(i.indkey)) THEN 1 ELSE 0 END` +
		` || chr(9) || t.typcategory::text` +
		` FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace` +
		` JOIN pg_type t ON t.oid = a.atttypid` +
		` WHERE n.nspname = ` + lit(Postgres, schema) + ` AND c.relname = ` + lit(Postgres, table) +
		` AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum;`
}

// MySQL data types read as numbers, and those read by size only.
var (
	mysqlNum  = []string{"tinyint", "smallint", "mediumint", "int", "integer", "bigint", "decimal", "numeric", "float", "double", "real", "bit", "year"}
	mysqlBlob = []string{"binary", "varbinary", "tinyblob", "blob", "mediumblob", "longblob", "geometry", "point", "linestring", "polygon", "multipoint", "multilinestring", "multipolygon", "geometrycollection"}
)

// parseColumns reads columnsSQL's rows.
func parseColumns(kind, out string) []column {
	var cols []column
	for _, r := range rowsOf(kind, out) {
		f := strings.Split(r, "\t")
		if len(f) != 4 {
			continue
		}
		name, ok1 := unhex(f[0])
		typ, ok2 := unhex(f[1])
		if !ok1 || !ok2 || name == "" {
			continue
		}
		c := column{SQLiteColumn: SQLiteColumn{Name: name, Type: typ, PK: f[2] == "1"}, as: "text"}
		cat := strings.ToLower(strings.TrimSpace(f[3]))
		if kind == MySQL {
			switch {
			case slices.Contains(mysqlNum, cat):
				c.as = "num"
			case slices.Contains(mysqlBlob, cat):
				c.as = "blob"
			}
		} else {
			// pg_type.typcategory: N numeric, U user (bytea is U with name bytea).
			switch {
			case cat == "n":
				c.as = "num"
			case typ == "bytea":
				c.as = "blob"
			}
		}
		cols = append(cols, c)
	}
	return cols
}

// cell is the SQL that reads one value as parseSQLiteCell expects it: NULL,
// "v" and a number, "t" and text, "T" and the first sqliteCellText
// characters of longer text, "b" and a blob's size.
func cell(kind string, c column) string {
	q := sqlIdent(kind, c.Name)
	if kind == MySQL {
		switch c.as {
		case "blob":
			return "IF(" + q + " IS NULL, NULL, CONCAT('b', LENGTH(" + q + ")))"
		case "num":
			if strings.HasPrefix(strings.ToLower(c.Type), "bit") {
				return "IF(" + q + " IS NULL, NULL, CONCAT('v', CAST(" + q + " AS UNSIGNED)))"
			}
			return "IF(" + q + " IS NULL, NULL, CONCAT('v', " + q + "))"
		}
		n := strconv.Itoa(sqliteCellText)
		return "IF(" + q + " IS NULL, NULL, IF(CHAR_LENGTH(" + q + ") > " + n + ", CONCAT('T', LEFT(" + q + ", " + n + ")), CONCAT('t', " + q + ")))"
	}
	switch c.as {
	case "blob":
		return "CASE WHEN " + q + " IS NULL THEN NULL ELSE 'b' || octet_length(" + q + ") END"
	case "num":
		return "CASE WHEN " + q + " IS NULL THEN NULL ELSE 'v' || " + q + "::text END"
	}
	n := strconv.Itoa(sqliteCellText)
	return "CASE WHEN " + q + " IS NULL THEN NULL WHEN length(" + q + "::text) > " + n +
		" THEN 'T' || left(" + q + "::text, " + n + ") ELSE 't' || " + q + "::text END"
}

// maxFilter bounds the text a filter looks for, as for SQLite.
const maxFilter = 1024

// filterSQL is the WHERE clause that keeps rows whose column, read as text,
// contains text, ignoring case as SQLite's LIKE does. The text reaches SQL in
// hex (lit), with LIKE's wildcards escaped by "!", so it is only ever looked
// for; "" when q filters nothing. q.Column must be a column of the table.
func filterSQL(kind string, q SQLiteQuery) string {
	if q.Column == "" || q.Contains == "" {
		return ""
	}
	pattern := lit(kind, "%"+strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(q.Contains)+"%")
	col := sqlIdent(kind, q.Column)
	if kind == MySQL {
		// Both sides in utf8mb4 with its default collation, so they compare
		// without a collation clash and without regard to case.
		return " WHERE CONVERT(" + col + " USING utf8mb4) LIKE " + pattern + " ESCAPE '!'"
	}
	return " WHERE " + col + "::text ILIKE " + pattern + " ESCAPE '!'"
}

// checkQuery reports a sort or filter column the table does not have, and a
// filter too long to send: the names reach SQL quoted, but an unknown one is
// a mistake to report, not to run.
func checkQuery(cols []column, q SQLiteQuery) error {
	for _, name := range []string{q.Sort, q.Column} {
		if name != "" && !slices.ContainsFunc(cols, func(c column) bool { return c.Name == name }) {
			return apperr.New(apperr.InvalidInput, "no such column")
		}
	}
	if len(q.Contains) > maxFilter {
		return apperr.New(apperr.InvalidInput, "the filter is too long")
	}
	return nil
}

// rowsSQL reads one page of schema.table (db.table for MySQL), each row a
// JSON array of cells.
func rowsSQL(kind, db, schema, table string, cols []column, offset int, q SQLiteQuery) string {
	exprs := make([]string, len(cols))
	for i, c := range cols {
		exprs[i] = cell(kind, c)
	}
	var b strings.Builder
	if kind == MySQL {
		b.WriteString("SELECT JSON_ARRAY(" + strings.Join(exprs, ", ") + ") FROM " + sqlIdent(MySQL, db) + "." + sqlIdent(MySQL, table))
	} else {
		b.WriteString("SELECT json_build_array(" + strings.Join(exprs, ", ") + ")::text FROM " + sqlIdent(Postgres, schema) + "." + sqlIdent(Postgres, table))
	}
	b.WriteString(filterSQL(kind, q))
	if q.Sort != "" {
		b.WriteString(" ORDER BY " + sqlIdent(kind, q.Sort))
		if q.Desc {
			b.WriteString(" DESC")
		}
	}
	b.WriteString(" LIMIT " + strconv.Itoa(sqlitePage+1) + " OFFSET " + strconv.Itoa(offset) + ";")
	return b.String()
}

// parseRow reads one JSON array of cells; ok is false for anything else.
func parseRow(r string, n int) ([]SQLiteCell, bool) {
	var vals []*string
	if json.Unmarshal([]byte(r), &vals) != nil || len(vals) != n {
		return nil, false
	}
	cells := make([]SQLiteCell, n)
	for i, v := range vals {
		if v == nil || *v == "" {
			cells[i] = SQLiteCell{Kind: "null"}
			continue
		}
		cells[i] = parseSQLiteCell(*v)
	}
	return cells, true
}

// Rows reads one page of up to sqlitePage rows of a table or view, read-only,
// from offset, sorted by q.Sort and filtered by q.Column and q.Contains when
// set. schema is PostgreSQL's; "" for MySQL.
func (s *Service) Rows(ctx context.Context, serverID, kind, db, schema, table string, offset int, q SQLiteQuery) (SQLiteRows, error) {
	if err := checkKind(kind); err != nil {
		return SQLiteRows{}, err
	}
	if badName(db) || badName(table) || (kind == Postgres && badName(schema)) || offset < 0 || offset > 1<<40 {
		return SQLiteRows{}, apperr.New(apperr.InvalidInput, "no such table, or a bad page")
	}
	if kind == MySQL {
		schema = ""
	}
	out, err := s.read(ctx, serverID, kind, db, columnsSQL(kind, db, schema, table))
	if err != nil {
		return SQLiteRows{}, err
	}
	cols := parseColumns(kind, out)
	if len(cols) == 0 {
		return SQLiteRows{}, apperr.New(apperr.NotFound, "no such table")
	}
	if err := checkQuery(cols, q); err != nil {
		return SQLiteRows{}, err
	}
	page := SQLiteRows{Offset: offset, Columns: []SQLiteColumn{}, Rows: [][]SQLiteCell{}, AllColumns: len(cols)}
	if len(cols) > sqliteMaxCols {
		cols = cols[:sqliteMaxCols]
	}
	for _, c := range cols {
		page.Columns = append(page.Columns, c.SQLiteColumn)
	}
	out, err = s.read(ctx, serverID, kind, db, rowsSQL(kind, db, schema, table, cols, offset, q))
	if err != nil {
		return SQLiteRows{}, err
	}
	for _, r := range rowsOf(kind, out) {
		cells, ok := parseRow(r, len(cols))
		if !ok {
			continue
		}
		if len(page.Rows) == sqlitePage {
			page.More = true
			break
		}
		page.Rows = append(page.Rows, cells)
	}
	return page, nil
}
