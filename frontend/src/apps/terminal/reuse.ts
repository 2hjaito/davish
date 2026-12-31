/**
 * Whether a command may be typed into a tab that is already open instead of
 * opening a new one (issue #670).
 *
 * Every action that needs a shell — a package upgrade, a sudo read from Disk,
 * a saved command — used to open a tab of its own, so a run of a few rows left
 * a pile of finished tabs and a new SSH session each time (sudo asks again in
 * a new one).
 *
 * The tab must be one where a prompt is waiting: its shell runs, nothing is
 * being typed into it, the person has not typed anything since the last Enter,
 * and no deploy run is being watched there. Whether the shell is really the
 * program in front of the terminal is asked of the server separately — this is
 * only what the tab itself knows.
 */

/** The part of a tab this decides on. */
export interface Reusable {
  /** The remote PTY session, while one is open. */
  session?: string
  /** The shell is being opened. */
  starting?: boolean
  /** The session dropped or failed; the tab waits to be reopened. */
  lost?: string
  /** Text waiting to be typed at the prompt. */
  startInput?: string
  /** Keys went to the shell since the last Enter. */
  typedSinceEnter?: boolean
  /** A deploy run is being watched in this tab. */
  deploy?: string
  /** The shell runs on this computer, not on the server. */
  local?: boolean
}

/** What a request asks for. */
export interface Requested {
  /** The text to type at the prompt. */
  input?: string
  /** The folder the shell must start in. */
  dir?: string
  /** The command is for this computer's shell, not the server's. */
  local?: boolean
}

/**
 * mayReuse answers whether req may be typed into tab. A request that names a
 * folder always gets a tab of its own: the open tab may be somewhere else, and
 * a command run in the wrong folder is worse than an extra tab.
 */
export function mayReuse(tab: Reusable, req: Requested): boolean {
  if (!req.input) return false
  if (req.dir !== undefined) return false
  // A command for the server never goes into a tab on this computer, nor
  // the other way round: the window holds both kinds of tab.
  if (!!tab.local !== !!req.local) return false
  if (!tab.session || tab.starting || tab.lost || tab.startInput || tab.deploy) return false
  return !tab.typedSinceEnter
}

/** The tab of list a request may be typed into: the most recent one, if any. */
export function reusableTab<T extends Reusable>(tabs: T[], req: Requested): T | undefined {
  for (let i = tabs.length - 1; i >= 0; i--) {
    const tab = tabs[i]
    if (tab && mayReuse(tab, req)) return tab
  }
  return undefined
}
