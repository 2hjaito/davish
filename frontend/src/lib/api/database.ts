// Typed wrappers for the database bindings (internal/app/database.go).
import * as App from '../../../wailsjs/go/app/App'

export type DBKind = 'mysql' | 'postgres' | 'mongo'

export interface DB {
  name: string
  /** Bytes. */
  size: number
  /** MongoDB's collections. */
  collections?: number
}

export interface DBEngine {
  kind: DBKind
  installed: boolean
  /** Only root may connect; client opens it in a terminal. */
  needsRoot: boolean
  /** sudo would let the user in once given the session's password (ADR 0018). */
  askSudo?: boolean
  /** MongoDB wants a login Davish does not have. */
  needsAuth?: boolean
  /** Only root answers, and the server has no such system user: a container. */
  container?: boolean
  /** The container the engine is reached in with docker exec; no dump or restore there. */
  via?: string
  /** The connection string in use, its password masked. */
  login?: string
  client: string
  dbs: DB[]
  error?: string
}

/** A new database's login: shown once, never stored. */
export interface DBLogin {
  database: string
  user: string
  password: string
}

export const databaseList = (serverID: string): Promise<DBEngine[]> =>
  App.DatabaseList(serverID) as Promise<DBEngine[]>

export const databaseCreateSQL = (kind: DBKind, db: string, user: string): Promise<string> =>
  App.DatabaseCreateSQL(kind, db, user)

export const databaseCreate = (
  serverID: string,
  kind: DBKind,
  db: string,
  user: string,
): Promise<DBLogin> => App.DatabaseCreate(serverID, kind, db, user)

export const databaseDropSQL = (kind: DBKind, db: string): Promise<string> =>
  App.DatabaseDropSQL(kind, db)

export const databaseDrop = (
  serverID: string,
  kind: DBKind,
  db: string,
  sql: string,
): Promise<void> => App.DatabaseDrop(serverID, kind, db, sql)

/** Writes a database to ~/db-backups; resolves to the file's path. */
export const databaseDump = (serverID: string, kind: DBKind, db: string): Promise<string> =>
  App.DatabaseDump(serverID, kind, db)

/** Dumps of a database, or backups of a SQLite file by its backup name. */
export const databaseDumps = (
  serverID: string,
  kind: DBKind | 'sqlite',
  db: string,
): Promise<string[]> => App.DatabaseDumps(serverID, kind, db)

export const databaseRestoreCommand = (
  serverID: string,
  kind: DBKind,
  db: string,
  file: string,
): Promise<string> => App.DatabaseRestoreCommand(serverID, kind, db, file)

export const databaseRestore = (
  serverID: string,
  kind: DBKind,
  db: string,
  file: string,
  command: string,
): Promise<void> => App.DatabaseRestore(serverID, kind, db, file, command)

/** Logs in to the server's MongoDB; kept in the keychain once it works. */
export const databaseMongoConnect = (serverID: string, uri: string): Promise<void> =>
  App.DatabaseMongoConnect(serverID, uri)

/** Removes the server's MongoDB login from the keychain. */
export const databaseMongoForget = (serverID: string): Promise<void> =>
  App.DatabaseMongoForget(serverID)

/** A database server Find saw running. */
export interface Running {
  kind: DBKind
  /** 0 when unknown. */
  port: number
  bind?: string
  /** MongoDB's authorization. */
  auth?: 'on' | 'off' | ''
}

export interface SQLiteFile {
  path: string
  size: number
  /** Only root can read it, through sudo -n. */
  root: boolean
}

/** What Find saw on the server (internal/database.Found). */
export interface Found {
  running: Running[]
  sqlite: SQLiteFile[]
  /** The sqlite3 client is installed. */
  sqlite3: boolean
}

/** Looks for database servers and SQLite files, changing nothing. */
export const databaseFind = (serverID: string): Promise<Found> =>
  App.DatabaseFind(serverID) as Promise<Found>

export interface SQLiteInfo {
  path: string
  size: number
  journal: string
  tables: { name: string; rows: number }[]
  root: boolean
  /** The name its backups go under in ~/db-backups. */
  backup: string
}

export const databaseSQLite = (serverID: string, file: string): Promise<SQLiteInfo> =>
  App.DatabaseSQLite(serverID, file) as Promise<SQLiteInfo>

export interface SQLiteCell {
  /** null, num, text or blob. */
  k: 'null' | 'num' | 'text' | 'blob'
  v?: string
  /** The text was longer and is cut. */
  cut?: boolean
  /** A blob's size in bytes; its content is never read. */
  size?: number
}

export interface SQLiteRows {
  columns: { name: string; type: string; pk: boolean }[]
  /** All the table's columns, when more than shown. */
  allColumns: number
  rows: SQLiteCell[][]
  offset: number
  more: boolean
}

/** Sort by a column, and keep rows whose column contains some text. */
export interface SQLiteQuery {
  sort?: string
  desc?: boolean
  column?: string
  contains?: string
}

/** Reads one page (up to 100 rows) of a SQLite table, read-only. */
export const databaseSQLiteRows = (
  serverID: string,
  file: string,
  table: string,
  offset: number,
  query: SQLiteQuery = {},
): Promise<SQLiteRows> =>
  App.DatabaseSQLiteRows(serverID, file, table, offset, query) as Promise<SQLiteRows>

/** One table or view of a MySQL or PostgreSQL database (M71). */
export interface DBTable {
  /** PostgreSQL's schema; absent for MySQL. */
  schema?: string
  name: string
  view?: boolean
  /** The engine's estimate; -1 when it has none. */
  rows: number
  size: number
}

/** Lists the tables and views of a MySQL or PostgreSQL database, read-only. */
export const databaseTables = (serverID: string, kind: DBKind, db: string): Promise<DBTable[]> =>
  App.DatabaseTables(serverID, kind, db) as Promise<DBTable[]>

/** Reads one page of a MySQL or PostgreSQL table, read-only; sort only. */
export const databaseRows = (
  serverID: string,
  kind: DBKind,
  db: string,
  schema: string,
  table: string,
  offset: number,
  query: SQLiteQuery = {},
): Promise<SQLiteRows> =>
  App.DatabaseRows(serverID, kind, db, schema, table, offset, query) as Promise<SQLiteRows>

/** A file format a table exports to. */
export type ExportFormat = 'csv' | 'json' | 'xml' | 'sql'

/** The table to export, and how. */
export interface ExportRequest {
  kind: DBKind | 'sqlite'
  /** The database, or the SQLite file's path. */
  db: string
  schema?: string
  table: string
  view?: boolean
  format: ExportFormat
  /** The sort, and for SQLite the filter, as the table view has them. */
  query: SQLiteQuery
}

/** What an export wrote; no path when the save dialog was cancelled. */
export interface ExportResult {
  path?: string
  rows: number
  bytes: number
  capped?: boolean
  canceled?: boolean
}

/** Asks where to save, then writes the whole table there, read-only. */
export const databaseExport = (
  serverID: string,
  req: ExportRequest,
  title: string,
): Promise<ExportResult> =>
  App.DatabaseExport(serverID, req as never, title) as Promise<ExportResult>

/** Stops the export running. */
export const databaseExportCancel = (): Promise<void> => App.DatabaseExportCancel()

/** Writes the table to the new file path on the server; never replaces one. */
export const databaseExportServer = (
  serverID: string,
  req: ExportRequest,
  path: string,
): Promise<ExportResult> =>
  App.DatabaseExportServer(serverID, req as never, path) as Promise<ExportResult>

/** The start of a file an export wrote. */
export interface ExportPreview {
  text: string
  /** Set when the file is longer than text. */
  truncated?: boolean
  bytes: number
}

/** Reads the start of a file this run's exports wrote; others are refused. */
export const databaseExportPreview = (path: string): Promise<ExportPreview> =>
  App.DatabaseExportPreview(path) as Promise<ExportPreview>

/** Shows a file this run's exports wrote in Finder, Explorer or the file manager. */
export const databaseExportReveal = (path: string): Promise<void> => App.DatabaseExportReveal(path)

/** What restoring a dump would do to a database's tables (INCIDENT-296). */
export interface RestorePlan {
  /** Dropped and written again from the dump (MySQL). */
  replaced: string[]
  /** Already there; a PostgreSQL restore stops at the first of these. */
  clash: string[]
  added: string[]
  kept: string[]
}

/** Works out a restore before it runs: the dump's tables against the database's. */
export const databaseRestorePlan = (
  serverID: string,
  kind: DBKind,
  db: string,
  file: string,
): Promise<RestorePlan> => App.DatabaseRestorePlan(serverID, kind, db, file) as Promise<RestorePlan>

/** Copies a SQLite file to ~/db-backups; resolves to the backup's path. */
export const databaseSQLiteBackup = (serverID: string, file: string): Promise<string> =>
  App.DatabaseSQLiteBackup(serverID, file)

/** The line that puts a backup back, for a terminal. */
export const databaseSQLiteRestoreLine = (file: string, backup: string): Promise<string> =>
  App.DatabaseSQLiteRestoreLine(file, backup)

/** A file name SQLite databases are often saved under. */
export const looksLikeSQLite = (name: string): boolean => /\.(db|sqlite3?)$/i.test(name)
