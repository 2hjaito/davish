import type { Component } from 'svelte'

import { t } from '../lib/i18n'
import {
  AUDIT_SIZE,
  BROWSER_SIZE,
  DISK_SIZE,
  DOCKER_SIZE,
  EDITOR_SIZE,
  FILES_SIZE,
  LOGS_SIZE,
  SERVERS_SIZE,
  SERVICES_SIZE,
  SNIPPETS_SIZE,
  WIDGETS_SIZE,
  DATABASE_SIZE,
  TERMINAL_SIZE,
  TRANSFERS_SIZE,
  VIEWER_SIZE,
} from '../lib/wm/intents.svelte'
import type { Platform, ServerKind, ServerProtocol } from '../lib/api/servers'
import type { AppDef, AppId, AppProps } from './types'

/** Apps that only need SSH and SFTP, so any server will do. */
const EVERYWHERE: Platform[] = ['linux', 'windows', 'darwin', 'freebsd']

/**
 * What an app without `platforms` runs on: servers with POSIX tools. A macOS
 * server keeps every app it had before Windows support; only a Windows
 * server, which has no sh, is held to an explicit list.
 */
const POSIX: Platform[] = ['linux', 'darwin']

/**
 * Apps that only need the base system and POSIX tools, so a FreeBSD server
 * gets them too: crontab, ~/.ssh over SFTP, git, the sqlite3 shell and log
 * files. The ones built around systemd, apt, docker, `ss`, GNU du or Debian's
 * nginx layout stay out — those were checked against a FreeBSD box rather than
 * assumed.
 */
const POSIX_FREEBSD: Platform[] = ['linux', 'darwin', 'freebsd']

export const apps: AppDef[] = [
  {
    id: 'terminal',
    platforms: EVERYWHERE,
    label: t.apps.terminal,
    icon: 'terminal',
    theme: 'dark',
    size: TERMINAL_SIZE,
    multiWindow: true,
    load: () => import('./terminal/TerminalApp.svelte'),
  },
  {
    id: 'files',
    platforms: EVERYWHERE,
    sftp: true,
    label: t.apps.files,
    icon: 'files',
    theme: 'light',
    size: FILES_SIZE,
    multiWindow: true,
    load: () => import('./files/FilesApp.svelte'),
  },
  {
    // On macOS it opens and says it does not support that OS yet, rather than waiting for ever.
    id: 'monitor',
    platforms: EVERYWHERE,
    label: t.apps.monitor,
    icon: 'monitor',
    theme: 'light',
    size: { w: 860, h: 580 },
    load: () => import('./monitor/MonitorApp.svelte'),
  },
  {
    id: 'services',
    wsl: true,
    label: t.apps.services,
    icon: 'services',
    theme: 'light',
    size: SERVICES_SIZE,
    load: () => import('./services/ServicesApp.svelte'),
  },
  {
    id: 'docker',
    wsl: true,
    label: t.apps.docker,
    icon: 'docker',
    theme: 'light',
    size: DOCKER_SIZE,
    load: () => import('./docker/DockerApp.svelte'),
  },
  {
    id: 'logs',
    platforms: POSIX_FREEBSD,
    label: t.apps.logs,
    icon: 'logs',
    theme: 'dark',
    size: LOGS_SIZE,
    multiWindow: true,
    load: () => import('./logs/LogsApp.svelte'),
  },
  {
    id: 'cron',
    platforms: POSIX_FREEBSD,
    label: t.apps.cron,
    icon: 'clock',
    theme: 'light',
    size: { w: 900, h: 580 },
    load: () => import('./cron/CronApp.svelte'),
  },
  {
    id: 'nginx',
    label: t.apps.nginx,
    icon: 'brandNginx',
    theme: 'light',
    size: { w: 920, h: 600 },
    load: () => import('./nginx/NginxApp.svelte'),
  },
  {
    id: 'keys',
    platforms: POSIX_FREEBSD,
    label: t.apps.keys,
    icon: 'key',
    theme: 'light',
    size: { w: 900, h: 580 },
    load: () => import('./keys/KeysApp.svelte'),
  },
  {
    id: 'packages',
    wsl: true,
    label: t.apps.packages,
    icon: 'package',
    theme: 'light',
    size: { w: 960, h: 600 },
    load: () => import('./packages/PackagesApp.svelte'),
  },
  {
    id: 'git',
    wsl: true,
    platforms: POSIX_FREEBSD,
    label: t.apps.git,
    icon: 'gitBranch',
    theme: 'light',
    size: { w: 1100, h: 640 },
    load: () => import('./git/GitApp.svelte'),
  },
  {
    id: 'ports',
    wsl: true,
    label: t.apps.ports,
    icon: 'ethernetPort',
    theme: 'light',
    size: { w: 900, h: 580 },
    load: () => import('./ports/PortsApp.svelte'),
  },
  {
    id: 'browser',
    platforms: EVERYWHERE,
    label: t.apps.browser,
    icon: 'globe2',
    theme: 'light',
    size: BROWSER_SIZE,
    load: () => import('./browser/BrowserApp.svelte'),
    layout: false,
  },
  {
    id: 'disk',
    wsl: true,
    label: t.apps.disk,
    icon: 'disk',
    theme: 'light',
    size: DISK_SIZE,
    load: () => import('./disk/DiskApp.svelte'),
  },
  {
    id: 'security',
    wsl: true,
    label: t.apps.security,
    icon: 'shield',
    theme: 'light',
    size: { w: 820, h: 620 },
    load: () => import('./security/SecurityApp.svelte'),
  },
  {
    id: 'editor',
    platforms: EVERYWHERE,
    sftp: true,
    label: t.apps.editor,
    icon: 'editor',
    theme: 'light',
    size: EDITOR_SIZE,
    load: () => import('./editor/EditorApp.svelte'),
    layout: false,
  },
  {
    // Pictures from Files; opened from there, not the Dock.
    id: 'viewer',
    platforms: EVERYWHERE,
    sftp: true,
    label: t.apps.viewer,
    icon: 'camera',
    theme: 'dark',
    size: VIEWER_SIZE,
    load: () => import('./viewer/ViewerApp.svelte'),
    dock: false,
    layout: false,
  },
  {
    id: 'settings',
    wsl: true,
    platforms: EVERYWHERE,
    sftp: true,
    rdp: true,
    label: t.apps.settings,
    icon: 'settings',
    theme: 'light',
    size: { w: 760, h: 580 },
    load: () => import('./settings/SettingsApp.svelte'),
    layout: false,
  },
  {
    id: 'transfers',
    platforms: EVERYWHERE,
    sftp: true,
    label: t.apps.transfers,
    icon: 'download',
    theme: 'light',
    size: TRANSFERS_SIZE,
    load: () => import('./transfers/TransfersApp.svelte'),
    dock: false,
    layout: false,
  },
  {
    id: 'servers',
    wsl: true,
    platforms: EVERYWHERE,
    sftp: true,
    rdp: true,
    label: t.apps.servers,
    icon: 'server',
    theme: 'light',
    size: SERVERS_SIZE,
    load: () => import('./servers/ServersApp.svelte'),
    layout: false,
  },
  {
    id: 'snippets',
    platforms: EVERYWHERE,
    label: t.apps.snippets,
    icon: 'terminal',
    theme: 'light',
    size: SNIPPETS_SIZE,
    load: () => import('./snippets/SnippetsApp.svelte'),
  },
  {
    id: 'widgets',
    // Widgets read the monitor's readings, which a distribution has too.
    wsl: true,
    platforms: EVERYWHERE,
    label: t.apps.widgets,
    icon: 'widgets',
    theme: 'light',
    size: WIDGETS_SIZE,
    load: () => import('./widgets/WidgetsApp.svelte'),
  },
  {
    id: 'audit',
    wsl: true,
    platforms: EVERYWHERE,
    label: t.apps.audit,
    icon: 'list',
    theme: 'light',
    size: AUDIT_SIZE,
    load: () => import('./audit/AuditApp.svelte'),
    dock: false,
    layout: false,
  },
  {
    id: 'database',
    wsl: true,
    platforms: POSIX_FREEBSD,
    label: t.apps.database,
    icon: 'disk',
    theme: 'light',
    size: DATABASE_SIZE,
    load: () => import('./database/DatabaseApp.svelte'),
    dock: false,
  },
  {
    id: 'ollama',
    label: t.apps.ollama,
    // The tile shows the Ollama mark, which loads later (lib/ui/brandIcons).
    icon: 'cpu',
    theme: 'light',
    size: { w: 920, h: 600 },
    load: () => import('./ollama/OllamaApp.svelte'),
    dock: false,
  },
  // The user's Claude Code reading this server (ADR 0049); in Launchpad,
  // not pinned to the Dock.
  {
    id: 'assistant',
    label: t.apps.assistant,
    icon: 'zap',
    theme: 'light',
    size: { w: 720, h: 640 },
    load: () => import('./assistant/AssistantApp.svelte'),
    dock: false,
  },
  // Davish Access (ADR 0051): time-limited, view-only logins by SSH
  // certificate. Its sections live in Users since ADR 0057 step 6; the entry
  // stays for links, but has no tile and old layouts do not reopen it.
  {
    id: 'access',
    wsl: true,
    label: t.apps.access,
    icon: 'userCheck',
    theme: 'light',
    size: { w: 900, h: 620 },
    load: () => import('./access/AccessApp.svelte'),
    dock: false,
    layout: false,
    hidden: true,
  },
  // Users (ADR 0057): the server's Linux accounts with a fixed SSH key and
  // what each may do; in Launchpad, not pinned to the Dock.
  {
    id: 'users',
    wsl: true,
    label: t.apps.users,
    icon: 'users',
    theme: 'light',
    size: { w: 960, h: 660 },
    load: () => import('./users/UsersApp.svelte'),
    dock: false,
  },
  {
    id: 'notify',
    platforms: POSIX_FREEBSD,
    label: t.apps.notify,
    icon: 'bell',
    theme: 'light',
    size: { w: 820, h: 600 },
    load: () => import('./notify/NotifyApp.svelte'),
    dock: false,
  },
  {
    id: 'deploy',
    wsl: true,
    label: t.apps.deploy,
    icon: 'play',
    theme: 'light',
    size: { w: 720, h: 620 },
    load: () => import('./deploy/DeployApp.svelte'),
    dock: false,
    layout: false,
  },
]

/** Apps with a tile in the dock. */
export const dockApps = apps.filter((a) => a.dock !== false)

export function getApp(id: string): AppDef | undefined {
  return apps.find((a) => a.id === id)
}

// Each app's code loads the first time one of its windows opens, so the
// first screen carries only the shell (.claude/docs/PLAN.md M21).
const loaded = new Map<AppId, Promise<Component<AppProps>>>()

/** The app's component, loading its chunk once. */
export function loadApp(app: AppDef): Promise<Component<AppProps>> {
  let p = loaded.get(app.id)
  if (!p) {
    p = app.load().then((m) => m.default)
    // A failed load (an update replaced the chunk) may be retried.
    p.catch(() => loaded.delete(app.id))
    loaded.set(app.id, p)
  }
  return p
}

export type { AppId }

/**
 * Whether the app works on a server running os. An OS that is not known
 * (not connected yet, detection timed out) allows everything: better to try
 * than to block an app that would have worked. Windows is the only OS that
 * blocks apps for now.
 *
 * An SFTP-only server is different: its OS is never probed, because that
 * probe is a command, and only apps that work without a shell are offered.
 */
export function isAvailable(
  app: AppDef | undefined,
  os: Platform | undefined,
  protocol?: ServerProtocol,
  kind: ServerKind = 'ssh',
): boolean {
  if (!app) return false
  if (protocol === 'sftp') return app.sftp === true
  if (protocol === 'rdp') return app.rdp === true
  // A WSL distribution has no sshd: only the apps that work through
  // wsl.exe (wsl: true) open there, whatever it runs.
  if (kind === 'wsl') return app.wsl === true
  if (!os || os === 'unknown') return true
  return (app.platforms ?? POSIX).includes(os)
}

/** The apps that get a tile: every app but the ones moved into another. */
export const launcherApps = apps.filter((a) => !a.hidden)

/** The apps that work on a server running os, of the given connection type. */
export const availableOn = <T extends AppDef>(
  list: readonly T[],
  os: Platform | undefined,
  protocol?: ServerProtocol,
  kind: ServerKind = 'ssh',
): T[] => list.filter((a) => isAvailable(a, os, protocol, kind))

/** OS names for messages; they are the same in every language. */
export const platformName: Record<Platform, string> = {
  linux: 'Linux',
  freebsd: 'FreeBSD',
  windows: 'Windows',
  darwin: 'macOS',
  unknown: '',
}
