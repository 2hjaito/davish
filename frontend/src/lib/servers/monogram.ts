// A server's monogram: up to two letters and a color, drawn on the Dock's
// server tile so the tile says which server is in front. Pure.

/**
 * Gradients for the tile, top to bottom, in the same rich range as the app
 * icons (ui/AppIcon.svelte). None is the Servers app's indigo, so the tile and
 * that app never look alike.
 */
export const MONOGRAM_COLORS = [
  ['#5ab1ff', '#1d58d4'],
  ['#3fd8c4', '#0b8a86'],
  ['#7ee06a', '#2c9a2e'],
  ['#ffc04a', '#e2670c'],
  ['#ff8a7a', '#d6304a'],
  ['#ff86c8', '#c02a8c'],
  ['#c58cff', '#7a34d6'],
  ['#8a93a8', '#3d4456'],
] as const

export type MonogramColor = (typeof MONOGRAM_COLORS)[number]

/**
 * The letters: the first of the first two words ("shop-web" → "SW"), or the
 * first two of a single word ("tsc" → "TS"). Words split on spaces, dashes,
 * dots, underscores and the like ("web-01" → "W0"). Empty for a name with no
 * letter or digit.
 */
export function monogram(name: string): string {
  const words = name
    .split(/[\s\-_.@:/]+/)
    .map((w) => Array.from(w).filter((c) => /[\p{L}\p{N}]/u.test(c)))
    .filter((w) => w.length > 0)
  if (words.length === 0) return ''
  const [first = [], second = []] = words
  const letters = second.length > 0 ? [first[0], second[0]] : first.slice(0, 2)
  return letters.join('').toLocaleUpperCase()
}

/** A color for the key (the server id), the same on every launch and machine. */
export function monogramColor(key: string): MonogramColor {
  // FNV-1a, which spreads short, similar ids ("web-1", "web-2") apart.
  let h = 0x811c9dc5
  for (const c of key) h = Math.imul(h ^ (c.codePointAt(0) ?? 0), 0x01000193) >>> 0
  return MONOGRAM_COLORS[h % MONOGRAM_COLORS.length] ?? MONOGRAM_COLORS[0]
}
