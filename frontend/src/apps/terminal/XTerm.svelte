<script lang="ts">
  import '@xterm/xterm/css/xterm.css'

  import { FitAddon } from '@xterm/addon-fit'
  import { WebglAddon } from '@xterm/addon-webgl'
  import { type ITheme, Terminal } from '@xterm/xterm'
  import { untrack } from 'svelte'

  import { copyText, readClipboard } from '../../lib/api/clipboard'
  import { t as i18n } from '../../lib/i18n'
  import { bindings } from '../../lib/keys/bindings.svelte'
  import { attachCommands, resolve } from '../../lib/keys/handlers.svelte'
  import { isMac } from '../../lib/shell/platform'
  import { settings } from '../../lib/stores/settings.svelte'
  import PopupMenu from '../../lib/ui/PopupMenu.svelte'
  import { TypedTail } from './abbrev'
  import { brailleMask, cellSize, drawBraille, patternOf, wholeCell } from './braille'
  import { shellKeys } from './keyGate'
  import { separatorMask, splitSeparators } from './powerline'
  import { DAVISH_ANSI, schemeFor, schemeTheme } from './schemes'

  interface Props {
    /** Whether this terminal is the visible tab; hidden ones keep their buffer. */
    active: boolean
    onready: (term: Terminal) => void
    /** Opens the saved-command picker, from the right-click menu. */
    onpick?: () => void
    /** Saves the selected text (maybe '') as a command, from the right-click menu. */
    onkeep?: (selection: string) => void
    /**
     * Tab after word, the text typed just before the cursor; true when it
     * expanded a short name, so the key stops here.
     */
    onexpand?: (word: string) => boolean
    /** The word before the cursor after each key ('' in a full-screen program), and when the cursor moves. */
    onword?: (word: string) => void
    /** Sees each key first; true keeps it from the shell (the list under ";" uses it). */
    onkey?: (e: KeyboardEvent) => boolean
  }

  let { active, onready, onpick, onkeep, onexpand, onword, onkey }: Props = $props()

  // What was typed at the cursor since the last key Davish cannot follow (abbrev.ts).
  const typed = new TypedTail()

  const LINE_HEIGHT = 1.35

  let host = $state<HTMLDivElement>()
  let term: Terminal | undefined
  let fit: FitAddon | undefined
  let webgl: WebglAddon | undefined
  /** The right-click menu, outside macOS. */
  let menu = $state<{ x: number; y: number; selection: boolean } | null>(null)

  function token(name: string): string {
    return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  }

  // Read without tracking: callers that must not rerun when the scheme changes
  // (the effect that builds the terminal) call this too; its own effect follows it.
  function theme(solid: boolean): ITheme {
    const scheme = schemeFor(untrack(() => settings.terminalScheme))
    if (scheme) return schemeTheme(scheme, solid)
    return {
      background: solid ? token('--term-bg-solid') : '#00000000',
      foreground: token('--fg-on-dark'),
      cursor: token('--fg-on-dark'),
      cursorAccent: token('--app-terminal'),
      selectionBackground: token('--term-selection'),
      scrollbarSliderBackground: token('--term-scrollbar'),
      scrollbarSliderHoverBackground: token('--term-scrollbar-hover'),
      scrollbarSliderActiveBackground: token('--term-scrollbar-hover'),
      ...DAVISH_ANSI,
      green: token('--term-user'),
      brightGreen: token('--term-user'),
      blue: token('--term-path'),
      brightBlue: token('--term-path'),
      yellow: token('--term-warn'),
      brightYellow: token('--term-warn'),
    }
  }

  /** The bar cursor is drawn by CSS, so it takes the scheme's cursor color from here. */
  function paintCursor(id = untrack(() => settings.terminalScheme)) {
    const color = schemeFor(id)?.cursor ?? token('--fg-on-dark')
    host?.style.setProperty('--cursor-color', color)
  }

  function copy() {
    if (term?.hasSelection()) void copyText(term.getSelection())
  }

  function paste() {
    void readClipboard().then((text) => {
      if (text) term?.paste(text)
    })
  }

  // On a phone a vertical swipe scrolls the history. xterm does it itself on
  // its normal screen; on the alternate one (tmux, less, vim) it does not,
  // so the swipe becomes wheel steps, which xterm passes on as the mouse
  // wheel to a program that asked for the mouse (Davish's tmux has it on).
  $effect(() => {
    if (import.meta.env.MODE !== 'mobile' || !host) return
    const el = host
    const STEP_PX = 24
    let lastY: number | null = null
    const start = (e: TouchEvent) => {
      lastY = e.touches.length === 1 ? (e.touches[0]?.clientY ?? null) : null
    }
    const move = (e: TouchEvent) => {
      if (lastY === null || term?.buffer.active.type !== 'alternate') return
      const y = e.touches[0]?.clientY
      if (y === undefined) return
      e.preventDefault()
      const target = term.element
      while (target && Math.abs(y - lastY) >= STEP_PX) {
        const down = y < lastY
        lastY += down ? -STEP_PX : STEP_PX
        target.dispatchEvent(
          new WheelEvent('wheel', {
            deltaY: down ? STEP_PX : -STEP_PX,
            deltaMode: 0,
            bubbles: true,
            cancelable: true,
          }),
        )
      }
    }
    const end = () => (lastY = null)
    el.addEventListener('touchstart', start, { passive: true })
    el.addEventListener('touchmove', move, { passive: false })
    el.addEventListener('touchend', end)
    return () => {
      el.removeEventListener('touchstart', start)
      el.removeEventListener('touchmove', move)
      el.removeEventListener('touchend', end)
    }
  })

  // The phone's paste key (mobile/keys.ts) hands the text up from xterm's
  // input; term.paste keeps bracketed paste, where a synthetic paste event
  // would not reach xterm on iOS's WebKit.
  $effect(() => {
    if (import.meta.env.MODE !== 'mobile' || !host) return
    const el = host
    const onPaste = (e: Event) => {
      const text = (e as CustomEvent<string>).detail
      if (text) term?.paste(text)
    }
    el.addEventListener('mobilepaste', onPaste)
    return () => el.removeEventListener('mobilepaste', onPaste)
  })

  // A key bound to a command (New tab, Copy, the saved-command picker) never
  // reaches the shell: it bubbles on to Desktop, which runs the command.
  const forShell = shellKeys((e) => resolve(e) !== null)

  /** What xterm asks about each key event; false keeps it from the shell. */
  function keyEvent(e: KeyboardEvent): boolean {
    if (!forShell(e)) return false
    if (e.type !== 'keydown') return true
    if (onkey?.(e)) {
      e.preventDefault()
      return false
    }
    return !(e.key === 'Tab' && expand(e))
  }

  /**
   * A short name before Tab. Never inside a full-screen program
   * (vim, less: the alternate screen), whose Tab is its own.
   */
  function expand(e: KeyboardEvent): boolean {
    if (!onexpand || !term || e.shiftKey || e.ctrlKey || e.altKey || e.metaKey) return false
    if (term.buffer.active.type !== 'normal') return false
    const word = typed.word()
    if (!word || !onexpand(word)) return false
    e.preventDefault()
    return true
  }

  function openMenu(e: MouseEvent) {
    if (isMac || !term) return
    // With the setting on (the default), a plain right click acts: it copies the
    // selection, or pastes when nothing is selected, as mintty and PuTTY do. The
    // menu stays on Ctrl or Alt, and opens as before where a program reads the
    // mouse itself (tmux, vim, mc): there the right click is the program's.
    const appReadsMouse = term.modes.mouseTrackingMode !== 'none'
    if (!e.ctrlKey && !e.altKey && settings.terminalRightClickActs && !appReadsMouse) {
      e.preventDefault()
      if (term.hasSelection()) {
        copy()
        // The selection was the sign that it copied and the guard against copying
        // the same text twice: drop it, as terminals that copy on right click do.
        term.clearSelection()
      } else {
        paste()
      }
      return
    }
    e.preventDefault()
    menu = { x: e.clientX, y: e.clientY, selection: term.hasSelection() }
  }

  /**
   * A program that reads the mouse (tmux or screen with the mouse on, vim,
   * htop, mc) takes plain drags. Off macOS, Shift-drag still selects text. On
   * macOS xterm's way is Option-drag, but only with macOptionClickForcesSelection,
   * which also takes away Option-drag's block selection in a plain shell. So it
   * is set on each press, before xterm sees it: on while a program has the
   * mouse. Without it nothing could be selected there, so nothing copied (#414).
   */
  function forceSelection() {
    if (term) term.options.macOptionClickForcesSelection = term.modes.mouseTrackingMode !== 'none'
  }

  /**
   * The cursor fills the whole row, which lineHeight makes taller than the
   * text. Keep the row height but paint only the glyph's own height (see CSS).
   * Only the DOM renderer has these rows; WebGL paints the full-height cursor.
   */
  function fitCursor(t: Terminal) {
    const row = t.element?.querySelector<HTMLElement>('.xterm-rows > div')
    if (!row || !host) return
    const glyph = row.offsetHeight / LINE_HEIGHT
    host.style.setProperty('--cursor-h', `${glyph}px`)
    host.style.setProperty('--cursor-inset', `${(row.offsetHeight - glyph) / 2}px`)
  }

  /**
   * xterm's DOM renderer paints each selected cell with the selection colour in
   * place of its own background, so coloured segments (a powerline prompt)
   * lose their colour. It also draws the selection as a layer of its own, which
   * the CSS puts under the rows: without the per-cell paint, the selection shows
   * on plain cells and coloured ones keep their colours. This reaches into
   * xterm 6 internals; if they move, xterm paints the selection as before.
   */
  function keepCellColors(t: Terminal) {
    const rows = rowFactory(t)
    if (typeof rows?.handleSelectionChanged === 'function') rows.handleSelectionChanged = () => {}
  }

  /**
   * Two changes to the rows the DOM renderer builds, reaching into xterm 6
   * internals like keepCellColors; if they move, rows show as before.
   * - Powerline separators come from the font, as tall as the text, while the
   *   coloured cells beside them fill the row that lineHeight makes taller.
   *   Each separator gets a span of its own that paints the full-height shape
   *   in the cell's text colour (powerline.ts, CSS).
   * - A glyph wider than its cell (a Nerd Font icon) gets a negative
   *   letter-spacing that keeps the line on the grid, but it still reaches
   *   into the next cell, whose background is painted after it and hides that
   *   part (#412). Its span is lifted over the cells after it (CSS), as WebGL
   *   draws every glyph over the backgrounds.
   */
  function fixRows(t: Terminal) {
    const rows = rowFactory(t)
    const create = rows?.createRow
    // An own createRow is this wrapper, from an earlier call.
    if (!rows || typeof create !== 'function' || Object.hasOwn(rows, 'createRow')) return
    rows.createRow = (...args) => {
      const built = create.apply(rows, args)
      const spans: HTMLSpanElement[] = []
      for (const span of built) {
        // More than half a pixel: the row's own spacing evens out rounding.
        if (parseFloat(span.style.letterSpacing) < -0.5) span.classList.add('spill')
        const pieces = braillePieces(span, t)
        if (pieces) {
          spans.push(...pieces)
          continue
        }
        const parts = splitSeparators(span.textContent ?? '')
        if (parts) span.replaceChildren(...parts.map((part) => separator(span, part)))
        spans.push(span)
      }
      return spans
    }
  }

  const BRAILLE = /[\u2800-\u28ff]/

  /**
   * A row span cut into copies of itself, a braille character in a span of its
   * own (CSS paints its dots: braille.ts), the rest as it was. null when the
   * span has no braille.
   */
  function braillePieces(span: HTMLSpanElement, t: Terminal): HTMLSpanElement[] | null {
    const text = span.textContent ?? ''
    if (!BRAILLE.test(text)) return null
    const cell = cellSize(t)
    if (!cell) return null
    const pieces: HTMLSpanElement[] = []
    const copy = (content: string): HTMLSpanElement => {
      const piece = span.cloneNode(false) as HTMLSpanElement
      const parts = splitSeparators(content)
      piece.textContent = content
      if (parts) piece.replaceChildren(...parts.map((part) => separator(span, part)))
      return piece
    }
    let run = ''
    for (const c of text) {
      const pattern = patternOf(c)
      if (pattern === null) {
        run += c
        continue
      }
      if (run) pieces.push(copy(run))
      run = ''
      const piece = copy(c)
      piece.classList.add('braille')
      piece.style.setProperty('--dots', brailleMask(pattern, cell.width, cell.height))
      pieces.push(piece)
    }
    if (run) pieces.push(copy(run))
    return pieces
  }

  function separator(span: HTMLSpanElement, part: string): Node | string {
    const mask = separatorMask(part)
    if (!mask) return part
    const s = span.ownerDocument.createElement('span')
    s.className = 'pl'
    s.style.setProperty('--pl', mask)
    s.textContent = part
    return s
  }

  /** The DOM renderer's row builder (xterm 6 internals); undefined under WebGL. */
  function rowFactory(t: Terminal) {
    type Rows = {
      handleSelectionChanged?: unknown
      createRow?: (...args: unknown[]) => HTMLSpanElement[]
    }
    type Internals = {
      _core?: { _renderService?: { _renderer?: { value?: { _rowFactory?: Rows } } } }
    }
    return (t as unknown as Internals)._core?._renderService?._renderer?.value?._rowFactory
  }

  /** The selection layer is not redrawn on resize, so the selection is made again. */
  function reselect(t: Terminal) {
    const p = t.getSelectionPosition()
    if (!p) return
    t.select(p.start.x, p.start.y, (p.end.y - p.start.y) * t.cols + p.end.x - p.start.x)
  }

  /**
   * The DOM renderer draws on the transparent glass. WebGL (Settings → GPU)
   * bakes each cell's background into its glyph atlas, which misplaces any
   * coloured cell (selection, vim's status line, powerline prompts) on a
   * transparent terminal, so it draws on a solid background instead. Without
   * WebGL2, or once the context is lost, the terminal goes back to the DOM.
   */
  function setRenderer(t: Terminal, gpu: boolean) {
    if (gpu === Boolean(webgl)) return
    if (gpu) {
      try {
        // Keep the drawing buffer: WebKit can show the canvas a frame late
        // otherwise, so the last key or the screen a program left on exit
        // only appears with the next event (#175).
        const w = new WebglAddon(true)
        w.onContextLoss(() => setRenderer(t, false))
        t.options.allowTransparency = false
        t.options.theme = theme(true)
        t.loadAddon(w)
        webgl = w
        drawBraille(t)
        return
      } catch {
        // No WebGL2: stay on the DOM renderer below.
      }
    }
    webgl?.dispose()
    webgl = undefined
    t.options.allowTransparency = true
    t.options.theme = theme(false)
    keepCellColors(t)
    fixRows(t)
    fitCursor(t)
  }

  $effect(() => {
    if (!host) return
    const t = new Terminal({
      allowTransparency: true,
      // A steady bar by default, as in macOS Terminal; the same shape whether
      // the terminal has focus or not. Settings can change both.
      cursorBlink: untrack(() => settings.terminalBlink),
      cursorStyle: untrack(() => settings.terminalCursor),
      cursorWidth: 2,
      cursorInactiveStyle: untrack(() => settings.terminalCursor),
      fontFamily: untrack(() => settings.terminalFontFamily),
      // Read once here; the effect below applies later changes in place.
      fontSize: untrack(() => settings.terminalFontSize),
      lineHeight: LINE_HEIGHT,
      scrollback: untrack(() => settings.terminalScrollback),
      macOptionIsMeta: untrack(() => settings.terminalOptionMeta),
      theme: theme(false),
    })
    const f = new FitAddon()
    t.loadAddon(f)
    t.attachCustomKeyEventHandler(keyEvent)
    const tell = () => onword?.(t.buffer.active.type === 'normal' ? typed.word() : '')
    t.onData((data) => {
      typed.feed(data)
      tell()
    })
    // The echo moves the cursor a moment after the key: the list follows it.
    t.onCursorMove(tell)
    t.open(host)
    wholeCell(t)
    keepCellColors(t)
    fixRows(t)
    paintCursor()
    t.onResize(() => requestAnimationFrame(() => reselect(t)))
    setRenderer(
      t,
      untrack(() => settings.terminalGpu),
    )
    term = t
    fit = f

    // Measure after the bundled fonts are ready, or cell widths come out wrong.
    // The Symbols font loads only when one of its characters is first drawn
    // (fonts.css), and the DOM renderer keeps the width it measured with the
    // fallback until then: an icon would push the rest of its line off the
    // grid (#412). Load it before the shell writes anything.
    const symbols = document.fonts.load("12px 'Symbols Nerd Font Mono'", '\uf07b').catch(() => [])
    void Promise.all([document.fonts.ready, symbols]).then(() => {
      if (term !== t) return
      f.fit()
      fitCursor(t)
      onready(t)
    })

    const ro = new ResizeObserver(() => {
      if (host?.offsetParent) f.fit()
    })
    ro.observe(host)
    const h = host
    h.addEventListener('contextmenu', openMenu)
    // Capture: the host is around xterm's element, so this runs before xterm's own handlers.
    if (isMac) h.addEventListener('mousedown', forceSelection, true)

    return () => {
      h.removeEventListener('contextmenu', openMenu)
      h.removeEventListener('mousedown', forceSelection, true)
      ro.disconnect()
      t.dispose()
      term = undefined
      fit = undefined
      webgl = undefined
    }
  })

  // Copy and paste keys on Windows and Linux (Ctrl+Shift+C/V by default),
  // where plain Ctrl+C must reach the shell; macOS uses ⌘C/⌘V through the
  // native Edit menu. They act on this view in any window: the Terminal and
  // the run output in All servers. With nothing selected, the copy key goes
  // to the shell. Desktop prevents the default of a key it runs, which
  // matters: WebView2 reads Ctrl+Shift+V as "paste as plain text" and would
  // fire a paste event that xterm handles too, pasting twice.
  $effect(() => {
    if (!host) return
    return attachCommands(host, {
      'terminal.copy': { run: copy, when: () => !!term?.hasSelection() },
      'terminal.paste': paste,
    })
  })

  $effect(() => {
    const gpu = settings.terminalGpu
    if (term) setRenderer(term, gpu)
  })

  $effect(() => {
    const id = settings.terminalScheme
    if (!term) return
    term.options.theme = theme(Boolean(webgl))
    paintCursor(id)
  })

  $effect(() => {
    const lines = settings.terminalScrollback
    if (term && term.options.scrollback !== lines) term.options.scrollback = lines
  })

  $effect(() => {
    const meta = settings.terminalOptionMeta
    if (term) term.options.macOptionIsMeta = meta
  })

  $effect(() => {
    const shape = settings.terminalCursor
    const blink = settings.terminalBlink
    if (!term) return
    term.options.cursorStyle = shape
    term.options.cursorInactiveStyle = shape
    term.options.cursorBlink = blink
  })

  $effect(() => {
    const family = settings.terminalFontFamily
    if (!term || term.options.fontFamily === family) return
    term.options.fontFamily = family
    fit?.fit()
    fitCursor(term)
  })

  $effect(() => {
    const size = settings.terminalFontSize
    if (!term || term.options.fontSize === size) return
    term.options.fontSize = size
    fit?.fit()
    fitCursor(term)
  })

  $effect(() => {
    if (active && term) {
      fit?.fit()
      term.focus()
    }
  })

  /** Focuses the terminal so typing goes to it. */
  export function focus() {
    term?.focus()
  }

  /** The selected text, '' when nothing is selected. */
  export function selection(): string {
    return term?.hasSelection() ? term.getSelection() : ''
  }

  /**
   * Where the cell n columns left of the cursor is, in pixels from the
   * terminal's box (.screen in TerminalApp): its left, its bottom, its height.
   */
  export function cursorAt(n = 0): { x: number; y: number; h: number } | null {
    const screen = term?.element?.querySelector<HTMLElement>('.xterm-screen')
    const box = host?.offsetParent
    if (!term || !screen || !box) return null
    const r = screen.getBoundingClientRect()
    const b = box.getBoundingClientRect()
    const w = r.width / term.cols
    const h = r.height / term.rows
    const col = Math.max(0, term.buffer.active.cursorX - n)
    const y = r.top - b.top + (term.buffer.active.cursorY + 1) * h
    return { x: r.left - b.left + col * w, y, h }
  }

  /** Erases the n characters typed just before the cursor, as Backspace would. */
  export function erase(n: number) {
    if (n > 0) term?.input('\x7f'.repeat(n))
  }

  /**
   * Types text at the prompt as a paste: a shell with bracketed paste (bash
   * 5.1+, zsh) then holds even a multi-line command until Enter.
   */
  export function type(text: string) {
    term?.paste(text)
    term?.focus()
  }
</script>

<div dir="ltr" class="host" class:hidden={!active} bind:this={host}></div>

{#if menu}
  <PopupMenu
    x={menu.x}
    y={menu.y}
    label={i18n.terminal.menu}
    actions={[
      {
        label: i18n.terminal.copy,
        keys: bindings.label('terminal.copy'),
        disabled: !menu.selection,
        run: copy,
      },
      { label: i18n.terminal.paste, keys: bindings.label('terminal.paste'), run: paste },
      null,
      { label: i18n.terminal.selectAll, run: () => term?.selectAll() },
      ...(onpick && onkeep
        ? [
            null,
            {
              label: i18n.snippets.pickMenu,
              keys: bindings.label('terminal.insertSnippet'),
              run: onpick,
            },
            {
              label: i18n.snippets.keepMenu,
              keys: bindings.label('terminal.saveSnippet'),
              run: () => onkeep(selection()),
            },
          ]
        : []),
    ]}
    onclose={() => {
      menu = null
      // The picker takes the focus when an item opened it.
      requestAnimationFrame(() => {
        if (!document.querySelector('.snippet-palette')) term?.focus()
      })
    }}
  />
{/if}

<style>
  .host {
    position: absolute;
    inset: 10px 6px 6px 16px;
  }

  .hidden {
    visibility: hidden;
  }

  .host :global(.xterm) {
    height: 100%;
  }

  .host :global(.xterm-rows .xterm-cursor.xterm-cursor-block) {
    line-height: var(--cursor-h);
    padding-block: var(--cursor-inset);
    background-clip: content-box;
  }

  /* The same for the bar: xterm draws it as an inset shadow as tall as the row. */
  .host :global(.xterm-rows .xterm-cursor.xterm-cursor-bar) {
    box-shadow: none !important;
    background: linear-gradient(
        var(--cursor-color, var(--fg-on-dark)),
        var(--cursor-color, var(--fg-on-dark))
      )
      no-repeat left center / 2px var(--cursor-h);
  }

  /*
   * A glyph wider than its cell, from fixRows: painted after the cells that
   * follow, so their backgrounds no longer hide the part that reaches into them.
   */
  .host :global(.xterm-rows .spill) {
    position: relative;
  }

  /*
   * A braille character from braillePieces: the font's glyph is made invisible
   * and ::before paints the dots over the cell in the text's own colour.
   */
  .host :global(.xterm-rows .braille) {
    position: relative;
    -webkit-text-fill-color: transparent;
  }

  .host :global(.xterm-rows .braille)::before {
    content: '';
    position: absolute;
    inset: 0;
    background: currentColor;
    -webkit-mask: var(--dots) 0 0 / 100% 100% no-repeat;
    mask: var(--dots) 0 0 / 100% 100% no-repeat;
  }

  /*
   * A powerline separator from fixRows: the cell's text colour, cut to
   * the separator's shape and stretched over the full row. The font's glyph
   * inside is the same colour, so only the shape shows.
   */
  .host :global(.xterm-rows .pl) {
    background: currentColor;
    -webkit-mask: var(--pl) 0 0 / 100% 100% no-repeat;
    mask: var(--pl) 0 0 / 100% 100% no-repeat;
  }

  /* The selection layer goes under the rows: cells with a background of their own stay on top. */
  .host :global(.xterm-screen .xterm-rows) {
    position: relative;
    z-index: 2;
  }

  /*
   * xterm 6 scrolls with its own scrollbar, yet the viewport keeps
   * overflow-y: scroll. When macOS always shows scroll bars (a mouse is
   * attached), WebKit paints an empty light track there; hide it.
   */
  .host :global(.xterm-viewport) {
    background: transparent !important;
    scrollbar-width: none;
  }

  .host :global(.xterm-viewport::-webkit-scrollbar) {
    display: none;
  }

  /* A thin macOS-style overlay slider in place of xterm's 14px VS Code bar. */
  .host :global(.xterm-scrollable-element > .scrollbar.vertical > .slider) {
    left: 6px !important;
    width: 6px !important;
    border-radius: 3px;
  }
</style>
