package app

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/database"
	"davish/internal/events"
)

// DatabaseList returns the MariaDB/MySQL, PostgreSQL and MongoDB databases.
func (a *App) DatabaseList(serverID string) ([]database.Engine, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.databases.List(a.ctx, serverID)
}

// DatabaseCreateSQL is the statement that makes a database and its user,
// with the password masked.
func (a *App) DatabaseCreateSQL(kind, db, user string) (string, error) {
	return database.CreateSQL(kind, db, user)
}

// DatabaseCreate makes a database and its user with a random password,
// returned once and never stored.
func (a *App) DatabaseCreate(serverID, kind, db, user string) (database.CreateResult, error) {
	if err := a.lock.Check(); err != nil {
		return database.CreateResult{}, err
	}
	return a.databases.Create(a.change(), serverID, kind, db, user)
}

// DatabaseDropSQL is the statement that deletes a database.
func (a *App) DatabaseDropSQL(kind, db string) (string, error) {
	return database.DropSQL(kind, db)
}

// DatabaseDrop runs the confirmed statement of DatabaseDropSQL.
func (a *App) DatabaseDrop(serverID, kind, db, sql string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.databases.Drop(a.change(), serverID, kind, db, sql)
}

// DatabaseDump writes a database to ~/db-backups and returns the file.
func (a *App) DatabaseDump(serverID, kind, db string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.databases.Dump(a.change(), serverID, kind, db)
}

// DatabaseDumps lists a database's dumps in ~/db-backups, newest first.
func (a *App) DatabaseDumps(serverID, kind, db string) ([]string, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.databases.Dumps(a.ctx, serverID, kind, db)
}

// DatabaseRestoreCommand is the line that loads a dump into a database.
func (a *App) DatabaseRestoreCommand(serverID, kind, db, file string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.databases.RestoreCommand(a.ctx, serverID, kind, db, file)
}

// DatabaseRestore runs the confirmed line of DatabaseRestoreCommand.
func (a *App) DatabaseRestore(serverID, kind, db, file, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.databases.Restore(a.change(), serverID, kind, db, file, command)
}

// DatabaseMongoConnect logs in to the server's MongoDB with a connection
// string and keeps it in the keychain once it works.
func (a *App) DatabaseMongoConnect(serverID, uri string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.databases.ConnectMongo(a.ctx, serverID, uri)
}

// DatabaseMongoForget removes the server's MongoDB login from the keychain.
func (a *App) DatabaseMongoForget(serverID string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.databases.ForgetMongo(serverID)
}

// DatabaseFind looks for database servers and SQLite files on the server,
// changing nothing.
func (a *App) DatabaseFind(serverID string) (database.Found, error) {
	if err := a.lock.Check(); err != nil {
		return database.Found{}, err
	}
	return a.databases.Find(a.ctx, serverID)
}

// DatabaseSQLite reads the tables of a SQLite file on the server.
func (a *App) DatabaseSQLite(serverID, file string) (database.SQLiteInfo, error) {
	if err := a.lock.Check(); err != nil {
		return database.SQLiteInfo{}, err
	}
	return a.databases.InspectSQLite(a.ctx, serverID, file)
}

// DatabaseSQLiteBackup copies a SQLite file to ~/db-backups.
func (a *App) DatabaseSQLiteBackup(serverID, file string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.databases.BackupSQLite(a.change(), serverID, file)
}

// DatabaseSQLiteRestoreLine is the line that puts a backup back, for a
// terminal.
func (a *App) DatabaseSQLiteRestoreLine(file, backup string) (string, error) {
	return database.SQLiteRestoreLine(file, backup)
}

// DatabaseSQLiteRows reads one page of a SQLite table, read-only.
func (a *App) DatabaseSQLiteRows(serverID, file, table string, offset int, q database.SQLiteQuery) (database.SQLiteRows, error) {
	if err := a.lock.Check(); err != nil {
		return database.SQLiteRows{}, err
	}
	return a.databases.RowsSQLite(a.ctx, serverID, file, table, offset, q)
}

// DatabaseTables lists the tables and views of a MySQL or PostgreSQL
// database, read-only (M71).
func (a *App) DatabaseTables(serverID, kind, db string) ([]database.Table, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.databases.Tables(a.ctx, serverID, kind, db)
}

// DatabaseRows reads one page of a MySQL or PostgreSQL table, read-only.
// schema is PostgreSQL's; "" for MySQL.
func (a *App) DatabaseRows(serverID, kind, db, schema, table string, offset int, q database.SQLiteQuery) (database.SQLiteRows, error) {
	if err := a.lock.Check(); err != nil {
		return database.SQLiteRows{}, err
	}
	return a.databases.Rows(a.ctx, serverID, kind, db, schema, table, offset, q)
}

// DatabaseRestorePlan says what restoring file into db would do to its
// tables, before anything runs: replaced, stopping the restore, added, kept.
func (a *App) DatabaseRestorePlan(serverID, kind, db, file string) (database.RestorePlan, error) {
	if err := a.lock.Check(); err != nil {
		return database.RestorePlan{}, err
	}
	return a.databases.PlanRestore(a.ctx, serverID, kind, db, file)
}

// DatabaseExport asks where to save a table, then writes it there in full
// as CSV, JSON, XML or SQL INSERT statements, reading it read-only. Progress
// arrives as database:export events; an empty Path means the dialog was
// cancelled.
func (a *App) DatabaseExport(serverID string, r database.ExportRequest, title string) (database.ExportResult, error) {
	if err := a.lock.Check(); err != nil {
		return database.ExportResult{}, err
	}
	ctx, err := a.desktop()
	if err != nil {
		return database.ExportResult{}, err
	}
	path, err := runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		Title:           title,
		DefaultFilename: database.ExportFilename(r.Table, r.Format),
	})
	if err != nil || path == "" {
		return database.ExportResult{}, err
	}
	progress := func(rows int64) {
		emitter{a}.Emit(events.DatabaseExport, map[string]any{"serverID": serverID, "rows": rows})
	}
	return a.databases.Export(a.ctx, serverID, r, path, progress)
}

// DatabaseExportServer writes a table, as DatabaseExport does, to the new
// file path on the server itself; it never replaces a file already there.
func (a *App) DatabaseExportServer(serverID string, r database.ExportRequest, path string) (database.ExportResult, error) {
	if err := a.lock.Check(); err != nil {
		return database.ExportResult{}, err
	}
	progress := func(rows int64) {
		emitter{a}.Emit(events.DatabaseExport, map[string]any{"serverID": serverID, "rows": rows})
	}
	return a.databases.ExportToServer(a.ctx, serverID, r, path, progress)
}

// DatabaseExportPreview reads the start of a file an export wrote, to show
// it read-only.
func (a *App) DatabaseExportPreview(path string) (database.ExportPreview, error) {
	if err := a.lock.Check(); err != nil {
		return database.ExportPreview{}, err
	}
	return a.databases.PreviewExport(path)
}

// DatabaseExportReveal shows a file an export wrote in the file manager.
func (a *App) DatabaseExportReveal(path string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.databases.RevealExport(a.ctx, path)
}

// DatabaseExportCancel stops the export in progress.
func (a *App) DatabaseExportCancel() {
	a.databases.CancelExport()
}
