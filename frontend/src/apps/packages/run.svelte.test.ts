import { describe, expect, it } from 'vitest'

import type { Manager, Outcome, PackageOp, Preview } from '../../lib/api/packages'
import { t } from '../../lib/i18n'
import { Changes, elapsed, textLines, type Change, type Deps } from './run.svelte'

/** Waits for what a change started in the background does next. */
async function until(ok: () => boolean, what: string): Promise<void> {
  for (let i = 0; i < 200; i++) {
    if (ok()) return
    await new Promise((r) => setTimeout(r, 1))
  }
  throw new Error(`waited for ${what}`)
}

const WSL = { id: 'wsl', kind: 'wsl' as const }
const SSH = { id: 'srv', kind: 'ssh' as const }

/** A Changes with every call recorded, and the answers a test gives it. */
function setup(over: Partial<Deps> = {}) {
  const calls = {
    planned: [] as { manager: Manager; op: PackageOp; names: string[]; root: boolean }[],
    runPlanned: [] as { manager: Manager; op: PackageOp; names: string[]; root: boolean }[],
    previewed: [] as { host: string; op: PackageOp; names: string[] }[],
    ran: [] as { host: string; op: PackageOp; names: string[]; root: boolean }[],
    terminals: [] as { host: string; command: string }[],
    confirmed: [] as Change[],
    sudoAsked: [] as string[],
    stopAsked: [] as { command: string; state: string }[],
    watched: [] as string[],
    stopped: [] as string[],
  }
  let outcome: Outcome = {
    command: 'sudo apt-get upgrade -y',
    stdout: 'Reading package lists...\nBuilding dependency tree...\n',
    stderr: '',
    notice: '',
    exit: 0,
  }
  let runError: unknown = null
  let preview: Preview = {
    command: 'apt-get -s remove nginx',
    packages: [],
    failed: false,
    why: '',
  }
  let previewError: unknown = null
  let sudoAnswer = true
  let confirmAnswer = true
  let stopError: unknown = null
  let stopAnswer = true
  // A question that stays open until the test answers it, as the dialog does.
  let stopHoldNext = false
  let stopHold: ((ok: boolean) => void) | null = null
  // The callbacks listening for the change's lines, as the app subscribes.
  const listeners: ((lines: string[]) => void)[] = []
  // A run that answers only when the test says so: a change that is under
  // way while the test looks at the panel.
  let hold: ((o: Outcome) => void) | null = null
  const deps: Deps = {
    plan: (manager, op, names, root) => {
      calls.planned.push({ manager, op, names, root })
      return Promise.resolve('sudo apt-get upgrade')
    },
    runPlan: (manager, op, names, root) => {
      calls.runPlanned.push({ manager, op, names, root })
      return Promise.resolve('sudo apt-get upgrade -y')
    },
    preview: (host, _manager, op, names) => {
      calls.previewed.push({ host, op, names })
      if (previewError) return Promise.reject(previewError)
      return Promise.resolve(preview)
    },
    run: (host, _manager, op, names, root) => {
      calls.ran.push({ host, op, names, root })
      if (runError) return Promise.reject(runError)
      if (hold) return new Promise<Outcome>((ok) => (hold = ok))
      return Promise.resolve(outcome)
    },
    lines: (host, cb) => {
      calls.watched.push(host)
      listeners.push(cb)
      return () => {
        const i = listeners.indexOf(cb)
        if (i >= 0) listeners.splice(i, 1)
      }
    },
    stop: (host) => {
      calls.stopped.push(host)
      if (stopError) return Promise.reject(stopError)
      return Promise.resolve(true)
    },
    confirmStop: (shown) => {
      calls.stopAsked.push({ command: shown.command, state: shown.state })
      if (stopHoldNext) {
        stopHoldNext = false
        return new Promise<boolean>((ok) => (stopHold = ok))
      }
      return Promise.resolve(stopAnswer)
    },
    terminal: (host, command) => void calls.terminals.push({ host, command }),
    confirm: (change) => {
      calls.confirmed.push(change)
      return Promise.resolve(confirmAnswer)
    },
    sudo: (host, _command, act) => {
      calls.sudoAsked.push(host)
      return sudoAnswer ? act().then(() => true) : Promise.resolve(false)
    },
    ...over,
  }
  return {
    changes: new Changes(deps),
    calls,
    listeners,
    answer: (o: Partial<Outcome>) => (outcome = { ...outcome, ...o }),
    /** Answers the change that is under way, as the host eventually does. */
    finish: (o: Partial<Outcome> = {}) => {
      const all = { ...outcome, ...o }
      hold?.(all)
      hold = null
    },
    failRun: (e: unknown) => (runError = e),
    answerPreview: (p: Partial<Preview>) => (preview = { ...preview, ...p }),
    failPreview: (e: unknown) => (previewError = e),
    failStop: (e: unknown) => (stopError = e),
    refuseSudo: () => (sudoAnswer = false),
    refuseConfirm: () => (confirmAnswer = false),
    refuseStop: () => (stopAnswer = false),
    /** Keeps the next "stop it?" open until answerStop. */
    holdStop: () => (stopHoldNext = true),
    answerStop: (ok: boolean) => {
      stopHold?.(ok)
      stopHold = null
    },
    /** Makes the next run wait until finish() is called. */
    pending: () => {
      hold = () => {}
    },
    /** Prints lines while the change is under way, as packages:line arrives. */
    print: (lines: string[]) => {
      for (const cb of listeners) cb(lines)
    },
  }
}

describe('Changes on a host with no terminal', () => {
  // The defect: a WSL distribution has no sshd, so no terminal, and every
  // change dead-ended in "this host has no terminal". It runs here instead.
  it('runs the planned command here and shows what it printed', async () => {
    const s = setup()
    const ran = await s.changes.start(WSL, 'apt', 'upgrade-all', [], false)

    expect(ran).toBe(true)
    expect(s.calls.terminals).toEqual([])
    expect(s.calls.ran).toEqual([{ host: 'wsl', op: 'upgrade-all', names: [], root: false }])
    // The confirmation showed the command that runs — the run plan, flags and
    // all — before anything ran, and that is the one the panel reports.
    expect(s.calls.confirmed.map((c) => c.command)).toEqual(['sudo apt-get upgrade -y'])
    expect(s.changes.shown?.command).toBe('sudo apt-get upgrade -y')
    // It listens for the lines while it runs, on that host.
    expect(s.calls.watched).toEqual(['wsl'])
    expect(s.changes.shown).toMatchObject({
      command: 'sudo apt-get upgrade -y',
      lines: ['Reading package lists...', 'Building dependency tree...'],
      stderr: '',
      notice: '',
      exit: 0,
      error: '',
      state: 'done',
    })
    expect(s.changes.shown?.endedAt).not.toBeNull()
    expect(s.changes.busy).toBe(false)
  })

  it('shows a failed command with its exit code and its error output', async () => {
    const s = setup()
    s.answer({ stderr: 'E: Unable to locate package nope\n', exit: 100 })

    await s.changes.start(WSL, 'apt', 'install', ['nope'], false)

    expect(s.changes.shown?.exit).toBe(100)
    expect(s.changes.shown?.stderr).toBe('E: Unable to locate package nope')
    expect(s.changes.shown?.error).toBe('')
    expect(s.changes.shown?.state).toBe('failed')
  })

  // wsl.exe's note about this computer's proxy is not the command's error: it
  // is passed on as a hint of its own, and the panel shows the two apart.
  it('keeps what the host said about itself out of the error output', async () => {
    const s = setup()
    s.answer({
      stderr: 'E: Unable to locate package nope\n',
      notice: 'wsl: Localhost proxy detected, but not mirrored in WSL.',
      exit: 100,
    })

    await s.changes.start(WSL, 'apt', 'install', ['nope'], false)

    expect(s.changes.shown?.stderr).toBe('E: Unable to locate package nope')
    expect(s.changes.shown?.notice).toBe('wsl: Localhost proxy detected, but not mirrored in WSL.')
  })

  it('runs nothing when the user says no', async () => {
    const s = setup()
    s.refuseConfirm()

    expect(await s.changes.start(WSL, 'apt', 'upgrade-all', [], false)).toBe(false)
    expect(s.calls.ran).toEqual([])
    expect(s.changes.shown).toBeNull()
  })

  it('says plainly that nothing ran when sudo got no password', async () => {
    const s = setup()
    s.refuseSudo()

    await s.changes.start(WSL, 'apt', 'refresh', [], false)

    expect(s.calls.ran).toEqual([])
    expect(s.changes.shown?.exit).toBeNull()
    expect(s.changes.shown?.error).toBe(t.packages.runNeedsPassword)
    expect(s.changes.shown?.state).toBe('failed')
  })

  // A user who may not use sudo at all: the change cannot be made, and both
  // the reason and sudo's own words are on screen rather than a silent no.
  it('says why an account that cannot sudo changes nothing', async () => {
    const s = setup()
    s.failRun({ code: 'CMD_NEEDS_ROOT', message: 'this user cannot use sudo' })

    expect(await s.changes.start(WSL, 'apt', 'upgrade-all', [], false)).toBe(false)
    expect(s.changes.shown?.error).toBe(t.errors.CMD_NEEDS_ROOT)
    expect(s.changes.shown?.stderr).toBe('this user cannot use sudo')
    expect(s.changes.shown?.exit).toBeNull()
    expect(s.changes.shown?.state).toBe('failed')
  })

  it('runs nothing when the command cannot be built', async () => {
    const s = setup({ runPlan: () => Promise.reject({ code: 'INVALID_INPUT', message: 'nope' }) })

    expect(await s.changes.start(WSL, 'apt', 'install', ['--oops'], false)).toBe(false)
    expect(s.calls.ran).toEqual([])
    expect(s.calls.confirmed).toEqual([])
    expect(s.changes.shown?.error).toBe(t.errors.INVALID_INPUT)
  })
})

// The report this answers: an update that ended in 8.6 s looked stuck, because
// the panel said nothing until the command was over. Now it says it is
// running, counts the time, fills up as the host prints, and can be stopped —
// and it says when it is done, with the code and the time it took.
describe('a change while it runs', () => {
  it('says it is running, takes the lines as they print, and blocks the buttons', async () => {
    const s = setup()
    s.pending()
    const running = s.changes.start(WSL, 'apt', 'upgrade-all', [], false)

    // Nothing has come back yet: the panel is already saying so.
    await until(() => s.changes.busy, 'the change to start')
    expect(s.changes.busy).toBe(true)
    expect(s.changes.shown?.state).toBe('running')
    expect(s.changes.shown?.exit).toBeNull()
    expect(s.changes.shown?.endedAt).toBeNull()

    s.print(['Reading package lists...'])
    expect(s.changes.shown?.lines).toEqual(['Reading package lists...'])
    s.print(['Building dependency tree...', 'Reading state information...'])
    expect(s.changes.shown?.lines).toEqual([
      'Reading package lists...',
      'Building dependency tree...',
      'Reading state information...',
    ])
    // Still running: the earlier lines are not lost and nothing claims the end.
    expect(s.changes.shown?.state).toBe('running')
    expect(s.changes.busy).toBe(true)

    s.finish({ stdout: 'Reading package lists...\nBuilding dependency tree...\n' })
    expect(await running).toBe(true)
    expect(s.changes.busy).toBe(false)
    expect(s.changes.shown?.state).toBe('done')
    // What the host answered is the panel's text in the end, not the preview.
    expect(s.changes.shown?.lines).toEqual([
      'Reading package lists...',
      'Building dependency tree...',
    ])
    expect(s.changes.shown?.endedAt).not.toBeNull()
    expect(s.changes.shown?.ms).not.toBeNull()
  })

  it('stops listening when the change ends', async () => {
    const s = setup()
    await s.changes.start(WSL, 'apt', 'refresh', [], false)
    expect(s.listeners).toEqual([])
  })

  it('does not add lines to a change that has already ended', async () => {
    const s = setup()
    await s.changes.start(WSL, 'apt', 'refresh', [], false)
    s.print(['a line that arrived late'])
    expect(s.changes.shown?.lines).toEqual([
      'Reading package lists...',
      'Building dependency tree...',
    ])
  })

  it('stops the change, and says what the host left running', async () => {
    const s = setup()
    s.pending()
    const running = s.changes.start(WSL, 'apt', 'upgrade-all', [], false)
    await until(() => s.changes.busy, 'the change to start')
    s.print(['Unpacking linux-image (5.15.0-91)'])

    const stopping = s.changes.stop()
    await until(() => s.calls.stopped.length === 1, 'the stop to be asked for')
    // The button says it is being stopped rather than looking ignored.
    expect(s.changes.shown?.state).toBe('stopping')
    expect(s.calls.stopped).toEqual(['wsl'])
    await stopping

    s.finish({
      exit: -1,
      stdout: 'Unpacking linux-image (5.15.0-91)\n',
      stopped: { killed: true, waited: 120, checked: true, left: ['4242 apt-get upgrade'] },
    })
    expect(await running).toBe(true)
    expect(s.changes.shown?.state).toBe('stopped')
    // What had printed is still there: the panel keeps the work it saw.
    expect(s.changes.shown?.lines).toEqual(['Unpacking linux-image (5.15.0-91)'])
    expect(s.changes.shown?.stop).toEqual({
      killed: true,
      waited: 120,
      checked: true,
      left: ['4242 apt-get upgrade'],
    })
  })

  // Stopping is the one action that can leave a host worse off than a failed
  // change, so it asks first, with the command that is running on screen.
  it('asks before stopping, with the command that is running', async () => {
    const s = setup()
    s.holdStop()
    s.pending()
    const running = s.changes.start(WSL, 'apt', 'upgrade-all', [], false)
    await until(() => s.changes.busy, 'the change to start')

    const stopping = s.changes.stop()
    await until(() => s.calls.stopAsked.length === 1, 'the question to be asked')

    // The question names the command that would be interrupted.
    expect(s.calls.stopAsked).toEqual([{ command: 'sudo apt-get upgrade -y', state: 'running' }])
    // And nothing stops while it is open.
    expect(s.calls.stopped).toEqual([])
    expect(s.changes.shown?.state).toBe('running')

    s.answerStop(true)
    await until(() => s.calls.stopped.length === 1, 'the stop to go through')
    expect(s.changes.shown?.state).toBe('stopping')

    s.finish({ exit: -1, stopped: { killed: true, waited: 10, checked: true, left: [] } })
    await stopping
    expect(await running).toBe(true)
  })

  it('stops nothing when the user says no', async () => {
    const s = setup()
    s.holdStop()
    s.pending()
    const running = s.changes.start(WSL, 'apt', 'upgrade-all', [], false)
    await until(() => s.changes.busy, 'the change to start')

    const stopping = s.changes.stop()
    await until(() => s.calls.stopAsked.length === 1, 'the question to be asked')
    s.answerStop(false)
    await stopping

    expect(s.calls.stopped).toEqual([])
    // The panel does not say it is stopping, and the change goes on running.
    expect(s.changes.shown?.state).toBe('running')
    expect(s.changes.busy).toBe(true)

    s.finish({})
    expect(await running).toBe(true)
  })

  // A stop that was refused is not a stop: the change is still running, and
  // the panel says why rather than looking like a button that did nothing.
  it('says why a stop was refused, and keeps the change running', async () => {
    const s = setup()
    s.pending()
    const running = s.changes.start(WSL, 'apt', 'upgrade-all', [], false)
    await until(() => s.changes.busy, 'the change to start')
    s.failStop({ code: 'APP_LOCKED', message: 'the app is locked' })

    await s.changes.stop()
    expect(s.changes.shown?.state).toBe('running')
    expect(s.changes.shown?.error).toBe(t.errors.APP_LOCKED)
    expect(s.changes.busy).toBe(true)

    s.finish({})
    expect(await running).toBe(true)
  })

  // A host whose shell cannot stream reports nothing until the end, and the
  // outcome carries what it printed: the blocking path is still the fallback.
  it('shows what a host that cannot stream printed, all at once', async () => {
    const s = setup({ lines: () => () => {} })
    const ran = await s.changes.start(WSL, 'apt', 'refresh', [], false)
    expect(ran).toBe(true)
    expect(s.changes.shown?.state).toBe('done')
    expect(s.changes.shown?.lines).toEqual([
      'Reading package lists...',
      'Building dependency tree...',
    ])
  })

  it('stops nothing when no change runs', async () => {
    const s = setup()
    await s.changes.stop()
    expect(s.calls.stopped).toEqual([])
  })
})

// The report this answers: the dialog showed the command without -y and the
// dpkg options, while the line that ran carried them. What is shown is now the
// line that runs, from the same builder in the backend.
describe('what the confirmation shows', () => {
  it('shows the command that runs, not the tidied one a terminal would get', async () => {
    const s = setup()
    await s.changes.start(WSL, 'apt', 'upgrade-all', [], false)

    // The terminal plan is not consulted at all on a host with no terminal.
    expect(s.calls.planned).toEqual([])
    expect(s.calls.runPlanned).toEqual([
      { manager: 'apt', op: 'upgrade-all', names: [], root: false },
    ])
    expect(s.calls.confirmed[0]?.command).toBe('sudo apt-get upgrade -y')
  })

  it('shows a root login a command with no sudo, as it runs', async () => {
    const s = setup()
    await s.changes.start(WSL, 'apt', 'upgrade-all', [], true)
    expect(s.calls.runPlanned[0]?.root).toBe(true)
    expect(s.calls.ran[0]?.root).toBe(true)
  })

  // A removal takes away packages nobody named: the host is asked first, and
  // the dialog is given every package, not only the ones asked for.
  it('plays a removal first and passes on every package it would take away', async () => {
    const s = setup()
    s.answerPreview({
      command: 'apt-get -s remove nginx',
      packages: ['nginx', 'nginx-common', 'nginx-core'],
    })

    await s.changes.start(WSL, 'apt', 'remove', ['nginx'], false)

    expect(s.calls.previewed).toEqual([{ host: 'wsl', op: 'remove', names: ['nginx'] }])
    expect(s.calls.confirmed[0]?.preview).toMatchObject({
      failed: false,
      packages: ['nginx', 'nginx-common', 'nginx-core'],
    })
  })

  it('says the host could not list them rather than naming only what was asked', async () => {
    const s = setup()
    s.answerPreview({ failed: true, why: 'E: Could not get lock /var/lib/dpkg/lock' })

    await s.changes.start(WSL, 'apt', 'remove', ['nginx'], false)

    expect(s.calls.confirmed[0]?.preview).toMatchObject({
      failed: true,
      packages: [],
      why: 'E: Could not get lock /var/lib/dpkg/lock',
    })
  })

  // A preview that could not even be asked for still lets the change through:
  // the dialog says the list is unknown, and the user decides with that.
  it('carries on when the host could not be asked at all', async () => {
    const s = setup()
    s.failPreview({ code: 'CONN_NOT_CONNECTED', message: 'not connected' })

    expect(await s.changes.start(WSL, 'apt', 'remove', ['nginx'], false)).toBe(true)
    expect(s.calls.confirmed[0]?.preview?.failed).toBe(true)
    expect(s.calls.ran).toHaveLength(1)
  })

  it('plays nothing for a change that takes nothing away unasked', async () => {
    const s = setup()
    await s.changes.start(WSL, 'apt', 'upgrade', ['nginx'], false)
    expect(s.calls.previewed).toEqual([])
    expect(s.calls.confirmed[0]?.preview).toBeNull()
  })
})

describe('Changes on an SSH host', () => {
  // The path every change took before WSL exists at all: the command is typed
  // into the host's terminal for the user to run, and Davish runs nothing.
  it('types the command into the terminal and runs nothing', async () => {
    const s = setup()

    expect(await s.changes.start(SSH, 'apt', 'upgrade', ['nginx'], true)).toBe(true)

    expect(s.calls.terminals).toEqual([{ host: 'srv', command: 'sudo apt-get upgrade' }])
    expect(s.calls.ran).toEqual([])
    // The terminal gets the line a person would type, and nothing is played.
    expect(s.calls.runPlanned).toEqual([])
    expect(s.calls.previewed).toEqual([])
    // No confirmation: the terminal is where the user checks the command.
    expect(s.calls.confirmed).toEqual([])
    // And no panel, so nothing to listen to.
    expect(s.calls.watched).toEqual([])
    expect(s.changes.shown).toBeNull()
  })
})

describe('textLines', () => {
  it('splits output into the lines it printed', () => {
    expect(textLines('a\nb\n')).toEqual(['a', 'b'])
    expect(textLines('a\r\nb')).toEqual(['a', 'b'])
    expect(textLines('')).toEqual([])
    expect(textLines('\n')).toEqual([])
  })
})

describe('elapsed', () => {
  it('counts a short change in seconds and a long one in minutes', () => {
    expect(elapsed(8591)).toBe('8.6 s')
    expect(elapsed(0)).toBe('0.0 s')
    expect(elapsed(61_000)).toBe('1:01')
    expect(elapsed(600_000)).toBe('10:00')
    // A clock that went backwards says nothing rather than a negative time.
    expect(elapsed(-5)).toBe('0.0 s')
  })
})
