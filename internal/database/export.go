package database

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"davish/internal/apperr"
)

// Exporting a whole table to a file on this computer: CSV, JSON, XML or SQL
// INSERT statements. Unlike a page for the table view, every value is read
// in full, so the reads tag each cell with its kind and send text and
// blobs in forms that survive the trip unchanged: JSON strings and hex for
// MySQL and PostgreSQL, hex for SQLite (whose page reader replaces its row
// separators in text). The table is read read-only in batches, each its own
// statement, and written as it comes, so a large table never sits in memory.

// Export formats.
const (
	FormatCSV  = "csv"
	FormatJSON = "json"
	FormatXML  = "xml"
	FormatSQL  = "sql"
)

const (
	// exportBatch rows are read per statement.
	exportBatch = 1000
	// exportMaxRows and exportMaxBytes stop an export that would not end;
	// the result says it stopped there.
	exportMaxRows  = 1_000_000
	exportMaxBytes = 500 << 20
)

// ExportRequest names the table to export and how.
type ExportRequest struct {
	// Kind is MySQL, Postgres or SQLite.
	Kind string `json:"kind"`
	// DB is the database, or the SQLite file's path.
	DB string `json:"db"`
	// Schema is PostgreSQL's schema; "" elsewhere.
	Schema string `json:"schema,omitempty"`
	Table  string `json:"table"`
	// View says the table is a view, which PostgreSQL cannot order by ctid.
	View   bool   `json:"view,omitempty"`
	Format string `json:"format"`
	// Query sorts the rows, and for SQLite filters them, as the table view does.
	Query SQLiteQuery `json:"query"`
}

// ExportResult is what an export wrote.
type ExportResult struct {
	// Path is the file written; "" when the save dialog was cancelled.
	Path  string `json:"path,omitempty"`
	Rows  int64  `json:"rows"`
	Bytes int64  `json:"bytes"`
	// Canceled is set when the user stopped the export; nothing was written.
	Canceled bool `json:"canceled,omitempty"`
	// Capped is set when the export stopped at exportMaxRows or exportMaxBytes.
	Capped bool `json:"capped,omitempty"`
}

// ExportExt is the file extension of format, for the save dialog.
func ExportExt(format string) string {
	if format == FormatSQL {
		return "sql"
	}
	return format
}

// ExportFilename is the name the save dialog offers: the table's name,
// with what file names cannot hold replaced, and the format's extension.
func ExportFilename(table, format string) string {
	name := strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, table)
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "export"
	}
	if utf8.RuneCountInString(name) > 120 {
		name = string([]rune(name)[:120])
	}
	return name + "." + ExportExt(format)
}

// xval is one value read for an export.
type xval struct {
	// kind is 'n' (NULL), 'v' (a number), 't' (text) or 'b' (bytes).
	kind byte
	s    string
}

// --- reading -----------------------------------------------------------------

// exportCell reads one value of c in full for MySQL or PostgreSQL: NULL, or
// 'v', 't' or 'b' and the value, blobs in hex.
func exportCell(kind string, c column) string {
	q := sqlIdent(kind, c.Name)
	if kind == MySQL {
		switch c.as {
		case "blob":
			return "IF(" + q + " IS NULL, NULL, CONCAT('b', HEX(" + q + ")))"
		case "num":
			if strings.HasPrefix(strings.ToLower(c.Type), "bit") {
				return "IF(" + q + " IS NULL, NULL, CONCAT('v', CAST(" + q + " AS UNSIGNED)))"
			}
			return "IF(" + q + " IS NULL, NULL, CONCAT('v', " + q + "))"
		}
		return "IF(" + q + " IS NULL, NULL, CONCAT('t', " + q + "))"
	}
	switch c.as {
	case "blob":
		return "CASE WHEN " + q + " IS NULL THEN NULL ELSE 'b' || encode(" + q + ", 'hex') END"
	case "num":
		return "CASE WHEN " + q + " IS NULL THEN NULL ELSE 'v' || " + q + "::text END"
	}
	return "CASE WHEN " + q + " IS NULL THEN NULL ELSE 't' || " + q + "::text END"
}

// exportOrder is the ORDER BY that keeps batches from overlapping: the
// chosen sort, else the primary key, else PostgreSQL's ctid for a table.
// Without any, rows come in the engine's own order, which a table not
// written to meanwhile keeps.
func exportOrder(kind string, pk []string, view bool, q SQLiteQuery) string {
	quote := func(n string) string {
		if kind == SQLite {
			return quoteIdent(n)
		}
		return sqlIdent(kind, n)
	}
	if q.Sort != "" {
		o := " ORDER BY " + quote(q.Sort)
		if q.Desc {
			o += " DESC"
		}
		// Ties in the sorted column are broken by the key, so a batch
		// boundary inside them neither repeats nor drops a row.
		for _, k := range pk {
			if k != q.Sort {
				o += ", " + quote(k)
			}
		}
		return o
	}
	if len(pk) > 0 {
		parts := make([]string, len(pk))
		for i, k := range pk {
			parts[i] = quote(k)
		}
		return " ORDER BY " + strings.Join(parts, ", ")
	}
	if kind == Postgres && !view {
		return " ORDER BY ctid"
	}
	return ""
}

// exportRowsSQL reads one batch of a MySQL or PostgreSQL table.
func exportRowsSQL(r ExportRequest, cols []column, offset int) string {
	exprs := make([]string, len(cols))
	var pk []string
	for i, c := range cols {
		exprs[i] = exportCell(r.Kind, c)
		if c.PK {
			pk = append(pk, c.Name)
		}
	}
	var b strings.Builder
	if r.Kind == MySQL {
		b.WriteString("SELECT JSON_ARRAY(" + strings.Join(exprs, ", ") + ") FROM " + sqlIdent(MySQL, r.DB) + "." + sqlIdent(MySQL, r.Table))
	} else {
		b.WriteString("SELECT json_build_array(" + strings.Join(exprs, ", ") + ")::text FROM " + sqlIdent(Postgres, r.Schema) + "." + sqlIdent(Postgres, r.Table))
	}
	b.WriteString(exportOrder(r.Kind, pk, r.View, r.Query))
	b.WriteString(" LIMIT " + strconv.Itoa(exportBatch) + " OFFSET " + strconv.Itoa(offset) + ";")
	return b.String()
}

// parseExportRow reads one JSON array of tagged values.
func parseExportRow(r string, n int) ([]xval, bool) {
	var vals []*string
	if json.Unmarshal([]byte(r), &vals) != nil || len(vals) != n {
		return nil, false
	}
	row := make([]xval, n)
	for i, v := range vals {
		x, ok := tagged(v)
		if !ok {
			return nil, false
		}
		row[i] = x
	}
	return row, true
}

// tagged turns a value read with exportCell into an xval, decoding hex.
func tagged(v *string) (xval, bool) {
	if v == nil || *v == "" {
		return xval{kind: 'n'}, true
	}
	s := *v
	switch s[0] {
	case 'v', 't':
		return xval{kind: s[0], s: s[1:]}, true
	case 'b':
		b, err := hex.DecodeString(s[1:])
		return xval{kind: 'b', s: string(b)}, err == nil
	}
	return xval{}, false
}

// sqliteExportSQL reads one batch of an SQLite table: each cell is n, or
// b, t (both in hex, so no byte is lost or mistaken for a separator) or v
// and the number.
func sqliteExportSQL(r ExportRequest, cols []SQLiteColumn, offset int) string {
	var b strings.Builder
	b.WriteString(sqliteSeparators + "SELECT ")
	var pk []string
	for i, c := range cols {
		if i > 0 {
			b.WriteString(", ")
		}
		q := quoteIdent(c.Name)
		b.WriteString("CASE typeof(" + q + ") WHEN 'null' THEN 'n' WHEN 'blob' THEN 'b' || hex(" + q + ")" +
			" WHEN 'text' THEN 't' || hex(CAST(" + q + " AS BLOB)) ELSE 'v' || " + q + " END")
		if c.PK {
			pk = append(pk, c.Name)
		}
	}
	b.WriteString(" FROM " + quoteIdent(r.Table))
	if r.Query.Column != "" && r.Query.Contains != "" {
		b.WriteString(" WHERE CAST(" + quoteIdent(r.Query.Column) + " AS TEXT) LIKE " + likeText(r.Query.Contains))
	}
	b.WriteString(exportOrder(SQLite, pk, r.View, r.Query))
	b.WriteString(" LIMIT " + strconv.Itoa(exportBatch) + " OFFSET " + strconv.Itoa(offset) + ";\n")
	return b.String()
}

// parseSQLiteExportCell reads one sqliteExportSQL cell.
func parseSQLiteExportCell(s string) (xval, bool) {
	if s == "" || s == "n" {
		return xval{kind: 'n'}, true
	}
	switch s[0] {
	case 'v':
		return xval{kind: 'v', s: s[1:]}, true
	case 't', 'b':
		b, err := hex.DecodeString(s[1:])
		return xval{kind: s[0], s: string(b)}, err == nil
	}
	return xval{}, false
}

// exportSource reads a table's columns once, then its rows a batch at a time.
type exportSource struct {
	names []string
	types []string
	batch func(ctx context.Context, offset int) ([][]xval, error)
}

func (s *Service) exportSource(ctx context.Context, serverID string, r ExportRequest) (exportSource, error) {
	if r.Kind == SQLite {
		return s.sqliteExportSource(ctx, serverID, r)
	}
	if err := checkKind(r.Kind); err != nil {
		return exportSource{}, err
	}
	if badName(r.DB) || badName(r.Table) || (r.Kind == Postgres && badName(r.Schema)) {
		return exportSource{}, apperr.New(apperr.InvalidInput, "no such table")
	}
	if r.Query.Column != "" || r.Query.Contains != "" {
		return exportSource{}, apperr.New(apperr.InvalidInput, "filtering is not offered here")
	}
	if r.Kind == MySQL {
		r.Schema = ""
	}
	out, err := s.read(ctx, serverID, r.Kind, r.DB, columnsSQL(r.Kind, r.DB, r.Schema, r.Table))
	if err != nil {
		return exportSource{}, err
	}
	cols := parseColumns(r.Kind, out)
	if len(cols) == 0 {
		return exportSource{}, apperr.New(apperr.NotFound, "no such table")
	}
	if r.Query.Sort != "" && !slices.ContainsFunc(cols, func(c column) bool { return c.Name == r.Query.Sort }) {
		return exportSource{}, apperr.New(apperr.InvalidInput, "no such column")
	}
	src := exportSource{}
	for _, c := range cols {
		src.names = append(src.names, c.Name)
		src.types = append(src.types, c.as)
	}
	src.batch = func(ctx context.Context, offset int) ([][]xval, error) {
		out, err := s.read(ctx, serverID, r.Kind, r.DB, exportRowsSQL(r, cols, offset))
		if err != nil {
			return nil, err
		}
		var rows [][]xval
		for _, line := range rowsOf(r.Kind, out) {
			row, ok := parseExportRow(line, len(cols))
			if !ok {
				return nil, apperr.New(apperr.Internal, "a row could not be read")
			}
			rows = append(rows, row)
		}
		return rows, nil
	}
	return src, nil
}

func (s *Service) sqliteExportSource(ctx context.Context, serverID string, r ExportRequest) (exportSource, error) {
	if err := checkSQLitePath(r.DB); err != nil {
		return exportSource{}, err
	}
	if badName(r.Table) {
		return exportSource{}, apperr.New(apperr.InvalidInput, "no such table")
	}
	if len(r.Query.Contains) > 1024 {
		return exportSource{}, apperr.New(apperr.InvalidInput, "the filter is too long")
	}
	out, _, err := s.runSQLite(ctx, serverID, r.DB, sqliteColumnsSQL(r.Table))
	if err != nil {
		return exportSource{}, err
	}
	var cols []SQLiteColumn
	for _, c := range splitSQLite(out) {
		if len(c) == 3 {
			cols = append(cols, SQLiteColumn{Name: c[0], Type: c[1], PK: c[2] != "0"})
		}
	}
	if len(cols) == 0 {
		return exportSource{}, apperr.New(apperr.NotFound, "no such table")
	}
	for _, c := range []string{r.Query.Sort, r.Query.Column} {
		if c != "" && !slices.ContainsFunc(cols, func(x SQLiteColumn) bool { return x.Name == c }) {
			return exportSource{}, apperr.New(apperr.InvalidInput, "no such column")
		}
	}
	src := exportSource{}
	for _, c := range cols {
		src.names = append(src.names, c.Name)
		src.types = append(src.types, "")
	}
	src.batch = func(ctx context.Context, offset int) ([][]xval, error) {
		out, _, err := s.runSQLite(ctx, serverID, r.DB, sqliteExportSQL(r, cols, offset))
		if err != nil {
			return nil, err
		}
		var rows [][]xval
		for _, cells := range splitSQLite(out) {
			if len(cells) != len(cols) {
				// sqlite3 ends its output with a newline after the last row.
				if len(cells) == 1 && strings.TrimSpace(cells[0]) == "" {
					continue
				}
				return nil, apperr.New(apperr.Internal, "a row could not be read")
			}
			row := make([]xval, len(cells))
			for i, c := range cells {
				x, ok := parseSQLiteExportCell(strings.TrimLeft(c, "\n"))
				if !ok {
					return nil, apperr.New(apperr.Internal, "a row could not be read")
				}
				row[i] = x
			}
			rows = append(rows, row)
		}
		return rows, nil
	}
	return src, nil
}

// --- writing -----------------------------------------------------------------

// countWriter counts the bytes written through it.
type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// exportWriter writes one format.
type exportWriter interface {
	begin(names []string) error
	row(vals []xval) error
	end() error
}

func newExportWriter(format string, w io.Writer, r ExportRequest) (exportWriter, error) {
	switch format {
	case FormatCSV:
		return &csvWriter{w: csv.NewWriter(w)}, nil
	case FormatJSON:
		return &jsonWriter{w: w}, nil
	case FormatXML:
		return &xmlWriter{w: w, table: r.Table}, nil
	case FormatSQL:
		return &sqlWriter{w: w, kind: r.Kind, target: insertTarget(r)}, nil
	}
	return nil, apperr.New(apperr.InvalidInput, "unknown export format")
}

// blobText is how bytes are written where only text fits: base64.
func blobText(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

type csvWriter struct{ w *csv.Writer }

func (c *csvWriter) begin(names []string) error { return c.w.Write(names) }

func (c *csvWriter) row(vals []xval) error {
	rec := make([]string, len(vals))
	for i, v := range vals {
		switch v.kind {
		case 'n':
		case 'b':
			rec[i] = blobText(v.s)
		default:
			rec[i] = v.s
		}
	}
	return c.w.Write(rec)
}

func (c *csvWriter) end() error {
	c.w.Flush()
	return c.w.Error()
}

// jsonNumber matches what JSON takes as a number as written.
var jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

type jsonWriter struct {
	w     io.Writer
	names []string
	rows  int
}

func (j *jsonWriter) begin(names []string) error {
	j.names = names
	_, err := io.WriteString(j.w, "[")
	return err
}

func jsonString(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func (j *jsonWriter) row(vals []xval) error {
	var b strings.Builder
	if j.rows > 0 {
		b.WriteString(",")
	}
	b.WriteString("\n  {")
	for i, v := range vals {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(jsonString(j.names[i]) + ": ")
		switch {
		case v.kind == 'n':
			b.WriteString("null")
		case v.kind == 'v' && jsonNumber.MatchString(v.s):
			b.WriteString(v.s)
		case v.kind == 'b':
			b.WriteString(jsonString(blobText(v.s)))
		default:
			b.WriteString(jsonString(v.s))
		}
	}
	b.WriteString("}")
	j.rows++
	_, err := io.WriteString(j.w, b.String())
	return err
}

func (j *jsonWriter) end() error {
	tail := "]\n"
	if j.rows > 0 {
		tail = "\n]\n"
	}
	_, err := io.WriteString(j.w, tail)
	return err
}

type xmlWriter struct {
	w     io.Writer
	table string
	names []string
}

// xmlText escapes s for XML text or an attribute value; characters XML
// cannot hold become U+FFFD.
func xmlText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func (x *xmlWriter) begin(names []string) error {
	x.names = names
	_, err := io.WriteString(x.w, `<?xml version="1.0" encoding="UTF-8"?>`+"\n"+`<table name="`+xmlText(x.table)+`">`+"\n")
	return err
}

func (x *xmlWriter) row(vals []xval) error {
	var b strings.Builder
	b.WriteString("  <row>\n")
	for i, v := range vals {
		name := xmlText(x.names[i])
		switch v.kind {
		case 'n':
			b.WriteString(`    <column name="` + name + `" null="true"/>` + "\n")
		case 'b':
			b.WriteString(`    <column name="` + name + `" encoding="base64">` + blobText(v.s) + "</column>\n")
		default:
			b.WriteString(`    <column name="` + name + `">` + xmlText(v.s) + "</column>\n")
		}
	}
	b.WriteString("  </row>\n")
	_, err := io.WriteString(x.w, b.String())
	return err
}

func (x *xmlWriter) end() error {
	_, err := io.WriteString(x.w, "</table>\n")
	return err
}

// insertTarget is the table named in INSERT statements: schema.table for a
// PostgreSQL schema other than public, else the table alone, so the file
// loads into another database of any name.
func insertTarget(r ExportRequest) string {
	switch r.Kind {
	case SQLite:
		return quoteIdent(r.Table)
	case Postgres:
		if r.Schema != "" && r.Schema != "public" {
			return sqlIdent(Postgres, r.Schema) + "." + sqlIdent(Postgres, r.Table)
		}
	}
	return sqlIdent(r.Kind, r.Table)
}

type sqlWriter struct {
	w      io.Writer
	kind   string
	target string
	cols   string
}

func (q *sqlWriter) begin(names []string) error {
	quoted := make([]string, len(names))
	for i, n := range names {
		if q.kind == SQLite {
			quoted[i] = quoteIdent(n)
		} else {
			quoted[i] = sqlIdent(q.kind, n)
		}
	}
	q.cols = strings.Join(quoted, ", ")
	return nil
}

// sqlLiteral is v as a literal for kind. MySQL text with a backslash or a
// control character goes in hex, so the file means the same whether or not
// the server reads backslashes as escapes (NO_BACKSLASH_ESCAPES).
func sqlLiteral(kind string, v xval) string {
	switch v.kind {
	case 'n':
		return "NULL"
	case 'v':
		if jsonNumber.MatchString(v.s) {
			return v.s
		}
	case 'b':
		h := hex.EncodeToString([]byte(v.s))
		if kind == Postgres {
			return "decode('" + h + "', 'hex')"
		}
		return "X'" + h + "'"
	}
	if kind == MySQL && (strings.ContainsAny(v.s, `\`) || hasControl(v.s) || !utf8.ValidString(v.s)) {
		return "_utf8mb4 X'" + hex.EncodeToString([]byte(v.s)) + "'"
	}
	return "'" + strings.ReplaceAll(v.s, "'", "''") + "'"
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return true
		}
	}
	return false
}

func (q *sqlWriter) row(vals []xval) error {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = sqlLiteral(q.kind, v)
	}
	_, err := io.WriteString(q.w, "INSERT INTO "+q.target+" ("+q.cols+") VALUES ("+strings.Join(parts, ", ")+");\n")
	return err
}

func (q *sqlWriter) end() error { return nil }

// --- running -----------------------------------------------------------------

// exportTo reads r's table batch by batch into w in r.Format; progress, when
// set, hears the rows written so far after each batch.
func (s *Service) exportTo(ctx context.Context, serverID string, r ExportRequest, w io.Writer, progress func(rows int64)) (ExportResult, error) {
	src, err := s.exportSource(ctx, serverID, r)
	if err != nil {
		if ctx.Err() != nil {
			return ExportResult{}, ctx.Err()
		}
		return ExportResult{}, err
	}
	cw := &countWriter{w: w}
	ew, err := newExportWriter(r.Format, cw, r)
	if err != nil {
		return ExportResult{}, err
	}
	if err := ew.begin(src.names); err != nil {
		return ExportResult{}, err
	}
	var res ExportResult
	for offset := 0; ; offset += exportBatch {
		// A cancelled export returns context.Canceled, as transfers do.
		if err := ctx.Err(); err != nil {
			return res, err
		}
		bctx, cancel := context.WithTimeout(ctx, readTimeout)
		rows, err := src.batch(bctx, offset)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			return res, err
		}
		for _, row := range rows {
			if err := ew.row(row); err != nil {
				return res, err
			}
			res.Rows++
			if res.Rows >= exportMaxRows || cw.n >= exportMaxBytes {
				res.Capped = true
				break
			}
		}
		if progress != nil {
			progress(res.Rows)
		}
		if res.Capped || len(rows) < exportBatch {
			break
		}
	}
	if err := ew.end(); err != nil {
		return res, err
	}
	res.Bytes = cw.n
	return res, nil
}

// ExportToFile writes the export to path on this computer. It writes a
// temporary file beside path, readable by this user only (the rows are the
// server's data), and moves it into place only once complete, so a failed
// or cancelled export leaves nothing half written under path.
func (s *Service) ExportToFile(ctx context.Context, serverID string, r ExportRequest, path string, progress func(rows int64)) (ExportResult, error) {
	if !filepath.IsAbs(path) {
		return ExportResult{}, apperr.New(apperr.InvalidInput, "the export needs a full path")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".davish-export-*")
	if err != nil {
		return ExportResult{}, apperr.Wrap(apperr.Internal, "cannot write the export", err)
	}
	tmp := f.Name()
	done := false
	defer func() {
		if !done {
			f.Close()      //nolint:errcheck,gosec // failed anyway
			os.Remove(tmp) //nolint:errcheck,gosec // best effort
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		return ExportResult{}, apperr.Wrap(apperr.Internal, "cannot write the export", err)
	}
	bw := bufio.NewWriterSize(f, 1<<16)
	res, err := s.exportTo(ctx, serverID, r, bw, progress)
	if err == nil {
		err = bw.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = f.Close()
	}
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) || errors.Is(err, context.Canceled) {
			return res, err
		}
		return res, apperr.Wrap(apperr.Internal, "cannot write the export", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return res, apperr.Wrap(apperr.Internal, "cannot write the export", err)
	}
	done = true
	return res, nil
}

// Export runs ExportToFile as the one export in progress, which
// CancelExport stops. A second export while one runs is refused.
func (s *Service) Export(ctx context.Context, serverID string, r ExportRequest, path string, progress func(rows int64)) (ExportResult, error) {
	res, err := s.oneExport(ctx, func(ctx context.Context) (ExportResult, error) {
		return s.ExportToFile(ctx, serverID, r, path, progress)
	})
	if err != nil || res.Canceled {
		return res, err
	}
	res.Path = path
	s.mu.Lock()
	if s.exported == nil {
		s.exported = map[string]bool{}
	}
	s.exported[filepath.Clean(path)] = true
	s.mu.Unlock()
	return res, nil
}

// ServerFiles writes new files on a server; fs.Service does.
type ServerFiles interface {
	WriteNew(ctx context.Context, serverID, p string, fill func(io.Writer) error) error
}

// UseServerFiles lets exports be saved on the server itself.
func (s *Service) UseServerFiles(f ServerFiles) { s.files = f }

// ExportToServer writes a table, as Export does, to the new file path on
// the same server, readable by the SSH user only. It never replaces a file
// already there.
func (s *Service) ExportToServer(ctx context.Context, serverID string, r ExportRequest, path string, progress func(rows int64)) (ExportResult, error) {
	if s.files == nil {
		return ExportResult{}, apperr.New(apperr.Internal, "no file access")
	}
	res, err := s.oneExport(ctx, func(ctx context.Context) (ExportResult, error) {
		var res ExportResult
		err := s.files.WriteNew(ctx, serverID, path, func(w io.Writer) error {
			var err error
			res, err = s.exportTo(ctx, serverID, r, w, progress)
			return err
		})
		return res, err
	})
	if err != nil || res.Canceled {
		return res, err
	}
	res.Path = path
	return res, nil
}

// oneExport runs run as the one export in progress, which CancelExport
// stops; a stopped export reports Canceled with no error.
func (s *Service) oneExport(ctx context.Context, run func(context.Context) (ExportResult, error)) (ExportResult, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.cancelExport != nil {
		s.mu.Unlock()
		return ExportResult{}, apperr.New(apperr.InvalidInput, "an export is already running")
	}
	s.cancelExport = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.cancelExport = nil
		s.mu.Unlock()
	}()
	res, err := run(ctx)
	if errors.Is(err, context.Canceled) {
		return ExportResult{Canceled: true}, nil
	}
	return res, err
}

// CancelExport stops the export in progress; nothing runs, nothing happens.
func (s *Service) CancelExport() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelExport != nil {
		s.cancelExport()
	}
}
