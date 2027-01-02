// What the apps read about a host that is a WSL distribution of this computer,
// kept out of lib/api/servers.ts: that module is in the first screen (the
// servers store reads it at start), while this one is loaded with the app or
// the dialog that shows a distribution — the server form, the lists that name
// one. Nothing here runs until such a host is on screen.
import * as App from '../../../wailsjs/go/app/App'
import type { ServerKind } from './servers'

/**
 * How a server's address reads in a list: user@host for a host, and the
 * distribution's name for a WSL distribution, which has neither.
 */
export function serverAddress(s: {
  user?: string
  host?: string
  kind?: ServerKind
  wslDistro?: string
}): string {
  if (s.kind === 'wsl') return `WSL · ${s.wslDistro ?? ''}`
  return `${s.user ?? ''}@${s.host ?? ''}`
}

/**
 * Whether a host has a terminal a command can be typed into. A WSL
 * distribution has none by construction: it is reached with wsl.exe, not
 * over SSH, so there is no sshd to open a PTY on. An app that would hand a
 * command to a terminal runs it itself there instead.
 */
export function hasTerminal(s: { kind?: ServerKind }): boolean {
  return s.kind !== 'wsl'
}

/**
 * The WSL distributions of this computer, for the server form's dropdown.
 * Empty anywhere but Windows, where there is no wsl.exe to ask.
 */
export async function wslDistributions(): Promise<string[]> {
  try {
    return (await App.WSLDistributions()) ?? []
  } catch {
    return []
  }
}

/**
 * Docker Desktop's own distributions, which wsl.exe lists like any other and
 * which are not systems anyone works in: `docker-desktop` runs its engine,
 * `docker-desktop-data` holds its disks, and both have almost no shell and no
 * services. They stay in the dropdown — the list is the machine's, and hiding
 * a distribution would be a lie — but the form says what they are.
 */
export function isServiceDistro(name: string): boolean {
  return /^docker-desktop/i.test(name.trim())
}
