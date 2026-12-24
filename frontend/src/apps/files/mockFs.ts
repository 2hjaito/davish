// Demo directory tree for running the frontend outside Wails (vite dev,
// previews), shaped like the real file bindings.
import type { Entry, FolderSizes } from '../../lib/api/files'
import { t } from '../../lib/i18n'
import { joinPath } from './listing'

type Node = { dir: true; days: number } | { dir: false; size: number; days: number }

const d = (days: number): Node => ({ dir: true, days })
const f = (size: number, days: number): Node => ({ dir: false, size, days })

const tree: Record<string, Record<string, Node>> = {
  '/': { etc: d(7), home: d(87), opt: d(15), tmp: d(0), usr: d(87), var: d(87) },
  '/usr': { bin: d(3) },
  // Big enough to exercise the virtual list.
  '/usr/bin': Object.fromEntries(
    Array.from({ length: 3000 }, (_, i) => [
      `tool-${i}`,
      f(10_000 + ((i * 7919) % 900_000), i % 90),
    ]),
  ),
  '/home': { dangth: d(2) },
  '/home/dangth': {
    projects: d(2),
    media: d(0),
    'deploy.sh': f(1240, 1),
    '.bashrc': f(3800, 87),
    '.profile': f(807, 87),
  },
  '/home/dangth/media': {
    'lake.jpg': f(486_217, 0),
    'lake-drone.mp4': f(39_278_152, 0),
  },
  '/home/dangth/projects': { shop: d(0) },
  '/home/dangth/projects/shop': {
    src: d(0),
    'docker-compose.yml': f(1_024, 3),
    'package.json': f(1_312, 3),
    'README.md': f(2_210, 9),
  },
  '/home/dangth/projects/shop/src': { 'app.ts': f(4_820, 0), 'db.ts': f(2_115, 2) },
  '/etc': { nginx: d(7), systemd: d(15), hosts: f(221, 87), fstab: f(657, 87) },
  '/etc/nginx': {
    'conf.d': d(15),
    'sites-available': d(7),
    'sites-enabled': d(7),
    snippets: d(85),
    'nginx.conf': f(2458, 7),
    'mime.types': f(5222, 85),
    proxy_params: f(210, 85),
  },
  '/var': { log: d(1), lib: d(15) },
  '/var/log': {
    journal: d(0),
    nginx: d(0),
    'auth.log': f(186_368, 0),
    syslog: f(1_887_436, 0),
  },
  '/opt': { grafana: d(15), lightrag: d(3) },
}

export const mockHome = '/home/dangth'

export function mockList(dir: string): Entry[] {
  const now = Date.now() / 1000
  return Object.entries(tree[dir] ?? {}).map(([name, n]) => ({
    name,
    path: joinPath(dir, name),
    kind: n.dir ? 'dir' : 'file',
    dir: n.dir,
    size: n.dir ? 4096 : n.size,
    mode: n.dir ? 'drwxr-xr-x' : '-rw-r--r--',
    perm: n.dir ? 0o755 : 0o644,
    modTime: Math.round(now - n.days * 86_400 - 3600),
    uid: 0,
    gid: 0,
  }))
}

/** Adds to the demo tree, as creating on a server does. */
export function mockCreate(dir: string, name: string, folder: boolean) {
  const here = tree[dir]
  if (!here) return
  here[name] = folder ? d(0) : f(0, 0)
  if (folder) tree[joinPath(dir, name)] = {}
}

const written: Record<string, string> = {}

/** Adds a file with its content to the demo tree, as an export to the server does. */
export function mockWrite(path: string, text: string) {
  const at = path.lastIndexOf('/')
  const here = tree[path.slice(0, at) || '/']
  if (here) here[path.slice(at + 1)] = f(text.length, 0)
  written[path] = text
}

export function mockIsDir(path: string): boolean {
  return path in tree
}

const NGINX_CONF = `user www-data;
worker_processes auto;
pid /run/nginx.pid;

events {
    worker_connections 768;
}

http {
    sendfile on;
    tcp_nopush on;
    types_hash_max_size 2048;
    include /etc/nginx/mime.types;
    default_type application/octet-stream;

    # Logging
    access_log /var/log/nginx/access.log;
    error_log /var/log/nginx/error.log;

    gzip on;

    include /etc/nginx/conf.d/*.conf;
    include /etc/nginx/sites-enabled/*;
}
`

const BASHRC = `# ~/.bashrc: executed by bash for non-login shells.
case $- in
    *i*) ;;
      *) return;;
esac

HISTSIZE=1000
export EDITOR=vim
alias ll='ls -alF'
if [ -f ~/.bash_aliases ]; then
    . ~/.bash_aliases
fi
`

/** File content for the browser preview; real files come over SFTP. */
export function mockRead(path: string): string {
  const w = written[path]
  if (w !== undefined) return w
  if (path.endsWith('nginx.conf')) return NGINX_CONF
  if (path.endsWith('.bashrc')) return BASHRC
  return `# ${path}\n# ${t.demo.fileBody}\n`
}

/** Every path under dir in the demo tree, depth first. */
export function mockWalk(dir: string): { path: string; dir: boolean }[] {
  const out: { path: string; dir: boolean }[] = []
  for (const [name, n] of Object.entries(tree[dir] ?? {})) {
    const path = joinPath(dir, name)
    out.push({ path, dir: n.dir })
    if (n.dir) out.push(...mockWalk(path))
  }
  return out
}

/** Demo sizes that show every kind of row: a locked folder, one read only in part. */
export async function mockFolderSizes(dir: string): Promise<FolderSizes> {
  await new Promise((r) => setTimeout(r, 600))
  const total = (path: string): number =>
    Object.entries(tree[path] ?? {}).reduce(
      (sum, [name, n]) => sum + (n.dir ? total(joinPath(path, name)) : n.size),
      0,
    )
  const all = Object.entries(tree[dir] ?? {})
    .filter(([, n]) => n.dir)
    .map(([name]) => joinPath(dir, name))
  const refused = (path: string): boolean => path === '/opt/lightrag'
  return {
    folders: all
      .filter((path) => !refused(path))
      .map((path) => ({ path, size: total(path), atLeast: path === '/etc/nginx' })),
    locked: all.filter(refused),
    partial: false,
  }
}
