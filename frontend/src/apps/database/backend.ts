// The database calls, or demo data in the plain browser preview.
import {
  databaseCreate,
  databaseCreateSQL,
  databaseDrop,
  databaseDropSQL,
  databaseDump,
  databaseDumps,
  databaseExport,
  databaseExportCancel,
  databaseExportPreview,
  databaseExportServer,
  databaseExportReveal,
  databaseFind,
  databaseMongoConnect,
  databaseMongoForget,
  databaseRestore,
  databaseRestoreCommand,
  databaseList,
  databaseSQLite,
  databaseSQLiteBackup,
  databaseSQLiteRestoreLine,
  databaseSQLiteRows,
  databaseTables,
  databaseRestorePlan,
  databaseRows,
  type DBEngine,
  type DBKind,
  type DBTable,
  type ExportPreview,
  type ExportRequest,
  type ExportResult,
  type RestorePlan,
  type DBLogin,
  type Found,
  type SQLiteInfo,
  type SQLiteQuery,
  type SQLiteCell,
  type SQLiteRows,
} from '../../lib/api/database'
import { filesHome } from '../../lib/api/files'
import { tunnelStart } from '../../lib/api/ports'
import { mockHome, mockWrite } from '../files/mockFs'
import { hasRuntime } from '../../lib/api/runtime'

let demo: DBEngine[] = [
  {
    kind: 'mysql',
    installed: true,
    needsRoot: false,
    client: 'sudo mysql',
    dbs: [
      { name: 'shop', size: 48_234_496 },
      { name: 'wordpress', size: 12_582_912 },
    ],
  },
  { kind: 'postgres', installed: true, needsRoot: true, client: 'sudo -u postgres psql', dbs: [] },
  { kind: 'mongo', installed: true, needsRoot: false, needsAuth: true, client: 'mongosh', dbs: [] },
]

const demoMongo = [
  { name: 'davitek', size: 86_016_000, collections: 14 },
  { name: 'analytics', size: 31_457_280, collections: 6 },
]

const demoFound: Found = {
  running: [
    { kind: 'mysql', port: 3306 },
    { kind: 'mongo', port: 27017, bind: '127.0.0.1', auth: 'on' },
  ],
  sqlite: [
    { path: '/opt/uptime-kuma/data/kuma.db', size: 5_242_880, root: false },
    { path: '/var/lib/vaultwarden/db.sqlite3', size: 1_048_576, root: true },
  ],
  sqlite3: true,
}

const demoSQLite = (path: string): SQLiteInfo => ({
  path,
  size: path.includes('kuma') ? 5_242_880 : 1_048_576,
  journal: 'wal',
  root: path.startsWith('/var/lib'),
  backup: path.replace(/^.*\//, ''),
  tables: path.includes('kuma')
    ? [
        { name: 'heartbeat', rows: 48_210 },
        { name: 'monitor', rows: 12 },
        { name: 'user', rows: 1 },
      ]
    : [
        { name: 'ciphers', rows: 342 },
        { name: 'users', rows: 3 },
      ],
})

// Uptime Kuma's heartbeat table, newest first; other tables get a generic shape.
const demoRows = (table: string, offset: number): SQLiteRows => {
  const total = table === 'heartbeat' ? 48_210 : table === 'ciphers' ? 342 : 12
  const n = Math.max(0, Math.min(100, total - offset))
  const rows = Array.from({ length: n }, (_, i) => offset + i)
  if (table === 'heartbeat') {
    const sites = ['dangth.dev', 'api.dangth.dev', 'davitek.com']
    const t0 = Date.UTC(2026, 10, 18, 5, 20, 0)
    return {
      columns: [
        { name: 'id', type: 'INTEGER', pk: true },
        { name: 'monitor_id', type: 'INTEGER', pk: false },
        { name: 'status', type: 'BOOLEAN', pk: false },
        { name: 'msg', type: 'TEXT', pk: false },
        { name: 'time', type: 'DATETIME', pk: false },
        { name: 'ping', type: 'INTEGER', pk: false },
        { name: 'important', type: 'BOOLEAN', pk: false },
        { name: 'end_time', type: 'DATETIME', pk: false },
      ],
      allColumns: 8,
      offset,
      more: offset + n < total,
      rows: rows.map((r) => {
        const monitor = (r % 3) + 1
        const down = r === 7 || r === 8
        const at = new Date(t0 - Math.floor(r / 3) * 60_000).toISOString().replace('T', ' ')
        return [
          { k: 'num', v: String(total - r) },
          { k: 'num', v: String(monitor) },
          { k: 'num', v: down ? '0' : '1' },
          down
            ? {
                k: 'text',
                v: `connect ECONNREFUSED 10.0.0.12:443 while requesting https://${sites[monitor - 1]}/health`,
              }
            : { k: 'text', v: '200 - OK' },
          { k: 'text', v: at.slice(0, 19) },
          down ? { k: 'null' } : { k: 'num', v: String(38 + ((r * 37) % 140)) },
          { k: 'num', v: r === 7 || r === 9 ? '1' : '0' },
          { k: 'null' },
        ]
      }),
    }
  }
  return {
    columns: [
      { name: 'id', type: 'INTEGER', pk: true },
      { name: 'name', type: 'TEXT', pk: false },
      { name: 'data', type: 'BLOB', pk: false },
    ],
    allColumns: 3,
    offset,
    more: offset + n < total,
    rows: rows.map((r) => [
      { k: 'num', v: String(r + 1) },
      { k: 'text', v: `${table}-${r + 1}` },
      r % 2 ? { k: 'blob', size: 1024 + r } : { k: 'null' },
    ]),
  }
}

// Sorts and filters the demo's first 500 rows, like the server would.
function demoQuery(table: string, offset: number, query: SQLiteQuery): SQLiteRows {
  if (!query.sort && !query.contains) return demoRows(table, offset)
  const all = [0, 100, 200, 300, 400].flatMap((at) => demoRows(table, at).rows)
  const cols = demoRows(table, 0).columns
  const at = (name?: string) => cols.findIndex((c) => c.name === name)
  const text = (row: SQLiteRows['rows'][number], i: number) => row[i]?.v ?? ''
  let rows = all
  const f = at(query.column)
  if (f >= 0 && query.contains) {
    const needle = query.contains.toLowerCase()
    rows = rows.filter((row) => text(row, f).toLowerCase().includes(needle))
  }
  const s = at(query.sort)
  if (s >= 0) {
    const num = (v: string) => (v === '' || isNaN(Number(v)) ? v : Number(v))
    rows = [...rows].sort((a, b) => {
      const x = num(text(a, s))
      const y = num(text(b, s))
      const c = x < y ? -1 : x > y ? 1 : 0
      return query.desc ? -c : c
    })
  }
  return {
    columns: cols,
    allColumns: cols.length,
    offset,
    more: offset + 100 < rows.length,
    rows: rows.slice(offset, offset + 100),
  }
}

let demoExport: { table: string; format: ExportRequest['format'] } | null = null

// What the demo export would have written: its first page of rows.
function demoExportText(table: string, format: ExportRequest['format']): string {
  const { columns, rows } = demoRows(table, 0)
  const names = columns.map((c) => c.name)
  // Blobs as base64, like the real export; the demo has no bytes to show.
  const text = (c?: SQLiteCell) => (c?.k === 'blob' ? 'AAECAwQFBgcICQ==' : (c?.v ?? ''))
  const cells = rows.map((row) => names.map((_, i) => text(row[i])))
  switch (format) {
    case 'json': {
      const value = (c?: SQLiteCell) =>
        !c || c.k === 'null' ? null : c.k === 'num' ? Number(c.v) : text(c)
      const objs = rows.map((row) => Object.fromEntries(names.map((n, i) => [n, value(row[i])])))
      return JSON.stringify(objs, null, 2) + '\n'
    }
    case 'sql':
      return cells
        .map(
          (r) =>
            `INSERT INTO "${table}" (${names.map((n) => `"${n}"`).join(', ')}) VALUES (${r
              .map((v) => `'${v.replaceAll("'", "''")}'`)
              .join(', ')});`,
        )
        .join('\n')
    case 'xml':
      return `<?xml version="1.0" encoding="UTF-8"?>\n<table name="${table}">\n${cells
        .map((r) => `  <row>${r.map((v, i) => `<${names[i]}>${v}</${names[i]}>`).join('')}</row>`)
        .join('\n')}\n</table>\n`
    default:
      return [names, ...cells]
        .map((r) => r.map((v) => (/[",\n]/.test(v) ? `"${v.replaceAll('"', '""')}"` : v)).join(','))
        .join('\n')
  }
}

const q = (kind: DBKind, n: string) => (kind === 'mysql' ? `\`${n}\`` : `"${n}"`)

export const backend = hasRuntime
  ? {
      list: databaseList,
      createSQL: databaseCreateSQL,
      create: databaseCreate,
      dropSQL: databaseDropSQL,
      drop: databaseDrop,
      tunnel: (serverID: string, port: number) => tunnelStart(serverID, '127.0.0.1', port, ''),
      dump: databaseDump,
      dumps: databaseDumps,
      restoreCommand: databaseRestoreCommand,
      restore: databaseRestore,
      mongoConnect: databaseMongoConnect,
      mongoForget: databaseMongoForget,
      find: databaseFind,
      sqlite: databaseSQLite,
      sqliteBackup: databaseSQLiteBackup,
      sqliteRestoreLine: databaseSQLiteRestoreLine,
      sqliteRows: databaseSQLiteRows,
      tables: databaseTables,
      rows: databaseRows,
      restorePlan: databaseRestorePlan,
      export: databaseExport,
      exportCancel: databaseExportCancel,
      exportServer: databaseExportServer,
      home: filesHome,
      exportPreview: databaseExportPreview,
      exportReveal: databaseExportReveal,
    }
  : {
      list: (_serverID: string) => Promise.resolve(demo),
      createSQL: (kind: DBKind, db: string, user: string) =>
        Promise.resolve(`CREATE DATABASE ${q(kind, db)};\nCREATE USER ${user} … '••••••••';\n`),
      create: (_serverID: string, kind: DBKind, db: string, user: string): Promise<DBLogin> => {
        demo = demo.map((e) =>
          e.kind === kind ? { ...e, dbs: [...e.dbs, { name: db, size: 0 }] } : e,
        )
        return Promise.resolve({ database: db, user, password: 'Xq7mK2pR9sTvW4yZ8aBcD3eF' })
      },
      dropSQL: (kind: DBKind, db: string) => Promise.resolve(`DROP DATABASE ${q(kind, db)};`),
      drop: (_serverID: string, kind: DBKind, db: string, _sql: string) => {
        demo = demo.map((e) =>
          e.kind === kind ? { ...e, dbs: e.dbs.filter((x) => x.name !== db) } : e,
        )
        return Promise.resolve()
      },
      tunnel: (_serverID: string, port: number) =>
        Promise.resolve({ localPort: port + 10000, moved: true }),
      dump: (_serverID: string, _kind: DBKind, db: string) =>
        Promise.resolve(`/root/db-backups/${db}-20261029T080000Z.sql.gz`),
      dumps: (_serverID: string, kind: DBKind | 'sqlite', db: string) =>
        Promise.resolve([
          `/root/db-backups/${db}-20261029T080000Z${kind === 'mongo' ? '.archive.gz' : kind === 'sqlite' ? '.sqlite.gz' : '.sql.gz'}`,
        ]),
      restoreCommand: (_serverID: string, _kind: DBKind, db: string, file: string) =>
        Promise.resolve(`gzip -t -- ${file} && gzip -dc -- ${file} | mysql --batch ${db}`),
      restore: (_serverID: string, _kind: DBKind, _db: string, _file: string, _command: string) =>
        Promise.resolve(),
      mongoConnect: (_serverID: string, uri: string) => {
        if (uri.includes(':wrong@'))
          return Promise.reject({ code: 'DB_AUTH_FAILED', message: 'Authentication failed.' })
        const login = uri.replace(/(mongodb(?:\+srv)?:\/\/[^:/@]*:)[^@]*@/, '$1••••@')
        demo = demo.map((e) =>
          e.kind === 'mongo' ? { ...e, needsAuth: false, login, dbs: demoMongo } : e,
        )
        return Promise.resolve()
      },
      mongoForget: (_serverID: string) => {
        demo = demo.map((e) =>
          e.kind === 'mongo' ? { ...e, needsAuth: true, login: undefined, dbs: [] } : e,
        )
        return Promise.resolve()
      },
      find: (_serverID: string) => new Promise<Found>((r) => setTimeout(() => r(demoFound), 600)),
      sqlite: (_serverID: string, file: string) => Promise.resolve(demoSQLite(file)),
      sqliteBackup: (_serverID: string, file: string) =>
        Promise.resolve(`/root/db-backups/${file.replace(/^.*\//, '')}-20261110T080000Z.sqlite.gz`),
      sqliteRestoreLine: (file: string, backup: string) =>
        Promise.resolve(
          `cp -p -- ${file} ${file}.before-restore && gzip -dc -- ${backup} > ${file}`,
        ),
      sqliteRows: (
        _serverID: string,
        _file: string,
        table: string,
        offset: number,
        query: SQLiteQuery = {},
      ) =>
        new Promise<SQLiteRows>((r) => setTimeout(() => r(demoQuery(table, offset, query)), 250)),
      restorePlan: (
        _serverID: string,
        _kind: DBKind,
        _db: string,
        _file: string,
      ): Promise<RestorePlan> =>
        Promise.resolve({ replaced: ['orders'], clash: [], added: ['logs'], kept: ['users'] }),
      tables: (_serverID: string, kind: DBKind, _db: string): Promise<DBTable[]> =>
        Promise.resolve([
          {
            schema: kind === 'postgres' ? 'public' : undefined,
            name: 'users',
            rows: 3,
            size: 16384,
          },
          {
            schema: kind === 'postgres' ? 'public' : undefined,
            name: 'orders',
            rows: 42,
            size: 65536,
          },
        ]),
      rows: (
        _serverID: string,
        _kind: DBKind,
        _db: string,
        _schema: string,
        table: string,
        offset: number,
        query: SQLiteQuery = {},
      ) =>
        new Promise<SQLiteRows>((r) => setTimeout(() => r(demoQuery(table, offset, query)), 250)),
      // The preview writes no file: it answers as a finished export would,
      // and shows what the file would hold.
      export: (_serverID: string, req: ExportRequest, _title: string): Promise<ExportResult> => {
        demoExport = { table: req.table, format: req.format }
        const text = demoExportText(req.table, req.format)
        return new Promise((r) =>
          setTimeout(
            () =>
              r({
                path: `/Users/demo/Downloads/${req.table}.${req.format}`,
                rows: demoRows(req.table, 0).rows.length,
                bytes: text.length,
              }),
            600,
          ),
        )
      },
      exportCancel: () => Promise.resolve(),
      exportServer: (
        _serverID: string,
        req: ExportRequest,
        path: string,
      ): Promise<ExportResult> => {
        const text = demoExportText(req.table, req.format)
        return new Promise((r) =>
          setTimeout(() => {
            mockWrite(path, text)
            r({ path, rows: demoRows(req.table, 0).rows.length, bytes: text.length })
          }, 600),
        )
      },
      home: (_serverID: string) => Promise.resolve(mockHome),
      exportPreview: (_path: string): Promise<ExportPreview> => {
        const text = demoExport ? demoExportText(demoExport.table, demoExport.format) : ''
        return Promise.resolve({ text, bytes: text.length })
      },
      exportReveal: (_path: string) => Promise.resolve(),
    }
