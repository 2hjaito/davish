// The filled powerline separators (arrows, half circles, slants) as shapes
// that fill their cell. xterm's WebGL renderer draws them so on its own; the
// DOM renderer takes them from the font, whose glyph is only as tall as the
// text while the row is lineHeight taller, so the coloured blocks of a prompt
// stick out above and below each arrow. XTerm.svelte paints these shapes over
// the DOM renderer's cells instead. The paths are WebGL's (xterm's
// CustomGlyphs.ts), cut to the cell. Thin separators keep the font's glyph:
// they stand inside one block, so their height shows no edge.

const PATHS: Record<string, string> = {
  '': 'M0,0L1,.5L0,1Z',
  '': 'M1,0L0,.5L1,1Z',
  '': 'M0,0L0,1C.552,1,1,.776,1,.5C1,.224,.552,0,0,0Z',
  '': 'M1,0L1,1C.448,1,0,.776,0,.5C0,.224,.448,0,1,0Z',
  '': 'M0,0L1,1L0,1Z',
  '': 'M1,0L1,1L0,1Z',
  '': 'M0,0L1,0L0,1Z',
  '': 'M0,0L1,0L1,1Z',
}

/** A CSS mask per separator, stretched to the cell. */
const MASKS = new Map(
  Object.entries(PATHS).map(([c, d]) => {
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" preserveAspectRatio="none"><path d="${d}"/></svg>`
    return [c, `url("data:image/svg+xml,${encodeURIComponent(svg)}")`]
  }),
)

const ANY = new RegExp(`[${Object.keys(PATHS).join('')}]`)

/** The mask that draws c, when c is a filled separator. */
export function separatorMask(c: string): string | undefined {
  return MASKS.get(c)
}

/**
 * A cell span's text cut where filled separators stand: each separator on its
 * own, the text between as it was. null when the text has none.
 */
export function splitSeparators(text: string): string[] | null {
  if (!ANY.test(text)) return null
  const parts: string[] = []
  let run = ''
  for (const c of text) {
    if (!MASKS.has(c)) {
      run += c
      continue
    }
    if (run) parts.push(run)
    parts.push(c)
    run = ''
  }
  if (run) parts.push(run)
  return parts
}
