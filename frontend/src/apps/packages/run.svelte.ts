// How a package change is carried out. On an SSH host the command is typed
// into a terminal and the user runs it, which is how every change worked
// before; on a host with no terminal — a WSL distribution, reached with
// wsl.exe, which has no sshd — Davish runs the same command itself, as root
// through sudo, and the result panel fills up while it prints.
//
// A change takes minutes, so the panel says where it stands from the first
// second — running with the time it has taken, then done, failed or stopped —
// and its buttons wait while it runs. A window that showed nothing until the
// end looked stuck, which is exactly how it was reported.

import { toUserError } from '../../lib/api/errors'
import type { Manager, Outcome, PackageOp, Preview, Stop } from '../../lib/api/packages'
import type { ServerKind } from '../../lib/api/servers'
import { hasTerminal } from '../../lib/api/wsl'
import { t } from '../../lib/i18n'

/** A host a change can run on. */
export interface Host {
  id: string
  kind?: ServerKind
}

/** A change as the confirmation shows it before anything runs. */
export interface Change {
  manager: Manager
  op: PackageOp
  /** The packages the command names; empty when it picks them itself. */
  names: string[]
  /**
   * The command as it runs, with the flags that answer the manager and with
   * sudo: what the panel's own Outcome.Command says afterwards, since both come
   * from the backend's one builder (packages.PlanRun).
   */
  command: string
  /** The login is already root, so the command carries no sudo. */
  root: boolean
  /**
   * What a removal would take away, played on the host before anything is
   * removed: the named packages and the ones that go with them. Null for every
   * other change.
   */
  preview: Preview | null
}

/** Where a change stands: what the panel's header says. */
export type RunState =
  /** Running: the panel counts the time and offers to stop it. */
  | 'running'
  /** The user asked to stop it, and it has not ended yet. */
  | 'stopping'
  /** It ended by itself, and exited 0. */
  | 'done'
  /** It ended by itself with an exit code, or did not run at all. */
  | 'failed'
  /** The user stopped it, and what was left behind is said in Stop. */
  | 'stopped'

/** What a change ran and printed, as the result panel shows it. */
export interface Shown {
  /** The command as it ran, with sudo. */
  command: string
  /** What it printed, a line at a time, as the lines arrive. */
  lines: string[]
  /** What it wrote on its error stream, when it wrote any. */
  stderr: string
  /** What the host's own program said about itself, shown once as a hint. */
  notice: string
  /** Its exit code; null while it runs, or when it never ran. */
  exit: number | null
  /** Why it did not run, in the user's language; '' when it ran. */
  error: string
  state: RunState
  /** When it started, ms since the epoch: the panel counts from here. */
  startedAt: number
  /** When it ended, ms since the epoch; null while it runs. */
  endedAt: number | null
  /** How long it ran as Davish measured it; null until it ended. */
  ms: number | null
  /** What became of the process when the user stopped it; null otherwise. */
  stop: Stop | null
}

export interface Deps {
  /** The command for op, as the terminal path would type it. */
  plan(manager: Manager, op: PackageOp, names: string[], root: boolean): Promise<string>
  /** The command for op as Davish runs it, for the confirmation to show. */
  runPlan(manager: Manager, op: PackageOp, names: string[], root: boolean): Promise<string>
  /** Plays a removal and answers what it would take away. */
  preview(host: string, manager: Manager, op: PackageOp, names: string[]): Promise<Preview>
  /** Runs that command here, as root, and answers with what it printed. */
  run(
    host: string,
    manager: Manager,
    op: PackageOp,
    names: string[],
    root: boolean,
  ): Promise<Outcome>
  /** Calls cb with the lines a running change prints; returns how to stop listening. */
  lines(host: string, cb: (lines: string[]) => void): () => void
  /** Stops the change running on the host. */
  stop(host: string): Promise<boolean>
  /**
   * Asks before a change is stopped, showing it: a package manager stopped
   * part way can leave dpkg with a package half configured, which is more than
   * a run that ended badly. True when the user lets it stop.
   */
  confirmStop(shown: Shown): Promise<boolean>
  /** Types a command into the host's terminal, for a host that has one. */
  terminal(host: string, command: string): void
  /** Shows the command and what it does; true when the user lets it run. */
  confirm(change: Change): Promise<boolean>
  /** Asks for the sudo password when sudo wants one, then acts again. */
  sudo(host: string, command: string, act: () => Promise<void>): Promise<boolean>
}

/** The lines a command printed, without the empty one after the last newline. */
export function textLines(stdout: string): string[] {
  const all = stdout.replace(/\r\n/g, '\n').replace(/\n+$/, '')
  return all === '' ? [] : all.split('\n')
}

/**
 * How long a change has taken, as the panel's header shows it: minutes and
 * seconds once there are any, and a decimal for the first minute, so a change
 * that took 8.6 s does not read as one that took 9.
 */
export function elapsed(ms: number): string {
  const total = Math.max(0, Math.round(ms)) / 1000
  if (total < 60) return `${total.toFixed(1)} s`
  const minutes = Math.floor(total / 60)
  const seconds = Math.round(total - minutes * 60)
  return `${minutes}:${String(seconds).padStart(2, '0')}`
}

export class Changes {
  #deps: Deps
  /** The change running now, or the last one the panel shows. */
  shown = $state.raw<Shown | null>(null)
  /** A change is under way: its buttons wait. */
  busy = $state(false)
  /** The host the change runs on, for the stop button. */
  #host: string | null = null

  constructor(deps: Deps) {
    this.#deps = deps
  }

  /** Forgets the last change, so its panel closes. */
  clear() {
    this.shown = null
  }

  /**
   * Carries out op for names. On a host with a terminal the command is typed
   * into it, as before. On a host without one Davish runs it once the user
   * has seen the command, and the panel shows what it prints as it prints it.
   * Answers false when nothing ran, because the user said no.
   */
  async start(
    host: Host,
    manager: Manager,
    op: PackageOp,
    names: string[],
    root: boolean,
  ): Promise<boolean> {
    // Which command is "the" command depends on who runs it: a person typing
    // it into a terminal gets the tidied line, and a host with no terminal gets
    // the line Davish runs, flags and all, so the dialog can promise exactly
    // that one.
    let command: string
    try {
      command = hasTerminal(host)
        ? await this.#deps.plan(manager, op, names, root)
        : await this.#deps.runPlan(manager, op, names, root)
    } catch (e) {
      // The command could not even be built, which is a refused name or an
      // action the manager has no command for: nothing reaches the host.
      const u = toUserError(e)
      this.shown = { ...this.#blank('', u.message), state: 'failed' }
      return false
    }
    if (hasTerminal(host)) {
      this.#deps.terminal(host.id, command)
      return true
    }
    // A removal takes away packages nobody named — the ones that depend on
    // them go too, and the command carries -y, so nothing asks. Playing it
    // first is the only way the dialog can list them all.
    const preview = op === 'remove' ? await this.#preview(host.id, manager, op, names) : null
    const change = { manager, op, names, command, root, preview }
    if (!(await this.#deps.confirm(change))) return false
    return this.#run(host.id, manager, op, names, command, root)
  }

  /** Plays a removal, and says so plainly when the host cannot answer. */
  async #preview(host: string, manager: Manager, op: PackageOp, names: string[]): Promise<Preview> {
    try {
      return await this.#deps.preview(host, manager, op, names)
    } catch (e) {
      return { command: '', packages: [], failed: true, why: toUserError(e).message }
    }
  }

  /**
   * Stops the change running now, once the user has said so. What it had
   * printed stays in the panel, and the end of the call says what became of the
   * process: a kill that did not work is not reported as one that did.
   *
   * Stopping is not one click: it is the one action here that can leave a host
   * worse off than a failed change, so it asks first, with the command that is
   * running on screen.
   */
  async stop(): Promise<void> {
    const host = this.#host
    const running = this.shown
    if (!host || !this.busy || !running || running.state !== 'running') return
    if (!(await this.#deps.confirmStop(running))) return
    // Asked while it ran: a change that has ended since is over, not stopped
    // late, and a panel that has moved on is left alone.
    if (this.shown?.state !== 'running') return
    this.shown = { ...this.shown, state: 'stopping' }
    try {
      await this.#deps.stop(host)
    } catch (e) {
      // The stop itself was refused: the change is still running, and saying
      // why is better than a button that quietly did nothing.
      this.shown = { ...this.shown, state: 'running', error: toUserError(e).message }
    }
  }

  async #run(
    host: string,
    manager: Manager,
    op: PackageOp,
    names: string[],
    command: string,
    root: boolean,
  ): Promise<boolean> {
    this.#host = host
    this.busy = true
    this.shown = this.#blank(command, '')
    const off = this.#deps.lines(host, (lines) => this.#append(lines))
    let outcome: Outcome | null = null
    try {
      const went = await this.#deps.sudo(host, command, async () => {
        // A second attempt, once the password is there: the panel starts over,
        // because nothing of the first one reached the host.
        this.shown = this.#blank(command, '')
        outcome = await this.#deps.run(host, manager, op, names, root)
      })
      if (!went || !outcome) {
        // sudo asked and got nothing: saying so is the difference between
        // "the change was made" and "nothing happened".
        this.shown = { ...this.#blank(command, t.packages.runNeedsPassword), state: 'failed' }
        return false
      }
      this.#finish(outcome)
      return true
    } catch (e) {
      // The change did not run at all: no way to root, a password sudo turned
      // down, a connection that dropped. The backend's own words go with it,
      // in English, as the technical reason.
      const u = toUserError(e)
      this.shown = {
        ...this.#blank(command, u.message),
        stderr: u.detail === u.message ? '' : u.detail,
        state: 'failed',
      }
      return false
    } finally {
      off()
      this.busy = false
    }
  }

  /** Adds the lines a running change printed, if the panel is still on it. */
  #append(lines: string[]): void {
    const shown = this.shown
    if (!shown || shown.state !== 'running' || lines.length === 0) return
    this.shown = { ...shown, lines: [...shown.lines, ...lines] }
  }

  /** Puts what a change answered in the panel, and says where it ended. */
  #finish(out: Outcome): void {
    const now = Date.now()
    const stopped = out.stopped ?? null
    this.shown = {
      command: out.command || (this.shown?.command ?? ''),
      lines: textLines(out.stdout),
      stderr: out.stderr.trim(),
      notice: out.notice.trim(),
      exit: out.exit,
      error: '',
      state: stopped ? 'stopped' : out.exit === 0 ? 'done' : 'failed',
      startedAt: this.shown?.startedAt ?? now,
      endedAt: now,
      ms: out.ms ?? (this.shown ? now - this.shown.startedAt : null),
      stop: stopped,
    }
  }

  /** A panel for a change that has not printed anything yet. */
  #blank(command: string, error: string): Shown {
    return {
      command,
      lines: [],
      stderr: '',
      notice: '',
      exit: null,
      error,
      state: 'running',
      startedAt: Date.now(),
      endedAt: null,
      ms: null,
      stop: null,
    }
  }
}
