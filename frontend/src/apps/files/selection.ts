// Which rows of the file list are selected: one, a range, or a hand-picked set.

export interface Selection {
  /** Every selected path. */
  readonly paths: ReadonlySet<string>
  /** Where a Shift range starts. */
  readonly anchor: string | null
  /** The row the keyboard is on, and the one single-item actions use. */
  readonly focus: string | null
}

export const NONE: Selection = { paths: new Set(), anchor: null, focus: null }

/** Only path selected, or nothing when null. */
export function single(path: string | null): Selection {
  return path === null ? NONE : { paths: new Set([path]), anchor: path, focus: path }
}

export interface Mods {
  /** Shift: from the anchor to here. */
  range: boolean
  /** Ctrl, or Cmd on macOS: add or remove this one. */
  toggle: boolean
}

/** A click on path; rows is the list in the order it is shown. */
export function click(
  sel: Selection,
  rows: readonly string[],
  path: string,
  mods: Mods,
): Selection {
  if (mods.range && sel.anchor !== null && rows.includes(sel.anchor)) {
    const base = mods.toggle ? sel.paths : new Set<string>()
    return {
      paths: new Set([...base, ...between(rows, sel.anchor, path)]),
      anchor: sel.anchor,
      focus: path,
    }
  }
  if (mods.toggle) {
    const paths = new Set(sel.paths)
    if (paths.has(path)) {
      paths.delete(path)
      const focus = sel.focus === path ? (rows.find((r) => paths.has(r)) ?? null) : sel.focus
      return { paths, anchor: path, focus }
    }
    paths.add(path)
    return { paths, anchor: path, focus: path }
  }
  return single(path)
}

/** Shift with an arrow key: the range from the anchor grows or shrinks to path. */
export function extend(sel: Selection, rows: readonly string[], path: string): Selection {
  return click(sel, rows, path, { range: true, toggle: false })
}

/** Every row shown. */
export function all(rows: readonly string[]): Selection {
  if (rows.length === 0) return NONE
  return { paths: new Set(rows), anchor: rows[0] ?? null, focus: rows[0] ?? null }
}

/**
 * Drops what is no longer shown, after a reload or while a filter hides
 * rows: an action must never reach a row the user cannot see.
 */
export function keep(sel: Selection, rows: readonly string[]): Selection {
  const shown = new Set(rows)
  const paths = new Set([...sel.paths].filter((p) => shown.has(p)))
  if (paths.size === sel.paths.size) return sel
  const focus =
    sel.focus !== null && paths.has(sel.focus)
      ? sel.focus
      : (rows.find((r) => paths.has(r)) ?? null)
  const anchor = sel.anchor !== null && shown.has(sel.anchor) ? sel.anchor : focus
  return paths.size === 0 ? NONE : { paths, anchor, focus }
}

/** The selected paths in the order they are shown. */
export function ordered(sel: Selection, rows: readonly string[]): string[] {
  return rows.filter((r) => sel.paths.has(r))
}

function between(rows: readonly string[], a: string, b: string): string[] {
  const i = rows.indexOf(a)
  const j = rows.indexOf(b)
  if (i < 0 || j < 0) return [b]
  return rows.slice(Math.min(i, j), Math.max(i, j) + 1)
}
