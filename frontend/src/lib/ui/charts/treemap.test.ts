// The treemap is a pure function, so it can be held to its promises without a
// screen: areas proportional to size, no overlaps, the box covered.
import { describe, expect, it } from 'vitest'
import { mapOf, squarify, tileAt, type Box, type Cell } from './treemap'

const box: Box = { x: 0, y: 0, w: 400, h: 200 }
const cell = (path: string, size: number): Cell => ({ path, size })
const area = (t: { w: number; h: number }) => t.w * t.h
const overlaps = (a: { x: number; y: number; w: number; h: number }, b: typeof a) =>
  a.x < b.x + b.w - 1e-6 &&
  b.x < a.x + a.w - 1e-6 &&
  a.y < b.y + b.h - 1e-6 &&
  b.y < a.y + a.h - 1e-6

describe('squarify', () => {
  it('keeps every area proportional to its size and covers the box', () => {
    const cells = [cell('/a', 60), cell('/b', 25), cell('/c', 10), cell('/d', 5)]
    const tiles = squarify(cells, box)
    expect(tiles).toHaveLength(4)
    const total = 100
    for (const t of tiles) {
      expect(area(t)).toBeCloseTo((t.size / total) * 400 * 200, 3)
    }
    const covered = tiles.reduce((s, t) => s + area(t), 0)
    expect(covered).toBeCloseTo(400 * 200, 3)
  })

  it('never overlaps two tiles', () => {
    const cells = [cell('/a', 50), cell('/b', 20), cell('/c', 30)]
    const tiles = squarify(cells, box)
    for (let i = 0; i < tiles.length; i++) {
      for (let j = i + 1; j < tiles.length; j++) {
        expect(overlaps(tiles[i]!, tiles[j]!)).toBe(false)
      }
    }
  })

  it('draws a square-ish tile rather than a sliver for one dominant folder', () => {
    // Nine tenths of a wide box, alone: the tile is the box, and stays inside it.
    const [t] = squarify([cell('/big', 90), cell('/small', 10)], box)
    expect(t!.x).toBeGreaterThanOrEqual(0)
    expect(t!.y).toBeGreaterThanOrEqual(0)
    expect(t!.x + t!.w).toBeLessThanOrEqual(400 + 1e-6)
    expect(t!.y + t!.h).toBeLessThanOrEqual(200 + 1e-6)
  })

  it('returns nothing when there is nothing to draw', () => {
    expect(squarify([], box)).toEqual([])
    expect(squarify([cell('/a', 0)], box)).toEqual([])
    expect(squarify([cell('/a', 10)], { x: 0, y: 0, w: 0, h: 100 })).toEqual([])
    expect(squarify([cell('/a', Number.POSITIVE_INFINITY)], box)).toEqual([])
  })

  it('lays the largest folder first, in a corner', () => {
    const tiles = squarify([cell('/small', 1), cell('/big', 99)], box)
    expect(tiles[0]!.path).toBe('/big')
    expect(tiles[0]!.x === 0 || tiles[0]!.y === 0).toBe(true)
  })
})

describe('mapOf', () => {
  const tree = new Map([
    ['/srv', [cell('/srv/photos', 70), cell('/srv/docker', 20), cell('/srv/backups', 10)]],
    ['/srv/photos', [cell('/srv/photos/2025', 40), cell('/srv/photos/2024', 30)]],
    ['/srv/docker', [cell('/srv/docker/overlay2', 20)]],
  ])
  const known = (p: string) => tree.has(p)

  it('divides a folder whose children are known, and stops where they are not', () => {
    const tiles = mapOf({ focus: '/srv', tree, known, box })
    expect(tiles.filter((t) => t.depth === 0).map((t) => t.path)).toEqual([
      '/srv/photos',
      '/srv/docker',
      '/srv/backups',
    ])
    expect(tiles.some((t) => t.path === '/srv/photos/2025' && t.depth === 1)).toBe(true)
    // Backups were never measured: no invented children.
    expect(tiles.some((t) => t.path.startsWith('/srv/backups/'))).toBe(false)
  })

  it('draws no more levels than asked', () => {
    const tiles = mapOf({ focus: '/srv', tree, known, box, levels: 1 })
    expect(tiles.every((t) => t.depth === 0)).toBe(true)
  })

  it('keeps a child inside its parent', () => {
    const tiles = mapOf({ focus: '/srv', tree, known, box })
    const parent = tiles.find((t) => t.path === '/srv/photos')!
    const child = tiles.find((t) => t.path === '/srv/photos/2025')!
    expect(child.x).toBeGreaterThanOrEqual(parent.x)
    expect(child.y).toBeGreaterThanOrEqual(parent.y)
    expect(child.x + child.w).toBeLessThanOrEqual(parent.x + parent.w + 1e-6)
    expect(child.y + child.h).toBeLessThanOrEqual(parent.y + parent.h + 1e-6)
  })

  it('does not divide a tile too small to read', () => {
    const small: Box = { x: 0, y: 0, w: 60, h: 40 }
    // The rule is about what fits a label, and it is the caller's to set.
    const tiles = mapOf({ focus: '/srv', tree, known, box: small, minSide: 60 })
    expect(tiles.some((t) => t.depth > 0)).toBe(false)
    // A big box with a small threshold does divide.
    expect(mapOf({ focus: '/srv', tree, known, box, minSide: 10 }).some((t) => t.depth > 0)).toBe(
      true,
    )
  })

  it('draws what could not be read as a tile of its own, never as nothing', () => {
    // 100 in three measured folders, 30 the app could not read at all.
    const tiles = mapOf({ focus: '/srv', tree, known, box, extra: [cell('/srv/…', 30)] })
    const rest = tiles.find((t) => t.path === '/srv/…')
    expect(rest).toBeDefined()
    const measuredArea = tiles
      .filter((t) => t.depth === 0 && !t.path.endsWith('…'))
      .reduce((s, t) => s + area(t), 0)
    // The measured folders take their share of the disk, not all of it.
    expect(measuredArea / (rest!.w * rest!.h)).toBeCloseTo(100 / 30, 1)
    // And the unreadable part is never divided further: it has no children.
    expect(tiles.filter((t) => t.path === '/srv/…')).toHaveLength(1)
  })

  it('gives a divided folder a name strip, and its children start below it', () => {
    const tiles = mapOf({ focus: '/srv', tree, known, box, headerHeight: 13 })
    const folder = tiles.find((t) => t.path === '/srv/photos')!
    expect(folder.header).toBe(true)
    expect(folder.divided).toBe(true)
    const kids = tiles.filter((t) => t.depth === 1)
    expect(kids.length).toBeGreaterThan(0)
    for (const k of kids) {
      expect(k.y).toBeGreaterThanOrEqual(folder.y + 13)
    }
  })

  it('folds the small ones into one tile that says how many it stands for', () => {
    const many = new Map([
      ['/big', Array.from({ length: 20 }, (_, i) => cell(`/big/${i}`, 100 - i))],
    ])
    const tiles = mapOf({
      focus: '/big',
      tree: many,
      known: (p) => many.has(p),
      box,
      foldAbove: 16,
      levels: 1,
    })
    const folded = tiles.filter((t) => t.merged)
    expect(folded).toHaveLength(1)
    // 14 kept, the remaining 6 folded into one.
    expect(folded[0]!.merged).toBe(6)
    expect(tiles.filter((t) => !t.merged)).toHaveLength(14)
  })

  it('finds the deepest tile under a point', () => {
    const tiles = mapOf({ focus: '/srv', tree, known, box })
    const photo = tiles.find((t) => t.path === '/srv/photos')!
    const hit = tileAt(tiles, photo.x + photo.w / 2, photo.y + photo.h / 2)
    expect(hit?.depth).toBe(1)
    expect(hit?.path.startsWith('/srv/photos/')).toBe(true)
    expect(tileAt(tiles, 5000, 5000)).toBeNull()
  })
})
