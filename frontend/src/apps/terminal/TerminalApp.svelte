<script lang="ts">
  import Dialog from '../../lib/ui/Dialog.svelte'
  import type { Terminal } from '@xterm/xterm'
  import { untrack } from 'svelte'
  import { flip } from 'svelte/animate'

  import { benchConfig } from '../../lib/api/bench'
  import { toUserError } from '../../lib/api/errors'
  import { onTermData, onTermExit } from '../../lib/api/events'
  import { filesHome } from '../../lib/api/files'
  import { hasRuntime } from '../../lib/api/runtime'
  import {
    decodeOutput,
    termClose,
    termAtPrompt,
    termResize,
    type LocalShell,
    termLocalShells,
    termStart,
    termStartLocalShell,
    termWrite,
  } from '../../lib/api/terminal'
  import { loadRaw, save } from '../../lib/stores/persist'
  import { t } from '../../lib/i18n'
  import { bindings, titled } from '../../lib/keys/bindings.svelte'
  import { useCommands } from '../../lib/keys/handlers.svelte'
  import { useAppMenu } from '../../lib/shell/menus.svelte'
  import { snippets } from '../../lib/stores/snippets.svelte'
  import { deploys, DEPLOY_OSC, parseMark } from '../../lib/stores/deploys.svelte'
  import { notifications } from '../../lib/stores/notifications.svelte'
  import { servers } from '../../lib/stores/servers.svelte'
  import { settings } from '../../lib/stores/settings.svelte'
  import { terminalTabs } from '../../lib/stores/terminalTabs.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import PopupMenu from '../../lib/ui/PopupMenu.svelte'
  import { getWindowContext } from '../../lib/wm/context'
  import { openFilesAt, type TerminalRequest, terminalRequests } from '../../lib/wm/intents.svelte'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import { wm } from '../../lib/wm/windowManager.svelte'
  import { mockHome } from '../files/mockFs'
  import type { AppProps } from '../types'
  import { ALIAS_PREFIX, byAlias, suggestFor, varsIn } from '../snippets/extras'
  import type { Snippet } from '../snippets/snippets'
  import { aliasIn } from './abbrev'
  import { belowContent } from './belowContent'
  import { absoluteCwd, cwdFromTitle, fitPath, parseOsc7, ranIn, tabCwd } from './cwd'
  import DeployProgress from './DeployProgress.svelte'
  import { MockShell } from './mockShell'
  import { schemeFor } from './schemes'
  import SessionLimitDialog from './SessionLimitDialog.svelte'
  import { reusableTab } from './reuse'
  import { mayType, multiline as isMultiline } from './typeInput'
  import XTerm from './XTerm.svelte'
  import { tmuxOn, tmuxSession } from '../../mobile/tmux'

  let { win }: AppProps = $props()

  const ctx = getWindowContext()
  const server = $derived(servers.list.find((s) => s.id === win.serverID))
  const online = $derived(server?.state === 'connected')

  interface Tab {
    id: number
    /** A shell on this computer, not on the server (ADR 0034). */
    local?: boolean
    /** Which local shell (an id from termLocalShells), '' for the default (#712). */
    shell?: string
    /** Its name, for the tab until the shell names itself. */
    shellName?: string
    cwd: string
    /** Where the shell starts, when another app asked for a folder. */
    startDir?: string
    /** The tmux session the tab lives in, on a phone (mobile/tmux.ts). */
    tmux?: string
    /** Typed at the first prompt, not run. */
    startInput?: string
    /** Nonce of the deploy run startInput starts, shown above the terminal. */
    deploy?: string
    /** startInput was confirmed in a dialog: press Enter after it. */
    startRun?: boolean
    /** startInput is the user's own text, typed as written (TerminalRequest.own). */
    startOwn?: boolean
    /** The shell says its folder by OSC 7, so titles need not be read for it. */
    osc7?: boolean
    /** Title the remote shell sets (bash sets "user@host: cwd" for xterm). */
    title?: string
    /** Remote PTY session, while one is open. */
    session?: string
    starting?: boolean
    /** The session dropped or failed to open; waits for the user to reopen it. */
    lost?: 'dropped' | 'failed'
    /** Set once its xterm exists; reactive, unlike the terms map below. */
    ready?: boolean
    /** Keys went into this shell since the last Enter, so a command may not
     * be typed over what is already on its line (issue #670). */
    typedSinceEnter?: boolean
  }

  let nextId = 1
  const SHELL_KEY = 'terminal:localShell'
  const stored = loadRaw(SHELL_KEY)
  let lastShell = typeof stored === 'string' ? stored : ''
  const tabAt = (req?: TerminalRequest, local = false, shell?: LocalShell): Tab => ({
    id: nextId++,
    local,
    shell: local ? (shell?.id ?? lastShell) : undefined,
    shellName: shell && !shell.default ? shell.name : undefined,
    cwd: req?.dir ?? '~',
    startDir: req?.dir,
    startInput: req?.input,
    deploy: req?.deploy,
    startRun: req?.run,
    startOwn: req?.own,
  })
  // A window opened to show a folder starts there instead of at home.
  const asked = untrack(() => terminalRequests.take(win))
  let tabs = $state<Tab[]>(asked.length > 0 ? asked.map((r) => tabAt(r)) : [tabAt()])
  let activeId = $state(1)
  const activeTab = $derived(tabs.find((x) => x.id === activeId))
  // Saved commands of the active tab's machine: a tab on this computer gets
  // only the ones for every server.
  const snippetServer = $derived(activeTab?.local ? '' : win.serverID)
  // Component and xterm instances stay out of $state, which would proxy them.
  const views: Record<number, XTerm> = {}
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- holds xterm instances; Tab.ready carries the reactivity
  const terms = new Map<number, Terminal>()

  // Undo modes a dead full-screen program left on (alternate screen, mouse
  // reporting, hidden cursor) so the notice and the next shell show normally.
  const RESTORE = '\x1b[?1049l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[!p'

  function title(tab: Tab) {
    if (tab.local) return tab.title || tab.shellName || t.terminal.localTab
    return tab.title || `${server?.user ?? ''}@${server?.name ?? ''}: ${tab.cwd}`
  }

  // A tab shows where its shell is: the server is in the menu bar, and
  // "root@host:" on every tab only pushes the folders out. Each tab gets an
  // equal share of the strip and shows as many of the last folders as fit
  // in it, at least the last one; more tabs than that scroll sideways.
  function label(tab: Tab, width: number) {
    if (tab.local && !tab.osc7 && !cwdFromTitle(tab.title ?? '')) return title(tab)
    return fitPath(tabCwd(tab), (s) => textWidth(s) <= width)
  }

  // The phone's drawer (./phone) shows a tab's whole folder and one dot for
  // its session.
  let tabDrawer = $state(false)
  const phonePath = (tab: Tab) =>
    tab.local && !tab.osc7 && !cwdFromTitle(tab.title ?? '') ? title(tab) : tabCwd(tab)
  const tone = (tab: Tab): 'ok' | 'busy' | 'bad' | 'off' =>
    tab.lost ? 'bad' : tab.starting ? 'busy' : tab.session ? 'ok' : 'off'

  // Measured in the tabs' own font, so a share fits what is drawn.
  let measureCtx: CanvasRenderingContext2D | null = null
  function textWidth(s: string): number {
    if (!measureCtx) {
      measureCtx = document.createElement('canvas').getContext('2d')
      if (!measureCtx || !strip) return s.length * 7
      measureCtx.font = getComputedStyle(strip).font
    }
    return measureCtx.measureText(s).width
  }

  // Input goes to the shell one write after another, in order. Each Wails
  // call runs on its own goroutine, so two writes sent back to back (Backspace
  // then a pasted command, from the list under ";") could arrive swapped.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never rendered
  const writes = new Map<number, Promise<void>>()
  function send(tab: Tab, data: string) {
    const id = tab.session
    if (!id) return
    const next = (writes.get(tab.id) ?? Promise.resolve())
      .then(() => termWrite(id, data))
      .catch(() => {})
    writes.set(tab.id, next)
  }

  function connect(tab: Tab, term: Terminal) {
    if (tab.deploy) deploys.onInterrupt(tab.deploy, () => interrupt(tab))
    term.parser.registerOscHandler(7, (data) => {
      const cwd = parseOsc7(data)
      if (cwd) {
        tab.cwd = cwd
        tab.osc7 = true
      }
      return true
    })
    // Deploy marks are swallowed whatever they hold; only this tab's run
    // takes them (.claude/docs/adr/0012).
    term.parser.registerOscHandler(DEPLOY_OSC, (data) => {
      const m = parseMark(data)
      if (m && m.nonce === tab.deploy) deploys.apply(m)
      return true
    })
    if (!hasRuntime) {
      mock(tab, term)
      return
    }
    terms.set(tab.id, term)
    term.onData((data) => {
      send(tab, data)
      // Enter starts the command: from then on the line is the shell's, until
      // the person types again (issue #670).
      tab.typedSinceEnter = !data.includes('\r') && !data.includes('\n')
      // Ctrl-C ends the deploy line, which then prints no end mark.
      if (tab.deploy && data.includes('\x03')) deploys.stop(tab.deploy)
    })
    term.onResize(({ cols, rows }) => {
      if (tab.session) void termResize(tab.session, cols, rows)
    })
    term.onTitleChange((title) => {
      tab.title = title
      const cwd = tab.osc7 ? null : cwdFromTitle(title)
      if (cwd) tab.cwd = cwd
    })
    tab.ready = true
    // The waiting note is drawn by the window, not written into the buffer:
    // a status that scrolls away with the output is a status nobody trusts.
  }

  /** Shows the active tab's folder in Files. */
  async function openInFiles() {
    const cwd = tabs.find((x) => x.id === activeId)?.cwd ?? '~'
    const home = cwd.startsWith('~') ? (hasRuntime ? await filesHome(win.serverID) : mockHome) : ''
    const path = absoluteCwd(cwd, home)
    if (path) openFilesAt(win.serverID, path)
  }

  /** Ctrl-C for the tab's run; a line not typed yet is never typed. */
  function interrupt(tab: Tab) {
    tab.startInput = undefined
    send(tab, '\x03')
    if (tab.deploy) deploys.stop(tab.deploy)
  }

  // The browser preview has no Go side: run the scripted shell instead.
  function mock(tab: Tab, term: Terminal) {
    const shell = new MockShell({
      user: tab.local ? 'you' : (server?.user ?? 'user'),
      host: tab.local ? 'this-computer' : (server?.name ?? 'server'),
      banner: t.terminal.mockBanner,
      emit: (data) => term.write(data),
      onCwd: (cwd) => (tab.cwd = cwd),
      onExit: () => closeTab(tab.id),
    })
    term.onData((data) => shell.input(data))
    shell.start()
  }

  // Open a remote shell for every new or reopened tab while the server is up.
  // A lost session stays closed until the user reopens it, like a terminal app
  // whose process ended: its output stays readable.
  // A tab on this computer starts at once, whether the server is up or not.
  $effect(() => {
    if (!hasRuntime) return
    for (const tab of tabs) {
      const term = terms.get(tab.id)
      if (!tab.ready || !term || tab.session || tab.starting || tab.lost) continue
      if (!tab.local && !online) continue
      tab.starting = true
      // On a phone each tab lives in a tmux session, kept when it is
      // reopened, so a dropped connection finds the work still running.
      if (import.meta.env.MODE === 'mobile' && !tab.local && tmuxOn()) {
        tab.tmux ??= tmuxSession(tabs.filter((x) => x !== tab).map((x) => x.tmux))
      }
      const start = tab.local
        ? termStartLocalShell(term.cols, term.rows, settings.terminalPrompt, tab.shell ?? '')
        : termStart(
            win.serverID,
            term.cols,
            term.rows,
            settings.terminalPrompt,
            tab.startDir,
            tab.tmux,
          )
      start
        .then((id) => {
          tab.session = id
          if (limited === tab.id) limited = null
          // Typed once the prompt is drawn: input written earlier is echoed
          // by the terminal before the prompt, so it looks misplaced.
          if (tab.startInput) typeWhenQuiet(tab, 3000)
        })
        .catch((e: unknown) => {
          if (!tab.local && toUserError(e).code === 'CONN_SESSION_LIMIT') {
            // The server's MaxSessions: offer to close other tabs instead.
            if (limited !== tab.id) term.write(`\r\n\x1b[33m${t.terminal.limit.waiting}\x1b[0m\r\n`)
            limited = tab.id
          } else term.write(`\r\n\x1b[31m${t.terminal.startFailed}\x1b[0m\r\n`)
          tab.lost = 'failed'
        })
        .finally(() => (tab.starting = false))
    }
  })

  /** The tab the server refused a session (MaxSessions), while the dialog offers to make room. */
  let limited = $state<number | null>(null)

  /** Asks again for the session of the limited tab. */
  function retryLimited() {
    const tab = tabs.find((x) => x.id === limited)
    if (!tab) {
      limited = null
      return
    }
    tab.lost = undefined
  }

  // Other windows' dialogs list this window's tabs, and may close them.
  $effect(() =>
    terminalTabs.add(win.id, {
      serverID: win.serverID,
      tabs: () =>
        tabs
          .filter((x) => x.session && !x.local)
          .map((x) => ({ windowId: win.id, tabId: x.id, label: title(x) })),
      close: (id) => closeTab(id),
    }),
  )

  function reopen(tab: Tab) {
    tab.lost = undefined
    const term = terms.get(tab.id)
    term?.write('\r\n')
    if (!online) void servers.ensureConnected(win.serverID)
    // A canvas that lost the connection may not repaint until something is
    // typed (the person's own Enter was what showed the new shell); the new
    // prompt goes to the bottom, so show that row.
    term?.scrollToBottom()
    if (term) term.refresh(0, term.rows - 1)
    term?.focus()
  }

  $effect(() => {
    if (!hasRuntime) return
    const offData = onTermData(({ id, b64 }) => {
      const tab = tabs.find((x) => x.session === id)
      if (!tab) return
      terms.get(tab.id)?.write(decodeOutput(b64))
      if (tab.startInput) typeWhenQuiet(tab, 250)
    })
    const offExit = onTermExit(({ id, code }) => {
      const tab = tabs.find((x) => x.session === id)
      if (!tab) return
      tab.session = undefined
      if (tab.deploy) deploys.stop(tab.deploy)
      // -1: the connection dropped, not the shell; keep the tab to reopen it.
      // A shell on this computer has no connection: it ended, so the tab closes.
      if (code === -1 && !tab.local) {
        // A program redrawing in place may have left the cursor mid-screen;
        // the notice and the next shell go below its output, not over it.
        const term = terms.get(tab.id)
        term?.write(RESTORE, () =>
          term.write(
            `${belowContent(term.buffer.active)}\r\n\x1b[33m${t.terminal.lost}\x1b[0m\r\n`,
          ),
        )
        tab.lost = 'dropped'
      } else closeTab(tab.id)
    })
    return () => {
      offData()
      offExit()
      for (const tab of tabs) if (tab.session) void termClose(tab.session)
    }
  })

  // Pending start input per tab: typed after ms without output, which is
  // when the shell has finished drawing its prompt.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never rendered
  const quiet = new Map<number, ReturnType<typeof setTimeout>>()
  /** A line with a control character is not typed: say so, since the tab would just open empty. */
  function refuseInput() {
    notifications.add({
      id: 'terminal-input-refused',
      level: 'warn',
      title: t.terminal.inputRefused,
      body: '',
      serverID: win.serverID,
      at: Date.now(),
    })
  }

  function typeWhenQuiet(tab: Tab, ms: number) {
    clearTimeout(quiet.get(tab.id))
    quiet.set(
      tab.id,
      setTimeout(() => {
        quiet.delete(tab.id)
        const input = tab.startInput
        tab.startInput = undefined
        if (!input) return
        if (mayType(input, tab.startOwn)) send(tab, input + (tab.startRun ? '\r' : ''))
        else refuseInput()
      }, ms),
    )
  }

  function newTab(req?: TerminalRequest, local = false, shell?: LocalShell) {
    if (shell) {
      lastShell = shell.default ? '' : shell.id
      save(SHELL_KEY, lastShell)
    }
    const tab = tabAt(req, local, shell)
    tabs.push(tab)
    activeId = tab.id
  }

  // The memory bench (scripts/bench.sh, DAVISH_BENCH_TABS) measures several
  // shells at once; outside a bench this asks once and opens nothing.
  if (hasRuntime)
    void benchConfig().then((b) => {
      for (let i = tabs.length; i < b.terminalTabs; i++) newTab()
    })

  /**
   * Takes the requests waiting for this window, in order. Each one is typed
   * into a tab that already sits at a prompt, when the server says that tab's
   * shell is the program in front of its terminal; otherwise it gets a tab of
   * its own (issue #670). Anything doubtful opens a tab: typing into a tab that
   * runs vim, a REPL or an ssh session of its own is worse than an extra one.
   */
  async function place(reqs: TerminalRequest[]) {
    for (const req of reqs) {
      const tab = req.forceNew ? undefined : await promptTab(req)
      if (!tab) {
        newTab(req)
        continue
      }
      const input = req.input ?? ''
      // The check the typing itself goes through (GHSA-rxw6-gjr8-wqrr): text
      // that may not be typed here gets a tab of its own, as before.
      if (!mayType(input, req.own)) {
        newTab(req)
        continue
      }
      activeId = tab.id
      tab.typedSinceEnter = true
      send(tab, input + (req.run ? '\r' : ''))
      if (req.run && req.dir) ranIn(tab, req.dir)
      terms.get(tab.id)?.focus()
    }
  }

  /**
   * The tab this request may be typed into: one with nothing being typed, in
   * no deploy run, that also has a shell waiting at its prompt on the server.
   * Only this computer's answer counts for that last part, and no answer at all
   * (the browser preview, a phone's tmux) means a new tab.
   */
  async function promptTab(req: TerminalRequest) {
    if (!hasRuntime) return undefined
    // Requests are for the window's server: a tab on this computer is never
    // one they may be typed into.
    const tab = reusableTab(tabs, { ...req, local: false })
    if (!tab?.session) return undefined
    try {
      return (await termAtPrompt(tab.session)) ? tab : undefined
    } catch {
      return undefined
    }
  }

  // "Open Terminal here" from Files, while this window is already open.
  $effect(() => {
    if (!terminalRequests.waiting(win)) return
    const taken = untrack(() => terminalRequests.take(win))
    void place(taken)
  })

  /** Closes a tab; resolves once its session is closed on the server. */
  function closeTab(id: number): Promise<void> {
    const i = tabs.findIndex((tb) => tb.id === id)
    if (i === -1) return Promise.resolve()
    if (limited === id) limited = null
    const session = tabs[i]?.session
    const closed = session ? termClose(session).catch(() => {}) : Promise.resolve()
    const nonce = tabs[i]?.deploy
    if (nonce) {
      deploys.stop(nonce)
      deploys.forget(nonce)
    }
    terms.delete(id)
    writes.delete(id)
    tabs.splice(i, 1)
    const next = tabs[Math.min(i, tabs.length - 1)]
    if (next) activeId = next.id
    else wm.close(win.id)
    return closed
  }

  // The tabs scroll when they do not fit; the wheel moves them sideways, and
  // the active tab is kept in view when it changes or one is added.
  let strip: HTMLDivElement | undefined = $state()
  let tabsBox: HTMLDivElement | undefined = $state()
  // How wide one tab's text may be: the room beside "+", shared out, less
  // each tab's padding. Closing tabs or widening the window gives more.
  let room = $state(0)
  $effect(() => {
    if (!tabsBox) return
    const ro = new ResizeObserver(() => {
      const add = tabsBox!.lastElementChild as HTMLElement | null
      room = tabsBox!.clientWidth - (add?.offsetWidth ?? 0) - 8
    })
    ro.observe(tabsBox)
    return () => ro.disconnect()
  })
  const TAB_GAP = 4
  const MAX_LABEL = 320
  const share = $derived.by(() => {
    const n = Math.max(1, tabs.length)
    const padding = n > 1 ? 40 : 24 // .closable .label, and .label
    return Math.min(MAX_LABEL, (room - TAB_GAP * (n - 1)) / n - padding)
  })

  // A tab is dragged sideways to a new place, as on macOS and Windows: it
  // swaps with a neighbour once the pointer crosses that neighbour's middle,
  // and the others slide over (animate:flip). Positions come from offsetLeft,
  // which the slide's transform does not move, so a swap never flickers back.
  let draggedTab = $state<number | null>(null)
  let tabDragMoved = false
  function dragTab(e: PointerEvent, id: number) {
    if (e.button !== 0 || !strip) return
    const x0 = e.clientX
    tabDragMoved = false
    const move = (ev: PointerEvent) => {
      if (!strip) return
      if (!tabDragMoved) {
        if (Math.abs(ev.clientX - x0) < 5) return
        tabDragMoved = true
        draggedTab = id
      }
      const from = tabs.findIndex((x) => x.id === id)
      const x = ev.clientX - strip.getBoundingClientRect().left + strip.scrollLeft
      const items = [...strip.querySelectorAll<HTMLElement>('[data-tab]')]
      let to = from
      items.forEach((it, i) => {
        const mid = it.offsetLeft + it.offsetWidth / 2
        if (i < from && x < mid) to = Math.min(to, i)
        if (i > from && x > mid) to = Math.max(to, i)
      })
      if (to !== from && from >= 0) {
        const [tab] = tabs.splice(from, 1)
        if (tab) tabs.splice(to, 0, tab)
      }
    }
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', up)
      draggedTab = null
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', up)
  }

  function wheelToSide(e: WheelEvent) {
    if (!strip || strip.scrollWidth <= strip.clientWidth || Math.abs(e.deltaX) > Math.abs(e.deltaY))
      return
    strip.scrollLeft += e.deltaY
    e.preventDefault()
  }
  $effect(() => {
    void activeId
    void tabs.length
    strip
      ?.querySelector('[aria-selected="true"]')
      ?.scrollIntoView({ inline: 'nearest', block: 'nearest' })
  })

  // Typing should go to the terminal whenever its window comes to the front.
  $effect(() => {
    if (ctx.focused && !palette) views[activeId]?.focus()
  })

  // The saved-command picker and form, over the active tab (M62). Loaded on
  // first use, so the Terminal's own chunk stays as it was.
  let palette = $state<{
    mode: 'pick' | 'save'
    selection: string
    /** A short name expanded to a command with {{placeholders}}: ask for them first. */
    fill?: Snippet
  } | null>(null)

  function pick() {
    palette = palette?.mode === 'pick' ? null : { mode: 'pick', selection: '' }
  }

  // On a phone the row of extra keys asks for the saved commands here
  // (mobile/TerminalKeys.svelte), as the menu and its shortcut do.
  let screenEl = $state<HTMLDivElement>()
  $effect(() => {
    const el = screenEl
    if (import.meta.env.MODE !== 'mobile' || !el) return
    el.addEventListener('mobilesnippets', pick)
    return () => el.removeEventListener('mobilesnippets', pick)
  })

  function keep(selection = views[activeId]?.selection() ?? '') {
    palette = { mode: 'save', selection }
  }

  function closePalette() {
    palette = null
    views[activeId]?.focus()
  }

  // A command with a line break is shown before it is typed: a shell without
  // bracketed paste runs each line as soon as it reads the break, so "typed,
  // not run" holds for one line only. A saved command can arrive by sync.
  let multiline = $state.raw<{ text: string; type: () => void } | null>(null)

  function typeChecked(text: string, type: () => void) {
    if (isMultiline(text)) multiline = { text, type }
    else type()
  }

  function insert(text: string) {
    palette = null
    const view = views[activeId]
    typeChecked(text, () => view?.type(text))
  }

  /** Types found in place of word, the short name before the cursor; not run. */
  function use(word: string, found: Snippet) {
    suggest = null
    const view = views[activeId]
    view?.erase([...word].length)
    if (varsIn(found.command).length > 0) palette = { mode: 'pick', selection: '', fill: found }
    else typeChecked(found.command, () => view?.type(found.command))
  }

  /** ";dv-log" + Tab with the list closed (Esc): the saved command, typed, not run. */
  function expand(word: string): boolean {
    if (!settings.terminalAbbrev) return false
    const alias = aliasIn(word, ALIAS_PREFIX)
    const found = alias ? byAlias(snippets.list, snippetServer, alias) : undefined
    if (!found) return false
    use(word, found)
    return true
  }

  // The list under ";" in the terminal: typing filters it, ↑↓ moves, Tab or
  // Enter types the command, Esc hides it until the word changes.
  let suggest = $state<{
    word: string
    items: Snippet[]
    index: number
    x: number
    y: number
    h: number
  } | null>(null)
  let dismissed = ''
  // Sizes that keep the list inside the terminal: above the line near the bottom, left near the edge.
  let screenW = $state(0)
  let screenH = $state(0)
  let listW = $state(0)
  let listH = $state(0)
  const listLeft = $derived(suggest ? Math.max(8, Math.min(suggest.x, screenW - listW - 8)) : 0)
  const listTop = $derived(
    !suggest
      ? 0
      : suggest.y + 4 + listH <= screenH - 4
        ? suggest.y + 4
        : Math.max(4, suggest.y - suggest.h - listH - 4),
  )

  function onword(word: string) {
    if (!settings.terminalAbbrev || !word.startsWith(ALIAS_PREFIX) || word === dismissed) {
      suggest = null
      if (!word.startsWith(ALIAS_PREFIX)) dismissed = ''
      return
    }
    const items = suggestFor(snippets.list, snippetServer, word.slice(ALIAS_PREFIX.length))
    const at = views[activeId]?.cursorAt([...word].length)
    if (items.length === 0 || !at) {
      suggest = null
      return
    }
    const keep = suggest && suggest.word === word ? suggest.index : 0
    suggest = { word, items, index: Math.min(keep, items.length - 1), ...at }
  }

  function onkey(e: KeyboardEvent): boolean {
    const sg = suggest
    if (!sg || e.ctrlKey || e.altKey || e.metaKey) return false
    const n = sg.items.length
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      sg.index = (sg.index + (e.key === 'ArrowDown' ? 1 : n - 1)) % n
      return true
    }
    if ((e.key === 'Tab' && !e.shiftKey) || e.key === 'Enter') {
      const found = sg.items[sg.index]
      if (found) use(sg.word, found)
      return true
    }
    if (e.key === 'Escape') {
      dismissed = sg.word
      suggest = null
      return true
    }
    return false
  }

  // Another tab, or the list's window losing focus, closes it.
  $effect(() => {
    void activeId
    if (!ctx.focused) suggest = null
    return () => (suggest = null)
  })

  // "+" asks where the new tab goes: the server or this computer.
  let addMenu = $state<{ x: number; y: number } | null>(null)
  // The shells on this computer, asked when "+" opens (so WSL is not run
  // at every start); the last one picked opens with "Tab on This Computer".
  let localShells = $state.raw<LocalShell[]>([])
  async function askShells() {
    try {
      localShells = await termLocalShells()
    } catch {
      localShells = []
    }
  }
  let addButton = $state<HTMLButtonElement>()

  // New tab opens one on the window's server, the first choice under "+",
  // and Close tab closes the active one (the last closes the window, as its
  // × would). Inside the shell only Terminal commands take keys
  // (lib/keys/dispatch.ts), so these still work there.
  useAppMenu(() => [
    {
      label: t.terminal.newServerTab(server?.name ?? win.serverID),
      command: 'terminal.newTab',
      run: () => newTab(),
    },
    {
      label: t.terminal.newLocalTab,
      command: 'terminal.newLocalTab',
      run: () => newTab(undefined, true),
    },
    { label: t.terminal.closeTab, command: 'terminal.closeTab', run: () => closeTab(activeId) },
    null,
    { label: t.snippets.pickMenu, command: 'terminal.insertSnippet', run: pick },
    { label: t.snippets.keepMenu, command: 'terminal.saveSnippet', run: () => keep() },
  ])

  // No key by default; as the folder button beside the tabs, while it is enabled.
  useCommands({
    'terminal.openInFiles': {
      run: () => void openInFiles(),
      when: () => online && !activeTab?.local,
    },
  })
</script>

<TitleBar>
  {#if import.meta.env.MODE === 'mobile'}
    <!-- A phone lists the tabs in a drawer: a strip of small tabs was too hard to hit. -->
    {#await import('./phone') then m}
      <m.TabTrigger
        path={activeTab ? phonePath(activeTab) : ''}
        count={tabs.length}
        onopen={() => (tabDrawer = true)}
      />
    {/await}
  {:else}
    <div class="tabs" bind:this={tabsBox}>
      <!-- Only the tabs scroll: the "+" and the run status beside them stay put. -->
      <div class="strip" role="tablist" bind:this={strip} onwheel={wheelToSide}>
        {#each tabs as tab (tab.id)}
          <div
            class="tab"
            class:active={tab.id === activeId}
            class:closable={tabs.length > 1}
            class:dragged={draggedTab === tab.id}
            data-tab
            animate:flip={{ duration: 160 }}
          >
            <button
              role="tab"
              class="label"
              title={title(tab)}
              aria-selected={tab.id === activeId}
              onpointerdown={(e) => dragTab(e, tab.id)}
              onclick={() => {
                // The click that ends a drag only drops the tab.
                if (tabDragMoved) tabDragMoved = false
                else activeId = tab.id
              }}
            >
              {label(tab, share)}
            </button>
            {#if tabs.length > 1}
              <button
                class="close"
                aria-label={t.terminal.closeTab}
                title={titled(t.terminal.closeTab, 'terminal.closeTab')}
                onclick={() => closeTab(tab.id)}
              >
                <Icon name="close" size={10} strokeWidth={2.5} />
              </button>
            {/if}
          </div>
        {/each}
      </div>
      <button
        class="add"
        aria-label={t.terminal.newTab}
        title={titled(t.terminal.newTab, 'terminal.newTab')}
        aria-haspopup="menu"
        bind:this={addButton}
        onclick={(e) => {
          const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
          addMenu = addMenu ? null : { x: r.left, y: r.bottom + 4 }
          if (addMenu && import.meta.env.MODE !== 'mobile') void askShells()
        }}
      >
        <Icon name="plus" size={12} strokeWidth={2.2} />
      </button>
    </div>
  {/if}
  {#if activeTab?.deploy && deploys.runs[activeTab.deploy]}
    <!-- Floats at the right of the title bar: in the row it pushed the
         centered tabs aside, and they jumped from under the pointer. -->
    <div class="runbox">
      <DeployProgress
        run={deploys.runs[activeTab.deploy]!}
        onstop={() => interrupt(activeTab!)}
        onhide={() => {
          if (activeTab?.deploy) deploys.forget(activeTab.deploy)
          if (activeTab) activeTab.deploy = undefined
        }}
      />
    </div>
  {/if}
  <span class="spacer">
    <button
      class="add"
      aria-label={t.terminal.openInFiles}
      title={titled(t.terminal.openInFiles, 'terminal.openInFiles')}
      disabled={!online || activeTab?.local}
      onclick={() => void openInFiles()}
    >
      <Icon name="folder" size={13} />
    </button>
  </span>
</TitleBar>

{#if import.meta.env.MODE === 'mobile'}
  {#await import('./phone') then m}
    <m.TabDrawer
      open={tabDrawer}
      items={tabs.map((x) => ({ id: x.id, path: phonePath(x), detail: title(x), tone: tone(x) }))}
      {activeId}
      onpick={(id) => (activeId = id)}
      onclosetab={(id) => void closeTab(id)}
      onnew={() => newTab()}
      onclose={() => (tabDrawer = false)}
    />
  {/await}
{/if}

{#if addMenu}
  <PopupMenu
    x={addMenu.x}
    y={addMenu.y}
    label={t.terminal.newTab}
    anchor={addButton}
    actions={[
      {
        label: t.terminal.newServerTab(server?.name ?? win.serverID),
        keys: bindings.label('terminal.newTab'),
        run: () => newTab(),
      },
      // One entry per shell on this computer once they are known; the
      // plain entry until then, and when there is only the one.
      ...(localShells.length > 1
        ? localShells.map((sh) => ({
            label: t.terminal.newShellTab(sh.name),
            keys:
              (sh.default ? '' : sh.id) === lastShell
                ? bindings.label('terminal.newLocalTab')
                : undefined,
            run: () => newTab(undefined, true, sh),
          }))
        : [
            {
              label: t.terminal.newLocalTab,
              keys: bindings.label('terminal.newLocalTab'),
              run: () => newTab(undefined, true),
            },
          ]),
    ]}
    onclose={() => (addMenu = null)}
  />
{/if}

<div
  bind:clientWidth={screenW}
  bind:clientHeight={screenH}
  bind:this={screenEl}
  class="screen"
  class:solid={settings.terminalOpaque}
  style:background={schemeFor(settings.terminalScheme)?.background}
>
  {#each tabs as tab (tab.id)}
    <XTerm
      bind:this={() => views[tab.id], (v) => (views[tab.id] = v)}
      active={tab.id === activeId}
      onready={(term) => connect(tab, term)}
      onpick={pick}
      onkeep={keep}
      onexpand={expand}
      onword={(w) => tab.id === activeId && onword(w)}
      {onkey}
    />
    {#if tab.lost && tab.id === activeId}
      <div class="lost glass-dark" role="status">
        <Icon name="warning" size={13} />
        <span>{tab.lost === 'failed' ? t.terminal.startFailed : t.terminal.lostBar}</span>
        <button onclick={() => reopen(tab)}>{t.terminal.reopen}</button>
      </div>
    {:else if !online && !tab.local && tab.id === activeId}
      <!-- A status of its own: it goes the moment the server answers, and it is
           never part of the scrollback. -->
      <div class="lost glass-dark" role="status">
        <span class="dim">{t.terminal.waiting}</span>
      </div>
    {/if}
  {/each}
  {#if suggest}
    <ul
      class="suggest"
      role="listbox"
      aria-label={t.snippets.pickTitle}
      bind:clientWidth={listW}
      bind:clientHeight={listH}
      style:left="{listLeft}px"
      style:top="{listTop}px"
    >
      {#each suggest.items as it, i (it.id)}
        <li
          role="option"
          aria-selected={i === suggest.index}
          class:active={i === suggest.index}
          onpointerdown={(e) => {
            e.preventDefault()
            if (suggest) use(suggest.word, it)
          }}
        >
          <span class="alias">{it.alias ? `${ALIAS_PREFIX}${it.alias}` : ''}</span>
          <span class="what">{it.name}</span>
          <code>{it.command}</code>
        </li>
      {/each}
      <li class="foot" role="presentation">{t.snippets.suggestHint}</li>
    </ul>
  {/if}
  <SessionLimitDialog
    serverID={limited !== null ? win.serverID : null}
    waiting={limited !== null ? { windowId: win.id, tabId: limited } : null}
    onretry={retryLimited}
    onclose={() => (limited = null)}
  />
  {#if multiline}
    {@const m = multiline}
    <Dialog open title={t.snippets.multilineTitle} onclose={() => (multiline = null)}>
      <p class="ml-body">{t.snippets.multilineBody}</p>
      <pre class="ml-text">{m.text}</pre>
      {#snippet footer()}
        <!-- Cancelling is the safe choice, so it has the focus. -->
        <!-- svelte-ignore a11y_autofocus -->
        <button type="button" class="btn" autofocus onclick={() => (multiline = null)}
          >{t.common.cancel}</button
        >
        <button
          type="button"
          class="btn btn-primary"
          onclick={() => {
            multiline = null
            m.type()
          }}>{t.snippets.multilineInsert}</button
        >
      {/snippet}
    </Dialog>
  {/if}
  {#if palette}
    {#await import('./SnippetPalette.svelte') then m}
      {#key palette}
        <m.default
          serverID={snippetServer}
          serverName={activeTab?.local ? t.terminal.localTab : (server?.name ?? win.serverID)}
          mode={palette.mode}
          selection={palette.selection}
          fill={palette.fill}
          oninsert={insert}
          onclose={closePalette}
        />
      {/key}
    {/await}
  {/if}
</div>

<style>
  /* The tabs give way first when the title bar is narrow: they scroll, the status does not shrink. */
  .tabs {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    justify-content: center;
    align-items: center;
    gap: 4px;
    font-size: 12px;
  }

  /* Positioned, so a tab's offsetLeft (the drag's measure) counts from here. */
  .strip {
    position: relative;
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .strip::-webkit-scrollbar {
    display: none;
  }

  .tab {
    position: relative;
    display: flex;
    flex: none;
    align-items: center;
    border-radius: var(--control-radius);
    color: var(--fg-on-dark-muted);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .tab:hover {
    background: var(--tab-hover-dark);
  }

  .tab.active {
    background: var(--tab-active-dark);
    color: var(--fg-on-dark);
  }

  /* Lifted while dragged, above the tabs sliding past it. */
  .tab.dragged {
    z-index: 1;
    background: var(--tab-active-dark);
    box-shadow: 0 2px 8px rgb(0 0 0 / 0.35);
  }

  .runbox {
    position: absolute;
    top: 0;
    right: 84px;
    z-index: 2;
    display: flex;
    align-items: center;
    height: var(--window-titlebar-h);
    max-width: 45%;
  }

  .label {
    border: 0;
    background: none;
    padding: 4px 12px;
    color: inherit;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* Room for the close button on both sides keeps the title centered. */
  .closable .label {
    padding-inline: 20px;
  }

  .close {
    position: absolute;
    left: 5px;
    display: flex;
    border: 0;
    padding: 2px;
    border-radius: 4px;
    background: none;
    color: inherit;
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  .tab:hover .close,
  .close:focus-visible {
    opacity: 1;
  }

  .close:hover,
  .add:hover {
    background: var(--tab-active-dark);
  }

  .add {
    display: flex;
    flex: none;
    border: 0;
    padding: 4px;
    border-radius: var(--control-radius);
    background: none;
    color: var(--fg-on-dark-muted);
  }

  /* Balances the traffic lights, keeping the tabs centered. */
  .spacer {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    width: 52px;
    margin-right: 26px;
  }

  .add:disabled {
    opacity: 0.5;
  }

  .screen {
    position: relative;
    flex: 1;
    min-height: 0;
  }

  /* A solid background (GPU mode, or chosen); fill the margins around it too. */
  .solid {
    background: var(--term-bg-solid);
  }

  /* The list under ";": small, near the cursor, solid so the text behind does not show. */
  .suggest {
    position: absolute;
    z-index: 4;
    width: min(460px, calc(100% - 24px));
    margin: 0;
    padding: 4px;
    list-style: none;
    border-radius: var(--menu-radius);
    background: var(--content-bg);
    box-shadow: var(--glass-shadow);
    color: var(--fg);
    font-size: var(--text-sm);
  }

  .suggest [role='option'] {
    display: flex;
    align-items: baseline;
    gap: 8px;
    padding: 4px 8px;
    border-radius: var(--item-radius);
    cursor: default;
    white-space: nowrap;
  }

  .suggest .active {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .suggest .alias {
    min-width: 64px;
    font-family: var(--font-mono);
    font-weight: 600;
  }

  .suggest .what {
    flex-shrink: 0;
    max-width: 40%;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .suggest code {
    min-width: 0;
    margin-left: auto;
    overflow: hidden;
    text-overflow: ellipsis;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    opacity: 0.7;
  }

  .suggest .foot {
    padding: 4px 8px 2px;
    font-size: var(--text-xxs);
    color: var(--fg-subtle);
  }

  /*
   * Above the terminal's rows: those are positioned with z-index 2, so the
   * rows paint over this bar while its own z-index is auto. Its background
   * is transparent, so the bar showed through the rows and the click went to
   * the terminal: the button looked dead.
   */
  .lost {
    position: absolute;
    z-index: 3;
    left: 50%;
    bottom: 14px;
    translate: -50% 0;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 6px 6px 12px;
    border-radius: var(--control-radius);
    font-size: 12px;
    white-space: nowrap;
  }

  .lost :global(svg) {
    color: var(--term-warn);
  }

  .lost button {
    border: 0;
    padding: 4px 12px;
    border-radius: var(--control-radius);
    background: var(--accent);
    color: var(--fg-on-accent);
    font-weight: 500;
  }

  .lost button:hover {
    filter: brightness(1.08);
  }

  .lost .dim {
    color: var(--fg-subtle);
    padding: 4px 6px;
  }

  .ml-body {
    margin: 0 0 8px;
    font-size: var(--text-sm);
  }

  .ml-text {
    margin: 0;
    max-height: 240px;
    overflow: auto;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--content-bg);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
