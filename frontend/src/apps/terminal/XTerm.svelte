<script lang="ts">
  import '@xterm/xterm/css/xterm.css'

  import { FitAddon } from '@xterm/addon-fit'
  import { WebglAddon } from '@xterm/addon-webgl'
  import { type ITheme, Terminal } from '@xterm/xterm'
  import { untrack } from 'svelte'

  import { copyText, readClipboard } from '../../lib/api/clipboard'
  import { t as i18n } from '../../lib/i18n'
  import { isMac } from '../../lib/shell/platform'
  import { settings } from '../../lib/stores/settings.svelte'
  import PopupMenu from '../../lib/ui/PopupMenu.svelte'
  import { DAVISH_ANSI, schemeFor, schemeTheme } from './schemes'

  interface Props {
    /** Whether this terminal is the visible tab; hidden ones keep their buffer. */
    active: boolean
    onready: (term: Terminal) => void
  }

  let { active, onready }: Props = $props()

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

  // Ctrl+Shift+C/V on Windows and Linux, where plain Ctrl+C must reach the shell.
  // macOS uses ⌘C/⌘V through the native Edit menu. preventDefault matters:
  // WebView2 reads Ctrl+Shift+V as "paste as plain text" and would fire a
  // paste event that xterm handles too, pasting twice.
  function clipboardKeys(e: KeyboardEvent): boolean {
    if (isMac || e.type !== 'keydown' || !e.ctrlKey || !e.shiftKey) return true
    const key = e.key.toLowerCase()
    if ((key === 'c' && term?.hasSelection()) || key === 'v') {
      e.preventDefault()
      if (key === 'c') copy()
      else paste()
      return false
    }
    return true
  }

  function openMenu(e: MouseEvent) {
    if (isMac || !term) return
    e.preventDefault()
    menu = { x: e.clientX, y: e.clientY, selection: term.hasSelection() }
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
    type Internals = {
      _core?: {
        _renderService?: {
          _renderer?: { value?: { _rowFactory?: { handleSelectionChanged?: unknown } } }
        }
      }
    }
    const rows = (t as unknown as Internals)._core?._renderService?._renderer?.value?._rowFactory
    if (typeof rows?.handleSelectionChanged === 'function') rows.handleSelectionChanged = () => {}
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
      macOptionIsMeta: true,
      theme: theme(false),
    })
    const f = new FitAddon()
    t.loadAddon(f)
    t.attachCustomKeyEventHandler(clipboardKeys)
    t.open(host)
    keepCellColors(t)
    paintCursor()
    t.onResize(() => requestAnimationFrame(() => reselect(t)))
    setRenderer(
      t,
      untrack(() => settings.terminalGpu),
    )
    term = t
    fit = f

    // Measure after the bundled font is ready, or cell widths come out wrong.
    void document.fonts.ready.then(() => {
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

    return () => {
      h.removeEventListener('contextmenu', openMenu)
      ro.disconnect()
      t.dispose()
      term = undefined
      fit = undefined
      webgl = undefined
    }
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
</script>

<div dir="ltr" class="host" class:hidden={!active} bind:this={host}></div>

{#if menu}
  <PopupMenu
    x={menu.x}
    y={menu.y}
    label={i18n.terminal.menu}
    actions={[
      { label: i18n.terminal.copy, disabled: !menu.selection, run: copy },
      { label: i18n.terminal.paste, run: paste },
      null,
      { label: i18n.terminal.selectAll, run: () => term?.selectAll() },
    ]}
    onclose={() => {
      menu = null
      term?.focus()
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
