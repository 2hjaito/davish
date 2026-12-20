import { describe, expect, it } from 'vitest'

import { all, click, extend, keep, NONE, ordered, single } from './selection'

const rows = ['/a', '/b', '/c', '/d', '/e']
const plain = { range: false, toggle: false }
const shift = { range: true, toggle: false }
const ctrl = { range: false, toggle: true }
const list = (s: { paths: ReadonlySet<string> }) => [...s.paths].sort()

describe('file selection', () => {
  it('a plain click selects only that row', () => {
    const s = click(all(rows), rows, '/c', plain)
    expect(list(s)).toEqual(['/c'])
    expect(s.focus).toBe('/c')
  })

  it('Shift selects the range from the anchor, either way', () => {
    const s = click(single('/b'), rows, '/d', shift)
    expect(list(s)).toEqual(['/b', '/c', '/d'])
    const back = click(s, rows, '/a', shift)
    expect(list(back)).toEqual(['/a', '/b'])
    expect(back.anchor).toBe('/b')
  })

  it('Ctrl adds and removes one row', () => {
    let s = click(single('/a'), rows, '/c', ctrl)
    expect(list(s)).toEqual(['/a', '/c'])
    s = click(s, rows, '/a', ctrl)
    expect(list(s)).toEqual(['/c'])
    expect(s.focus).toBe('/c')
  })

  it('Ctrl+Shift adds a range to what is selected', () => {
    const s = click(click(single('/a'), rows, '/c', ctrl), rows, '/e', {
      range: true,
      toggle: true,
    })
    expect(list(s)).toEqual(['/a', '/c', '/d', '/e'])
  })

  it('Shift without an anchor selects only the row', () => {
    expect(list(click(NONE, rows, '/c', shift))).toEqual(['/c'])
  })

  it('Shift+arrow grows and shrinks the range', () => {
    let s = single('/c')
    s = extend(s, rows, '/d')
    s = extend(s, rows, '/e')
    expect(list(s)).toEqual(['/c', '/d', '/e'])
    s = extend(s, rows, '/d')
    expect(list(s)).toEqual(['/c', '/d'])
  })

  it('a range covers only the rows shown, not the ones a filter hides', () => {
    const shown = ['/a', '/c', '/e']
    expect(list(click(single('/a'), shown, '/e', shift))).toEqual(['/a', '/c', '/e'])
  })

  it('select all takes every row shown', () => {
    expect(list(all(rows))).toEqual(rows)
    expect(all([])).toBe(NONE)
  })

  it('drops rows that are no longer shown', () => {
    const s = keep(all(rows), ['/b', '/d'])
    expect(list(s)).toEqual(['/b', '/d'])
    expect(s.focus).toBe('/b')
    expect(keep(single('/a'), ['/b'])).toBe(NONE)
  })

  it('keeps the same selection when nothing changed', () => {
    const s = all(rows)
    expect(keep(s, rows)).toBe(s)
  })

  it('lists the selection in the order shown', () => {
    const s = click(click(single('/d'), rows, '/a', ctrl), rows, '/c', ctrl)
    expect(ordered(s, rows)).toEqual(['/a', '/c', '/d'])
  })
})
