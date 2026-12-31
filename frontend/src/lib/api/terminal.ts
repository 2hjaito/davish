// Typed wrappers for the terminal bindings (internal/app/terminal.go).
import * as App from '../../../wailsjs/go/app/App'

import { hasRuntime } from './runtime'

import { decodeBase64 } from './base64'

/**
 * prompt asks for Davish's powerline prompt; it applies when the login shell
 * is bash. dir, when set, is where the shell starts (home if it cannot).
 * tmux, when set, is the tmux session to open or join (the phone's tabs).
 */
export const termStart = (
  serverID: string,
  cols: number,
  rows: number,
  prompt: boolean,
  dir = '',
  tmux = '',
): Promise<string> => App.TermStart(serverID, cols, rows, prompt, dir, tmux)
/** The user's shell on this computer (ADR 0034); then the same as a server's. */
export const termStartLocal = (cols: number, rows: number, prompt: boolean): Promise<string> =>
  App.TermStartLocal(cols, rows, prompt)
/** A shell on this computer a local tab can open (#712). */
export interface LocalShell {
  id: string
  name: string
  default: boolean
}
/** The shells on this computer, the default first; WSL is asked here, not at start. */
export const termLocalShells = (): Promise<LocalShell[]> =>
  hasRuntime
    ? App.TermLocalShells()
    : Promise.resolve([
        { id: '/bin/zsh', name: 'zsh', default: true },
        { id: '/bin/bash', name: 'bash (/bin/bash)', default: false },
      ])
/** A local tab with the shell picked from termLocalShells ('' for the default). */
export const termStartLocalShell = (
  cols: number,
  rows: number,
  prompt: boolean,
  shell: string,
): Promise<string> => App.TermStartLocalShell(cols, rows, prompt, shell)
/**
 * Whether the session's shell is the program in front of its terminal: its
 * own process group is the terminal's foreground group (`ps -o pgid,tpgid` on
 * the shell's PID). A command may be typed into that tab instead of a new one
 * (issue #670); anything else, and on any doubt, answers false.
 */
export const termAtPrompt = (id: string): Promise<boolean> => App.TermAtPrompt(id)
export const termWrite = (id: string, data: string): Promise<void> => App.TermWrite(id, data)
export const termResize = (id: string, cols: number, rows: number): Promise<void> =>
  App.TermResize(id, cols, rows)
export const termClose = (id: string): Promise<void> => App.TermClose(id)

/** Decodes a term:data payload; output may not be valid UTF-8, so it stays bytes. */
export const decodeOutput = decodeBase64
