// Braille Patterns (U+2800-U+28FF) painted on the terminal's own cell grid.
//
// btop and bmon draw their graphs with braille: two dot columns and four dot
// rows to a character cell. No monospace font carries braille (JetBrains Mono's
// request is still open), so the browser falls back to a system font whose dots
// are laid out for its own em box, not for the cell: in a row that lineHeight
// makes taller than the text the dots stop short of the cell and leave a seam
// between rows, and where the dots land on fractional pixels they change size
// from cell to cell. xterm's customGlyphs covers block elements and box drawing
// only, so Davish draws the dots itself.
//
// A cell also has to split into two equal columns and four equal rows of whole
// pixels for the grid to be even. xterm floors the character width (0.6em at
// the default 12.5px is 7.5px, drawn as 7), which leaves one dot column 4
// pixels and the next 3, and it floors the line box (1.17em at 13px is 15.21px,
// ceil 16, times lineHeight 1.35 is 21) which is not a multiple of four: the
// four dot rows then share 5.25 pixels each and one row is left short, a seam
// between character rows. wholeCell rounds the measured character width to an
// even number of device pixels and the measured character height to the
// nearest value whose cell height divides by four, the least change that puts
// the columns and rows on the grid (the row grows or shrinks by a pixel or
// two; every row does the same, so the text stays on its line).
//
// The WebGL renderer paints the dots with the atlas' scratch canvas; the DOM
// renderer paints the same dots with CSS masks (see XTerm.svelte).

import type { Terminal } from '@xterm/xterm'

const BRAILLE_FIRST = 0x2800
const BRAILLE_LAST = 0x28ff

interface MeasureResult {
  width: number
  height: number
}

interface MeasureStrategy {
  measure: () => MeasureResult
}

interface AtlasConfig {
  deviceCellWidth: number
  deviceCellHeight: number
  deviceCharWidth: number
  deviceCharHeight: number
  lineHeight: number
  letterSpacing: number
}

interface RasterizedGlyph {
  offset: { x: number; y: number }
  size: { x: number; y: number }
}

interface TextureAtlas {
  _config: AtlasConfig
  _tmpCtx?: CanvasRenderingContext2D
  getRasterizedGlyph: (
    code: number,
    bg: number,
    fg: number,
    ext: number,
    restrictToCellHeight: boolean,
    domContainer: HTMLElement | undefined,
  ) => RasterizedGlyph
}

interface Renderer {
  _charAtlas?: TextureAtlas
  _refreshCharAtlas?: () => void
  dimensions?: { device: { cell: { width: number; height: number } } }
}

interface Core {
  _renderService?: { _renderer?: { value?: Renderer } }
  _charSizeService?: { measure: () => void; _measureStrategy?: MeasureStrategy }
  _coreBrowserService?: { dpr?: number }
}

function coreOf(term: Terminal): Core | undefined {
  return (term as unknown as { _core?: Core })._core
}

const hookedStrategies = new WeakSet<object>()
const hookedRenderers = new WeakSet<object>()
const hookedContexts = new WeakSet<object>()
const placedGlyphs = new WeakSet<object>()

/**
 * The measured character width moved to an even number of device pixels, so a
 * cell splits into two equal columns of whole pixels for braille's dot grid.
 * The nearest even count is taken: at 12.5px on a 100% screen 7.5px becomes 8.
 */
export function evenWidth(width: number, dpr: number): number {
  if (!(width > 0) || !(dpr > 0)) return width
  const device = Math.max(2, Math.round((width * dpr) / 2) * 2)
  const css = device / dpr
  // xterm's WebGL renderer floors the character width before drawing it
  return Math.floor(css * dpr) === device ? css : (device + 1) / dpr
}

/**
 * The measured character height moved to the nearest device-pixel height whose
 * cell (floor(height * lineHeight), as xterm sizes the cell) divides by four
 * rows of at least 3 pixels: two pixels of dot and one of gap. The cell grows
 * or shrinks by the least it can while staying on the dot grid; at 13px on a
 * 100% screen the measured height 15.21px (cell 21px) becomes 15px (cell 20).
 */
export function quadHeight(height: number, dpr: number, lineHeight: number): number {
  if (!(height > 0) || !(dpr > 0) || !(lineHeight > 0)) return height
  const measured = Math.ceil(height * dpr)
  const cell = Math.floor(measured * lineHeight)
  let best: { device: number; score: number } | null = null
  for (let device = Math.max(1, measured - 4); device <= measured + 4; device++) {
    const candidate = Math.floor(device * lineHeight)
    // A row of three pixels holds a two pixel dot with a pixel of gap.
    if (candidate % 4 !== 0 || candidate < 12) continue
    // Closest cell first, then the change to the character height itself.
    const score = Math.abs(candidate - cell) * 16 + Math.abs(device - measured)
    if (!best || score < best.score) best = { device, score }
  }
  if (!best) return height
  const css = best.device / dpr
  // xterm ceils the measured height times the device pixel ratio.
  return Math.ceil(css * dpr) === best.device ? css : (best.device - 1e-6) / dpr
}

/**
 * Measures the terminal's characters at a cell that splits into two equal dot
 * columns (evenWidth) and four equal dot rows (quadHeight). Installed once per
 * terminal; xterm measures again on every font change, through this wrapper.
 */
export function wholeCell(term: Terminal): void {
  const core = coreOf(term)
  const service = core?._charSizeService
  const strategy = service?._measureStrategy
  if (!service || !strategy || hookedStrategies.has(strategy)) return
  hookedStrategies.add(strategy)
  const measure = strategy.measure
  strategy.measure = function (this: MeasureStrategy) {
    const result = measure.call(this)
    const dpr = core?._coreBrowserService?.dpr ?? window.devicePixelRatio ?? 1
    const lineHeight = term.options.lineHeight ?? 1
    return {
      ...result,
      width: evenWidth(result.width, dpr),
      height: quadHeight(result.height, dpr, lineHeight),
    }
  }
  service.measure()
}

/**
 * Draws braille dots in the WebGL renderer's glyph atlas. Called whenever the
 * renderer is (re)installed; wrapping _refreshCharAtlas makes the atlases xterm
 * builds later (font size, theme, screen) draw braille too.
 */
export function drawBraille(term: Terminal): void {
  const renderer = coreOf(term)?._renderService?._renderer?.value
  if (!renderer || typeof renderer._refreshCharAtlas !== 'function') return
  if (!hookedRenderers.has(renderer)) {
    hookedRenderers.add(renderer)
    const refresh = renderer._refreshCharAtlas
    renderer._refreshCharAtlas = function (this: Renderer) {
      refresh.call(this)
      patchAtlas(this)
    }
  }
  patchAtlas(renderer)
}

function patchAtlas(renderer: Renderer): void {
  const atlas = renderer._charAtlas
  const ctx = atlas?._tmpCtx
  if (!atlas || !ctx || hookedContexts.has(ctx)) return
  hookedContexts.add(ctx)
  const config = atlas._config

  const fillText = ctx.fillText
  ctx.fillText = function (this: CanvasRenderingContext2D, text: string, x: number, y: number) {
    const pattern = braillePattern(text)
    if (pattern === null) {
      fillText.call(this, text, x, y)
      return
    }
    drawDots(this, pattern, x, y, config)
  }

  const get = atlas.getRasterizedGlyph
  atlas.getRasterizedGlyph = function (
    this: TextureAtlas,
    ...args: Parameters<TextureAtlas['getRasterizedGlyph']>
  ) {
    const glyph = get.apply(this, args)
    const code = args[0]
    if (code < BRAILLE_FIRST || code > BRAILLE_LAST) return glyph
    if (glyph.size.x === 0 || glyph.size.y === 0 || placedGlyphs.has(glyph)) return glyph
    placedGlyphs.add(glyph)
    // The dots fill the cell; the atlas' bounds were measured from where the
    // ink starts inside it, and the renderer adds the character's offsets
    // within the cell (char.left, char.top) which the dots already cover.
    glyph.offset.x += Math.floor(config.letterSpacing / 2)
    glyph.offset.y +=
      config.lineHeight === 1
        ? 0
        : Math.round((config.deviceCellHeight - config.deviceCharHeight) / 2)
    return glyph
  }
}

/** The 8-bit dot pattern of a single braille character, null for anything else. */
function braillePattern(text: string): number | null {
  if (text.length !== 1) return null
  const code = text.charCodeAt(0)
  return code >= BRAILLE_FIRST && code <= BRAILLE_LAST ? code - BRAILLE_FIRST : null
}

/** One dot of a braille character, inside the cell, in device pixels. */
export interface Dot {
  x: number
  y: number
  w: number
  h: number
}

/**
 * A dot in a share of the cell: the share less a two pixel gap, or less one
 * pixel where that would leave a dot smaller than two pixels. A share of 4
 * gives a 2 pixel dot with 2 of gap, a share of 3 a 2 pixel dot with 1.
 */
function dotIn(share: number): number {
  if (share - 2 >= 2) return share - 2
  if (share - 1 >= 2) return share - 1
  return share
}

/**
 * The dots of a braille pattern inside a cell, in device pixels: the cell
 * splits into two columns and four rows, every dot is the smallest share less
 * the gap (so all dots are the same size even when the cell does not divide
 * evenly) and sits centred in its share, so the gaps line up across cell
 * boundaries.
 */
export function dots(pattern: number, cellWidth: number, cellHeight: number): Dot[] {
  const half = Math.round(cellWidth / 2)
  const colW = Math.min(half, cellWidth - half)
  const edge = (i: number) => Math.round((cellHeight * i) / 4)
  let rowH = cellHeight
  for (let i = 0; i < 4; i++) rowH = Math.min(rowH, edge(i + 1) - edge(i))
  const dw = dotIn(colW)
  const dh = dotIn(rowH)
  const out: Dot[] = []
  for (let bit = 0; bit < 8; bit++) {
    if (!(pattern & (1 << bit))) continue
    const col = (bit >= 3 && bit <= 5) || bit === 7 ? 1 : 0
    const row = bit <= 2 ? bit : bit <= 5 ? bit - 3 : 3
    const x0 = col ? half : 0
    const x1 = col ? cellWidth : half
    const y0 = edge(row)
    const y1 = edge(row + 1)
    const w = x1 - x0
    const h = y1 - y0
    out.push({ x: x0 + ((w - dw) >> 1), y: y0 + ((h - dh) >> 1), w: dw, h: dh })
  }
  return out
}

/** Paints the dots into the atlas' scratch canvas at the cell's rectangle. */
function drawDots(
  ctx: CanvasRenderingContext2D,
  pattern: number,
  x: number,
  y: number,
  config: AtlasConfig,
): void {
  const cw = Math.max(1, Math.round(config.deviceCellWidth))
  const ch = Math.max(1, Math.round(config.deviceCellHeight))
  const left = x
  const top = y - Math.round(config.deviceCharHeight)
  for (const dot of dots(pattern, cw, ch)) {
    ctx.fillRect(left + dot.x, top + dot.y, dot.w, dot.h)
  }
}

/** The cell's size in device pixels, from the renderer that is drawing. */
export function cellSize(term: Terminal): { width: number; height: number } | null {
  const cell = coreOf(term)?._renderService?._renderer?.value?.dimensions?.device.cell
  if (!cell || !(cell.width > 0) || !(cell.height > 0)) return null
  return { width: Math.round(cell.width), height: Math.round(cell.height) }
}

/** A braille character's dot pattern as a CSS mask, one per cell, cached. */
const maskCache = new Map<string, string>()

export function brailleMask(pattern: number, width: number, height: number): string {
  const key = `${pattern}:${width}x${height}`
  const cached = maskCache.get(key)
  if (cached !== undefined) return cached
  if (maskCache.size > 2048) maskCache.clear()
  const rects = dots(pattern, width, height)
  let body = ''
  for (const dot of rects) {
    body += `<rect x="${dot.x}" y="${dot.y}" width="${dot.w}" height="${dot.h}"/>`
  }
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" preserveAspectRatio="none"><g fill="#fff">${body}</g></svg>`
  const url = `url("data:image/svg+xml,${encodeURIComponent(svg)}")`
  maskCache.set(key, url)
  return url
}

/** The dot pattern of a braille character, null for anything else. */
export function patternOf(char: string): number | null {
  return braillePattern(char)
}
