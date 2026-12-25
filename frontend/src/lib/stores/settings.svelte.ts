import {
  type Knobs,
  knobsFor,
  isNamedPreset,
  migratePerf,
  type NamedPreset,
  type PerfPreset,
  PRESET_KNOBS,
  presetMatching,
  type StoredPerf,
} from '../perf'
import { isLinux } from '../shell/platform'
import { DEFAULT_STATS, STAT_IDS, type StatId } from '../shell/statIds'
import {
  allMascots,
  DEFAULT_MASCOTS,
  isMascotChoice,
  MASCOT_STATS,
  type MascotChoice,
  type MascotChoices,
  type MascotStat,
} from '../mascot/mood'
import { initPersist, load, save } from './persist'

export const WALLPAPER_ACCENTS = [
  '#8fb2ff',
  '#c3a6ff',
  '#9fe0c8',
  '#ffb38a',
  '#ffa3c7',
  '#ffd97a',
  '#8fd8f0',
  '#c4c9d4',
] as const

/** A wallpaper color: one of the swatches or any color picked, as #rrggbb. */
const HEX_COLOR = /^#[0-9a-f]{6}$/i

export const TERMINAL_FONT = { min: 10, max: 20, step: 0.5, default: 12.5 } as const

/** Keeps a terminal font size in range and on the step grid; junk falls back to the default. */
export function clampFontSize(size: number): number {
  if (!Number.isFinite(size)) return TERMINAL_FONT.default
  const snapped = Math.round(size / TERMINAL_FONT.step) * TERMINAL_FONT.step
  return Math.min(TERMINAL_FONT.max, Math.max(TERMINAL_FONT.min, snapped))
}

/** How many lines a Terminal tab keeps to scroll back through, fewest first. */
export const TERMINAL_SCROLLBACK = [1000, 5000, 20000] as const
export type TerminalScrollback = (typeof TERMINAL_SCROLLBACK)[number]
const DEFAULT_SCROLLBACK: TerminalScrollback = 5000

/** One of the choices; anything else (junk from storage) is the default. */
export function clampScrollback(lines: unknown): TerminalScrollback {
  return TERMINAL_SCROLLBACK.find((n) => n === lines) ?? DEFAULT_SCROLLBACK
}

/** The color schemes of Terminal; their colors are in apps/terminal/schemes.ts. */
export const TERMINAL_SCHEMES = ['davish', 'phosphor', 'solarized', 'dracula'] as const
export type TerminalScheme = (typeof TERMINAL_SCHEMES)[number]

export function clampScheme(id: unknown): TerminalScheme {
  return TERMINAL_SCHEMES.find((s) => s === id) ?? 'davish'
}

/**
 * How a window follows the pointer while it is dragged. Live moves the whole
 * window. Simple does too, but paints the light look (no blur, a short shadow,
 * opaque fills) only until it is let go. Outline moves just an outline and puts
 * the window there on release, for machines that paint the window on the CPU.
 */
export const WINDOW_DRAGS = ['live', 'simple', 'outline'] as const
export type WindowDrag = (typeof WINDOW_DRAGS)[number]

export function clampDrag(mode: unknown): WindowDrag {
  return WINDOW_DRAGS.find((m) => m === mode) ?? 'live'
}

/** The shapes of the terminal cursor. */
export const TERMINAL_CURSORS = ['bar', 'block', 'underline'] as const
export type TerminalCursor = (typeof TERMINAL_CURSORS)[number]

export function clampCursor(shape: unknown): TerminalCursor {
  return TERMINAL_CURSORS.find((c) => c === shape) ?? 'bar'
}

/**
 * A font family name as typed, reduced to what a family name is made of
 * (letters, digits, space, dot, hyphen, underscore) so it can sit inside
 * quotes in a CSS font stack; anything else (a stray quote, a comma) is
 * dropped. Empty means "the monospace font of the whole app".
 */
export function cleanFontName(name: unknown): string {
  if (typeof name !== 'string') return ''
  return name
    .replace(/[^\p{L}\p{N} ._-]/gu, '')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, 60)
}

export const EDITOR_FONT = { min: 10, max: 22, step: 0.5, default: 12.5 } as const

/** Keeps an editor font size in range and on the step grid; junk falls back to the default. */
export function clampEditorFontSize(size: unknown): number {
  if (typeof size !== 'number' || !Number.isFinite(size)) return EDITOR_FONT.default
  const snapped = Math.round(size / EDITOR_FONT.step) * EDITOR_FONT.step
  return Math.min(EDITOR_FONT.max, Math.max(EDITOR_FONT.min, snapped))
}

/** What the Tab key and auto-indent put in: two spaces, four spaces or a tab character. */
export const EDITOR_INDENTS = ['2', '4', 'tab'] as const
export type EditorIndent = (typeof EDITOR_INDENTS)[number]

export function clampIndent(indent: unknown): EditorIndent {
  return EDITOR_INDENTS.find((i) => i === indent) ?? '2'
}

/** The monospace font of Terminal, Editor and Logs. */
export type MonoFont = 'jetbrains' | 'system'

export const MONO_FAMILIES: Record<MonoFont, string> = {
  // Bundled with the app; the Nerd Font symbols back the Davish prompt.
  jetbrains:
    "'JetBrains Mono Variable', 'JetBrains Mono', 'Symbols Nerd Font Mono', ui-monospace, monospace",
  system:
    "ui-monospace, 'SF Mono', Menlo, Consolas, 'Cascadia Mono', 'DejaVu Sans Mono', 'Symbols Nerd Font Mono', monospace",
}

/** The color scheme: follow the OS, or always light or dark. */
export type Theme = 'system' | 'light' | 'dark'

export const THEMES: readonly Theme[] = ['system', 'light', 'dark']

/** The scheme to draw: theme, with 'system' read from the OS. */
export function resolveTheme(theme: Theme, systemDark: boolean): 'light' | 'dark' {
  if (theme === 'system') return systemDark ? 'dark' : 'light'
  return theme
}

/** When RAM and disk readings notify (internal/sysmon.Thresholds). */
export const ALERTS = {
  pct: { min: 50, max: 99, step: 5 },
  /** Seconds a reading must stay over before it notifies. */
  holds: [0, 60, 300, 900] as const,
  defaults: { mem: 90, disk: 85, hold: 60 },
} as const

/** The screen edges the Dock can sit on; bottom is the default. */
export const DOCK_POSITIONS = ['bottom', 'left', 'right', 'top'] as const
export type DockPosition = (typeof DOCK_POSITIONS)[number]

/**
 * What Davish does when it opens (#273, #281): show All servers, open the
 * last server and connect to it, or open it without connecting.
 */
export const STARTUP_VIEWS = ['all', 'last', 'none'] as const
export type StartupView = (typeof STARTUP_VIEWS)[number]

/**
 * The first value of the setting. People who already have servers keep what
 * Davish always did; a new install opens on All servers.
 */
export function defaultStartup(hasServers: boolean): StartupView {
  return hasServers ? 'last' : 'all'
}

/** The Dock's tile size, in px at rest. */
export const DOCK_SIZES = { small: 44, medium: 56, large: 68 } as const

export type DockSize = keyof typeof DOCK_SIZES

/** Which files the Editor backs up before saving over them. */
export type BackupMode = 'etc' | 'always' | 'never'

/** How much a chosen wallpaper picture is darkened so icons and text stay readable, in percent. */
export const WALLPAPER_DIM = { min: 0, max: 70, step: 10, default: 0 } as const

/** A dim level kept in range; junk is none. */
export function clampDim(v: unknown): number {
  if (typeof v !== 'number' || !Number.isFinite(v)) return WALLPAPER_DIM.default
  return Math.min(WALLPAPER_DIM.max, Math.max(WALLPAPER_DIM.min, Math.round(v)))
}

/** A percent threshold kept in range; junk falls back to fallback. */
export function clampPct(v: number, fallback: number): number {
  if (!Number.isFinite(v)) return fallback
  return Math.min(ALERTS.pct.max, Math.max(ALERTS.pct.min, Math.round(v)))
}

interface SettingsData extends StoredPerf {
  theme: Theme
  reduceGlass: boolean
  reduceMotion: boolean
  wallpaperAccent: string
  wallpaperDim: number
  terminalFontSize: number
  terminalGpu: boolean
  terminalSolid: boolean
  terminalScheme: TerminalScheme
  terminalCursor: TerminalCursor
  windowDrag: WindowDrag
  outlineFill: boolean
  terminalBlink: boolean
  terminalFont: string
  terminalScrollback: TerminalScrollback
  terminalPrompt: boolean
  terminalAbbrev: boolean
  terminalRightClickActs: boolean
  terminalOptionMeta: boolean
  monoFont: MonoFont
  systemMonoFont: string
  dockSize: DockSize
  dockAutohide: boolean
  dockPosition: DockPosition
  dockTransparent: boolean
  /** The server column on the left: off until someone asks for it. */
  serverRail: boolean
  /** The edge the server rail's tab sits on; '' follows the Dock (right when the Dock is on the left). */
  serverRailSide: '' | 'left' | 'right'
  /** Where the tab sits along its edge: 0 at the top, 1 at the bottom; below 0 until dragged. */
  serverRailY: number
  dockServerTile: boolean
  /** Where the Assistant finds claude, when not where it looks by itself. */
  assistantCli: string
  /** The Assistant's note on where data goes has been read. */
  assistantNoticeSeen: boolean
  /** Null until the first launch of a build that has the setting. */
  startup: StartupView | null
  menubarStats: StatId[]
  /** The order of every reading in the bar, shown or not. */
  menubarOrder?: StatId[]
  /** The character that stands for each load in the menu bar; 'off' keeps that ring. */
  menubarMascots: MascotChoices
  alertMem: number
  alertDisk: number
  alertHold: number
  editorBackup: BackupMode
  editorFontSize: number
  editorWrap: boolean
  editorLineNumbers: boolean
  editorWhitespace: boolean
  editorIndent: EditorIndent
  filesShowHidden: boolean
  filesFolderSizes: boolean
  filesDetails: boolean
  filesDetailsWidth: number
  lockAfter: number
  sudoForgetAfter: number
  /** Whether Davish asks for a sudo password at all (#284); off, it only uses root or sudo without one. */
  sudoPrompt: boolean
  autoUpdate: boolean
  /** Git shows authors' pictures from GitHub and Gravatar; off, initials only. */
  gitAvatars: boolean
  /** The davish.app account (sign-in and sync, beta) is turned on on this
   * computer. Off by default (spec 8.6): nothing of sync runs until then. */
  syncBeta: boolean
}

/** The choices for forgetting an unused sudo password, in minutes; 0 is never. */
export const SUDO_FORGET_AFTER = [5, 15, 60, 0]

/** The details pane of Files: how narrow and wide it may be dragged. */
export const DETAILS_WIDTH = { min: 200, max: 420, default: 248 }

export function clampDetailsWidth(v: unknown): number {
  if (typeof v !== 'number' || !Number.isFinite(v)) return DETAILS_WIDTH.default
  return Math.round(Math.min(DETAILS_WIDTH.max, Math.max(DETAILS_WIDTH.min, v)))
}

const defaults: SettingsData = {
  theme: 'system',
  reduceGlass: false,
  reduceMotion: false,
  wallpaperAccent: WALLPAPER_ACCENTS[0],
  wallpaperDim: WALLPAPER_DIM.default,
  terminalFontSize: TERMINAL_FONT.default,
  terminalGpu: false,
  terminalSolid: false,
  terminalScheme: 'davish',
  terminalCursor: 'bar',
  windowDrag: 'live',
  outlineFill: true,
  terminalBlink: false,
  terminalFont: '',
  terminalScrollback: DEFAULT_SCROLLBACK,
  terminalPrompt: true,
  terminalAbbrev: true,
  // Windows terminals copy and paste with the right button; on Linux the menu
  // opens, as most terminals there do.
  terminalRightClickActs: !isLinux,
  terminalOptionMeta: false,
  monoFont: 'jetbrains',
  systemMonoFont: '',
  dockSize: 'medium',
  dockAutohide: false,
  dockPosition: 'bottom',
  dockTransparent: false,
  serverRail: false,
  serverRailSide: '',
  serverRailY: -1,
  dockServerTile: true,
  assistantCli: '',
  assistantNoticeSeen: false,
  startup: null,
  menubarStats: [...DEFAULT_STATS],
  menubarMascots: { ...DEFAULT_MASCOTS },
  alertMem: ALERTS.defaults.mem,
  alertDisk: ALERTS.defaults.disk,
  alertHold: ALERTS.defaults.hold,
  editorBackup: 'etc',
  editorFontSize: EDITOR_FONT.default,
  editorWrap: false,
  editorLineNumbers: true,
  editorWhitespace: false,
  editorIndent: '2',
  filesShowHidden: true,
  filesFolderSizes: false,
  filesDetails: false,
  filesDetailsWidth: DETAILS_WIDTH.default,
  lockAfter: 15,
  sudoForgetAfter: 15,
  sudoPrompt: true,
  autoUpdate: true,
  gitAvatars: false,
  syncBeta: false,
}

function fields(
  knobs: Knobs,
): Pick<
  SettingsData,
  | 'perfBlur'
  | 'perfShadow'
  | 'perfOpaque'
  | 'perfWallpaper'
  | 'perfMotion'
  | 'perfWidgets'
  | 'perfWallpaperImage'
  | 'perfNoDmabuf'
  | 'perfNoCompositing'
  | 'reduceGlass'
  | 'reduceMotion'
> {
  return {
    perfBlur: knobs.blur,
    perfShadow: knobs.shadow,
    perfOpaque: knobs.opaque,
    perfWallpaper: knobs.wallpaper,
    perfMotion: knobs.motion,
    perfWidgets: knobs.widgets,
    perfWallpaperImage: knobs.wallpaperImage,
    perfNoDmabuf: knobs.noDmabuf,
    perfNoCompositing: knobs.noCompositing,
    // The old toggles stay in the file so an older build still sees them.
    reduceGlass: !knobs.blur && knobs.opaque && knobs.shadow === 'short',
    reduceMotion: !knobs.motion,
  }
}

class Settings {
  #data = $state<SettingsData>(defaults)
  /** WebKit flags this process started with. A difference needs a restart. */
  #bootWebKit = { noDmabuf: false, noCompositing: false }

  constructor() {
    const knobs = this.#read()
    this.#bootWebKit = { noDmabuf: knobs.noDmabuf, noCompositing: knobs.noCompositing }
  }

  /** Takes the stored settings as the ones in use; returns their knobs. */
  #read(): Knobs {
    const raw = load<StoredPerf | null>('settings', null)
    const migrated = migratePerf(raw)
    const base = raw && typeof raw === 'object' ? { ...defaults, ...raw } : { ...defaults }
    this.#data = {
      ...base,
      perfPreset: migrated.preset,
      perfLater: migrated.later,
      ...fields(migrated.knobs),
    }
    return migrated.knobs
  }

  /**
   * Picks up settings Go wrote into settings.json (an import), so the next
   * change does not write the old ones back over them. The WebKit flags this
   * process started with stay as they were.
   */
  async reload() {
    await initPersist()
    this.#read()
  }

  get theme(): Theme {
    return THEMES.includes(this.#data.theme) ? this.#data.theme : 'system'
  }
  /** True when the saved look is the old Reduce glass combination. */
  get reduceGlass() {
    return this.#data.reduceGlass === true
  }
  /** True when window and dock animations are off. */
  get reduceMotion() {
    return !this.knobs.motion
  }
  get perfPreset(): PerfPreset {
    return this.#data.perfPreset === 'custom' || isNamedPreset(this.#data.perfPreset)
      ? this.#data.perfPreset
      : 'auto'
  }
  /** The person dismissed the Light suggestion. */
  get perfLater() {
    return this.#data.perfLater === true
  }
  /** Knobs to paint. Auto paints Beautiful until a suggestion is applied. */
  get knobs(): Knobs {
    return knobsFor(this.perfPreset, {
      blur: this.#data.perfBlur !== false,
      shadow: this.#data.perfShadow === 'short' ? 'short' : 'deep',
      opaque: this.#data.perfOpaque === true,
      wallpaper: this.#data.perfWallpaper !== false,
      motion: this.#data.perfMotion !== false,
      widgets: this.#data.perfWidgets !== false,
      wallpaperImage: this.#data.perfWallpaperImage !== false,
      noDmabuf: this.#data.perfNoDmabuf === true,
      noCompositing: this.#data.perfNoCompositing === true,
    })
  }
  /** Linux WebKit workarounds differ from the ones this process started with. */
  get perfNeedsRestart() {
    const k = this.knobs
    return (
      k.noDmabuf !== this.#bootWebKit.noDmabuf || k.noCompositing !== this.#bootWebKit.noCompositing
    )
  }

  /** Paints a named preset. Auto keeps Beautiful on screen. */
  usePreset(preset: NamedPreset) {
    this.#data.perfPreset = preset
    this.#data.perfLater = false
    Object.assign(this.#data, fields(knobsFor(preset, PRESET_KNOBS.beautiful)))
    save('settings', this.#data)
  }

  /** One advanced switch. Matching a preset snaps back to its name. */
  setKnob<K extends keyof Knobs>(key: K, value: Knobs[K]) {
    const next = { ...this.knobs, [key]: value }
    this.#data.perfPreset = presetMatching(next)
    Object.assign(this.#data, fields(next))
    save('settings', this.#data)
  }

  /** Hide the Light suggestion until Check again. */
  dismissPerfSuggestion() {
    this.#data.perfLater = true
    save('settings', this.#data)
  }
  get wallpaperAccent() {
    const c = this.#data.wallpaperAccent
    return typeof c === 'string' && HEX_COLOR.test(c) ? c.toLowerCase() : WALLPAPER_ACCENTS[0]
  }
  get wallpaperDim() {
    return clampDim(this.#data.wallpaperDim)
  }
  get terminalPrompt() {
    return this.#data.terminalPrompt !== false
  }
  /**
   * Whether a right click in the terminal acts at once — copy a selection,
   * else paste — instead of opening the menu. Ctrl or Alt opens the menu in
   * either case, as does a program that reads the mouse itself (tmux, vim).
   * On by default on Windows, off on Linux, where the menu is the habit.
   */
  get terminalRightClickActs() {
    const v = this.#data.terminalRightClickActs
    return typeof v === 'boolean' ? v : !isLinux
  }
  /**
   * On macOS, whether ⌥ in the terminal is the Meta key (⌥B sends Esc b). Off
   * by default, as in macOS Terminal: many layouts type |, ~ or { with ⌥.
   */
  get terminalOptionMeta() {
    return this.#data.terminalOptionMeta === true
  }
  get terminalGpu() {
    return this.#data.terminalGpu === true
  }
  get terminalSolid() {
    return this.#data.terminalSolid === true
  }
  /**
   * Whether the terminal draws on a solid background rather than the glass.
   * GPU drawing, the opaque performance setting and any scheme with a
   * background of its own always do.
   */
  get terminalOpaque() {
    return (
      this.terminalGpu ||
      this.terminalSolid ||
      this.knobs.opaque ||
      this.terminalScheme !== 'davish'
    )
  }
  get terminalScheme(): TerminalScheme {
    return clampScheme(this.#data.terminalScheme)
  }
  get terminalCursor(): TerminalCursor {
    return clampCursor(this.#data.terminalCursor)
  }
  get windowDrag(): WindowDrag {
    return clampDrag(this.#data.windowDrag)
  }
  /** Outline mode: a light tint inside the outline. Off draws the border alone, the lightest. */
  get outlineFill() {
    return this.#data.outlineFill !== false
  }
  /** Short names of saved commands expand in Terminal: ";dv-log" then Tab. */
  get terminalAbbrev() {
    return this.#data.terminalAbbrev !== false
  }
  get terminalBlink() {
    return this.#data.terminalBlink === true
  }
  /** The family the person named for Terminal only; empty uses the app's monospace font. */
  get terminalFont() {
    return cleanFontName(this.#data.terminalFont)
  }
  /** The CSS font-family of Terminal: its override first, then monoFamily. */
  get terminalFontFamily() {
    const custom = this.terminalFont
    return custom ? `'${custom}', ${this.monoFamily}` : this.monoFamily
  }
  get terminalScrollback(): TerminalScrollback {
    return clampScrollback(this.#data.terminalScrollback)
  }
  get terminalFontSize() {
    return clampFontSize(this.#data.terminalFontSize)
  }
  get monoFont(): MonoFont {
    return this.#data.monoFont in MONO_FAMILIES ? this.#data.monoFont : 'jetbrains'
  }
  /** The installed family chosen for the System monospace option. */
  get systemMonoFont() {
    return cleanFontName(this.#data.systemMonoFont)
  }
  /** The CSS font-family of the global monospace setting. */
  get monoFamily() {
    const custom = this.monoFont === 'system' ? this.systemMonoFont : ''
    const fallback = MONO_FAMILIES[this.monoFont]
    return custom ? `'${custom}', ${fallback}` : fallback
  }
  get dockSize(): DockSize {
    return this.#data.dockSize in DOCK_SIZES ? this.#data.dockSize : 'medium'
  }
  /** Slides the Dock off screen until the pointer reaches the bottom edge. */
  get dockAutohide() {
    return this.#data.dockAutohide === true
  }
  /** Which screen edge the Dock sits on. */
  get dockPosition(): DockPosition {
    return DOCK_POSITIONS.includes(this.#data.dockPosition) ? this.#data.dockPosition : 'bottom'
  }
  /** What opens at launch; null before the first launch has chosen one. */
  get startup(): StartupView | null {
    const v = this.#data.startup
    return v !== null && STARTUP_VIEWS.includes(v) ? v : null
  }
  /**
   * Picks the launch behavior once, on the first launch that has the setting:
   * people who already have servers keep opening the last one.
   */
  settleStartup(hasServers: boolean): StartupView {
    const current = this.startup
    if (current) return current
    const v = defaultStartup(hasServers)
    this.set('startup', v)
    return v
  }
  /** The Dock without its glass: only the icons float over the wallpaper. */
  get dockTransparent() {
    return this.#data.dockTransparent === true
  }
  /** The server rail on the left, off unless asked for. */
  get serverRail() {
    return this.#data.serverRail === true
  }
  /** The edge of the server rail: as dragged, else away from a Dock on the left. */
  get serverRailSide(): 'left' | 'right' {
    const v = this.#data.serverRailSide
    if (v === 'left' || v === 'right') return v
    return this.dockPosition === 'left' ? 'right' : 'left'
  }
  /** Until dragged: at the top on the left, lower on the right, out of the notifications' corner. */
  get serverRailY(): number {
    const v = this.#data.serverRailY
    if (typeof v !== 'number' || !Number.isFinite(v) || v < 0)
      return this.serverRailSide === 'right' ? 0.25 : 0
    return Math.min(1, v)
  }
  /** The server tile at the Dock's end, on unless taken off. */
  get dockServerTile() {
    return this.#data.dockServerTile !== false
  }
  /** An absolute path to claude, or '' to let the Assistant look for it. */
  get assistantCli(): string {
    const v = this.#data.assistantCli
    return typeof v === 'string' ? v.trim() : ''
  }
  get assistantNoticeSeen() {
    return this.#data.assistantNoticeSeen === true
  }
  /** The readings the menu bar shows; unknown ids from other versions drop out. */
  get menubarStats(): StatId[] {
    const ids = this.#data.menubarStats
    return Array.isArray(ids) ? STAT_IDS.filter((id) => ids.includes(id)) : [...DEFAULT_STATS]
  }
  /** Every reading in bar order: the saved order, then any the saved one lacks. */
  get menubarOrder(): StatId[] {
    const saved: unknown[] = Array.isArray(this.#data.menubarOrder) ? this.#data.menubarOrder : []
    return [...new Set([...saved, ...STAT_IDS])].filter((id): id is StatId =>
      (STAT_IDS as readonly unknown[]).includes(id),
    )
  }
  /** The mascot of each reading in the menu bar, or 'off' for its ring; anything else is the default. */
  get menubarMascots(): MascotChoices {
    const raw: Partial<Record<MascotStat, unknown>> = this.#data.menubarMascots ?? {}
    const out = { ...DEFAULT_MASCOTS }
    for (const stat of MASCOT_STATS) {
      const v = raw[stat]
      if (isMascotChoice(v)) out[stat] = v
    }
    return out
  }
  setMascot(stat: MascotStat, choice: MascotChoice) {
    this.set('menubarMascots', { ...this.menubarMascots, [stat]: choice })
  }
  setAllMascots(choice: MascotChoice) {
    this.set('menubarMascots', allMascots(choice))
  }
  get alertMem() {
    return clampPct(this.#data.alertMem, ALERTS.defaults.mem)
  }
  get alertDisk() {
    return clampPct(this.#data.alertDisk, ALERTS.defaults.disk)
  }
  get alertHold(): number {
    return (ALERTS.holds as readonly number[]).includes(this.#data.alertHold)
      ? this.#data.alertHold
      : ALERTS.defaults.hold
  }
  get editorBackup(): BackupMode {
    return ['etc', 'always', 'never'].includes(this.#data.editorBackup)
      ? this.#data.editorBackup
      : 'etc'
  }
  get editorFontSize() {
    return clampEditorFontSize(this.#data.editorFontSize)
  }
  /** Long lines continue on the next row instead of scrolling sideways. */
  get editorWrap() {
    return this.#data.editorWrap === true
  }
  get editorLineNumbers() {
    return this.#data.editorLineNumbers !== false
  }
  /** Spaces and tabs drawn as marks. */
  get editorWhitespace() {
    return this.#data.editorWhitespace === true
  }
  get editorIndent(): EditorIndent {
    return clampIndent(this.#data.editorIndent)
  }
  /** Files lists names that start with a dot. */
  get filesShowHidden() {
    return this.#data.filesShowHidden !== false
  }
  /** Files measures the subfolders of each folder it opens; off, it asks nothing of the server. */
  get filesFolderSizes() {
    return this.#data.filesFolderSizes === true
  }
  /** Files shows the details pane beside the list; off by default. */
  get filesDetails() {
    return this.#data.filesDetails === true
  }
  /** How wide the details pane is, in px, as the user dragged it. */
  get filesDetailsWidth() {
    return clampDetailsWidth(this.#data.filesDetailsWidth)
  }

  /** Look for a new Davish on GitHub on its own (ADR 0009). */
  get autoUpdate() {
    return this.#data.autoUpdate !== false
  }

  /**
   * Git asks GitHub and Gravatar for authors' pictures. Off until turned on:
   * besides the servers, Davish only talks to GitHub Releases on its own.
   */
  get gitAvatars() {
    return this.#data.gitAvatars === true
  }

  /** Sign-in, sync and the account card are on on this computer. */
  get syncBeta() {
    return this.#data.syncBeta === true
  }

  /** Idle minutes before the app locks; 0 is never. */
  get lockAfter(): number {
    return [0, 5, 15, 30, 60].includes(this.#data.lockAfter) ? this.#data.lockAfter : 15
  }

  /** Minutes an unused sudo password is kept, as sudo itself does; 0 is the whole session. */
  get sudoForgetAfter(): number {
    return SUDO_FORGET_AFTER.includes(this.#data.sudoForgetAfter) ? this.#data.sudoForgetAfter : 15
  }

  /** Whether Davish asks for a sudo password; settings from before the switch had it on. */
  get sudoPrompt(): boolean {
    return this.#data.sudoPrompt !== false
  }

  set<K extends keyof SettingsData>(key: K, value: SettingsData[K]) {
    this.#data[key] = value
    save('settings', this.#data)
  }
}

export const settings = new Settings()
