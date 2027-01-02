import type { Component } from 'svelte'

import type { Platform } from '../lib/api/servers'
import type { IconName } from '../lib/ui/icons'
import type { WindowState } from '../lib/wm/windowManager.svelte'

export type AppId =
  | 'terminal'
  | 'files'
  | 'monitor'
  | 'services'
  | 'docker'
  | 'logs'
  | 'cron'
  | 'nginx'
  | 'keys'
  | 'packages'
  | 'git'
  | 'ports'
  | 'disk'
  | 'security'
  | 'browser'
  | 'editor'
  | 'viewer'
  | 'settings'
  | 'transfers'
  | 'audit'
  | 'deploy'
  | 'database'
  | 'ollama'
  | 'servers'
  | 'snippets'
  | 'widgets'
  | 'assistant'
  | 'access'
  | 'users'
  | 'notify'

export interface AppProps {
  win: WindowState
}

export interface AppDef {
  id: AppId
  label: string
  icon: IconName
  theme: 'light' | 'dark'
  size: { w: number; h: number }
  /** The app's code, in its own chunk; see loadApp. */
  load: () => Promise<{ default: Component<AppProps> }>
  /** False for helper windows opened from another app, such as Transfers. */
  dock?: boolean
  /**
   * False for windows a server's layout does not reopen: they need context
   * (the Editor's files) or do not belong to one server (Settings).
   */
  layout?: boolean
  /**
   * The server operating systems the app works on. Left out, it needs POSIX
   * tools (Linux or macOS); a server whose OS is not known yet gets every app.
   */
  platforms?: Platform[]
  /**
   * True when the app works on an SFTP-only server: it uses SFTP, or it
   * never talks to the server. Left out, the app needs a shell.
   */
  sftp?: boolean
  /**
   * True when the app works on a WSL distribution, which Davish reaches with
   * wsl.exe on this computer. Those hosts have no sshd, so only the apps that
   * run command lines (audit.Runner) and no SFTP, tunnel or terminal belong
   * here. Left out, the app needs SSH.
   */
  wsl?: boolean
  /**
   * True when the app is local and can show while a Remote Desktop server
   * is selected. Left out, the app needs SSH, which an RDP server does not open.
   */
  rdp?: boolean
  /**
   * True when a server may have more than one window of the app, opened with
   * New Window (#557). Left out, the app has one window per server.
   */
  multiWindow?: boolean
  /**
   * True for an app that has moved into another: no tile in Launchpad or
   * on the phone's home screen, while links and old windows still find it
   * (Davish Access, inside Users since ADR 0057 step 6).
   */
  hidden?: boolean
}
