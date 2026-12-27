// A map of what takes the space (#679): squarified rectangles, drawn from the
// folders the Disk app already knows — the overview's three levels and whatever
// has been measured since. No index, no background scan: the map is lazy, one
// level per click, and it never claims more than it was told.

export interface Box {
  x: number
  y: number
  w: number
  h: number
}

/** What to lay out: a path and its size. */
export interface Cell {
  path: string
  size: number
  /**
   * A tile that stands for something other than one folder: a fold of the
   * small ones, or the part du could not read. They are drawn and hovered but
   * never opened, and they are told apart here rather than by their path, or
   * the folded tile inherits the hatching meant for the unreadable one.
   */
  synthetic?: 'merged' | 'unmeasured'
  /** How many smaller folders were folded into this one, if any. */
  merged?: number
}

/** A rectangle placed for a cell. */
export interface Tile extends Cell {
  x: number
  y: number
  w: number
  h: number
  /** 0 for the focused folder's children, 1 for theirs, and so on. */
  depth: number
  /** A folder drawn with a strip of its own name above its children. */
  header?: boolean
  /** Whether this tile's children are drawn inside it. */
  divided?: boolean
  /** Set for the tiles that stand for nothing openable. */
  synthetic?: 'merged' | 'unmeasured'
}

/**
 * The squarified treemap of `cells` inside `box` (Bruls, Huizing, van Wijk):
 * rows along the shorter side, each row filled for as long as the worst
 * aspect ratio keeps improving. Areas are proportional to size, and the tiles
 * cover the box without overlapping.
 */
export function squarify(cells: Cell[], box: Box): Tile[] {
  const kept = cells.filter((c) => c.size > 0 && Number.isFinite(c.size))
  const total = kept.reduce((s, c) => s + c.size, 0)
  if (total <= 0 || box.w <= 0 || box.h <= 0) return []

  // Bigger first: the eye finds the culprit in the corner, the way every disk
  // map does it, and the layout is deterministic for the same input.
  const areas = kept
    .slice()
    .sort((a, b) => b.size - a.size || a.path.localeCompare(b.path))
    .map((c) => ({ ...c, area: (c.size / total) * box.w * box.h }))

  const out: Tile[] = []
  const rect = { ...box }
  let row: typeof areas = []

  // A row spans the shorter side of what is left: a column down the height
  // when the rectangle is wider than tall, a band across the width otherwise.
  // Getting that backwards draws one thin strip per item, which is what a map
  // of 240 folders must never look like.
  const flush = () => {
    if (row.length === 0) return
    const sum = row.reduce((s, r) => s + r.area, 0)
    const column = rect.w >= rect.h
    const span = column ? rect.h : rect.w
    if (span <= 0 || sum <= 0) {
      row = []
      return
    }
    const thick = sum / span
    let offset = 0
    for (const r of row) {
      const len = r.area / thick
      out.push(
        column
          ? {
              path: r.path,
              size: r.size,
              x: rect.x,
              y: rect.y + offset,
              w: thick,
              h: len,
              depth: 0,
            }
          : {
              path: r.path,
              size: r.size,
              x: rect.x + offset,
              y: rect.y,
              w: len,
              h: thick,
              depth: 0,
            },
      )
      offset += len
    }
    if (column) {
      rect.x += thick
      rect.w -= thick
    } else {
      rect.y += thick
      rect.h -= thick
    }
    row = []
  }

  const areasOf = (rs: typeof areas) => rs.map((r) => r.area)

  for (const it of areas) {
    const column = rect.w >= rect.h
    const span = column ? rect.h : rect.w
    if (row.length > 0 && worst([...areasOf(row), it.area], span) > worst(areasOf(row), span)) {
      flush()
    }
    if (Math.min(rect.w, rect.h) <= 0) {
      // Nothing left to fill: the rest are too small to see, and inventing
      // zero-sized rectangles would only make the hovering lie.
      break
    }
    row.push(it)
  }
  flush()
  return out
}

/** The worst aspect ratio a row of areas would have at the given side. */
function worst(areas: number[], side: number): number {
  if (areas.length === 0 || side <= 0) return Infinity
  const sum = areas.reduce((s, a) => s + a, 0)
  if (sum <= 0) return Infinity
  const max = Math.max(...areas)
  const min = Math.min(...areas)
  return Math.max((side * side * max) / (sum * sum), (sum * sum) / (side * side * min))
}

export interface MapOptions {
  /** The folder whose children fill the box. */
  focus: string
  /** Children by parent, largest first, as buildTree gives them. */
  tree: Map<string, Cell[]>
  /** Whether a folder's children are known; unknown ones stay one flat tile. */
  known: (path: string) => boolean
  box: Box
  /** How many levels below the focus to draw. */
  levels?: number
  /** A tile smaller than this on its narrow side is not divided further. */
  minSide?: number
  /** Smallest share of its parent worth a drawn tile. */
  minShare?: number
  /**
   * Height of the name strip a divided folder gets, in pixels. Children are
   * laid out below it, which is what makes a map read as folders inside
   * folders rather than as one flat mosaic.
   */
  headerHeight?: number
  /** Above this many children, the small ones are folded into one tile. */
  foldAbove?: number
  /**
   * What the folder holds beyond what was measured — the part du could not
   * read. Drawn as one last tile, so the picture never claims the measured
   * share is the whole disk.
   */
  extra?: Cell[]
}

/**
 * The map of a folder: its children as tiles, divided further while their
 * children are known and the tile is big enough to read. Deeper levels are
 * drawn as shares of their parent, because a folder's children need not add
 * up to the folder — the part du could not read has no tile, and pretending
 * otherwise would be an invented number.
 */
export function mapOf(opts: MapOptions): Tile[] {
  const levels = opts.levels ?? 3
  const minSide = opts.minSide ?? 24
  const minShare = opts.minShare ?? 0.004
  const headerHeight = opts.headerHeight ?? 13
  const foldAbove = opts.foldAbove ?? 16
  const out: Tile[] = []

  // Hundreds of slivers make a mosaic, not a map: keep the biggest and give
  // the rest one tile that says how many it stands for.
  const fold = (kids: Cell[]): Cell[] => {
    if (kids.length <= foldAbove) return kids
    const sorted = kids.slice().sort((a, b) => b.size - a.size || a.path.localeCompare(b.path))
    const rest = sorted.slice(14)
    const restSize = rest.reduce((s, c) => s + c.size, 0)
    if (restSize <= 0) return sorted.slice(0, 14)
    return [
      ...sorted.slice(0, 14),
      {
        path: `${sorted[0]!.path.slice(0, sorted[0]!.path.lastIndexOf('/')) || '/'}/…`,
        size: restSize,
        merged: rest.length,
        synthetic: 'merged',
      },
    ]
  }

  const walk = (path: string, box: Box, depth: number) => {
    const known = (opts.tree.get(path) ?? []).filter((c) => c.size > 0)
    const extra = depth === 0 ? (opts.extra ?? []).filter((c) => c.size > 0) : []
    const kids = fold([...known, ...extra])
    if (kids.length === 0 || box.w < 2 || box.h < 2) return
    const total = kids.reduce((s, c) => s + c.size, 0)
    // Children of a measured folder can be smaller than the folder itself;
    // the shares fill the tile either way, or the map would show holes that
    // are not holes.
    const tiles = squarify(
      kids.map((c) => ({ ...c, size: c.size })),
      box,
    )
    for (const t of tiles) {
      if (t.w * t.h <= 0) continue
      if (t.size / total < minShare && depth > 0) continue
      const what = kids.find((c) => c.path === t.path)
      // A folder that has an inside gets a name strip over it; that is what
      // makes the map read as folders within folders.
      const divides =
        depth + 1 < levels &&
        opts.known(t.path) &&
        !what?.merged &&
        !extra.some((e) => e.path === t.path)
      const strip = divides && t.w > 34 && t.h > headerHeight + 12 ? headerHeight : 0
      out.push({
        ...t,
        merged: what?.merged,
        synthetic: what?.synthetic,
        depth,
        header: strip > 0,
        divided: divides,
      })
      if (!divides) continue
      const inner = { x: t.x + 1, y: t.y + 1 + strip, w: t.w - 2, h: t.h - 2 - strip }
      if (Math.min(inner.w, inner.h) < minSide) continue
      walk(t.path, inner, depth + 1)
    }
  }

  walk(opts.focus, opts.box, 0)
  return out
}

/** The path under a point, deepest tile last: what a click acts on. */
export function tileAt(tiles: Tile[], px: number, py: number): Tile | null {
  let hit: Tile | null = null
  for (const t of tiles) {
    if (px >= t.x && px <= t.x + t.w && py >= t.y && py <= t.y + t.h) {
      if (!hit || t.depth >= hit.depth) hit = t
    }
  }
  return hit
}
