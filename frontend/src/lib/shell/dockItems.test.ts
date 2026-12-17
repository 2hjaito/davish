import { describe, expect, it } from 'vitest'

import { dockApps } from '../../apps/registry'
import { DEFAULT_PINS, dockItems, moveItem, separatorAt } from './dockItems'

const all = [{ id: 'terminal' }, { id: 'files' }, { id: 'logs' }, { id: 'audit' }]

describe('dockItems', () => {
  it('keeps the pinned order', () => {
    const got = dockItems(all, ['logs', 'terminal'], () => false)
    expect(got.map((a) => a.id)).toEqual(['logs', 'terminal'])
  })

  it('adds open apps that are not pinned after the pinned ones', () => {
    const got = dockItems(all, ['terminal'], (id) => id === 'audit' || id === 'terminal')
    expect(got.map((a) => a.id)).toEqual(['terminal', 'audit'])
  })

  it('skips pinned ids of apps that no longer exist', () => {
    const got = dockItems(all, ['gone', 'files'], () => false)
    expect(got.map((a) => a.id)).toEqual(['files'])
  })
})

describe('separatorAt', () => {
  const kept = (id: string) => id === 'launchpad' || id === 'terminal' || id === 'files'
  const tiles = (...ids: string[]) => ids.map((id) => ({ id }))

  it('comes before the first open app that is not kept', () => {
    expect(separatorAt(tiles('launchpad', 'terminal', 'files', 'audit', 'logs'), kept)).toBe(3)
  })

  it('follows Launchpad when nothing is pinned', () => {
    expect(separatorAt(tiles('launchpad', 'audit'), kept)).toBe(1)
  })

  it('is not there when every app shown is kept', () => {
    expect(separatorAt(tiles('launchpad', 'terminal', 'files'), kept)).toBe(-1)
  })

  it('is not there at the start of the dock', () => {
    expect(separatorAt(tiles('audit', 'logs'), kept)).toBe(-1)
  })
})

describe('moveItem', () => {
  it('moves an item forward and back', () => {
    expect(moveItem(['a', 'b', 'c', 'd'], 1, 3)).toEqual(['a', 'c', 'd', 'b'])
    expect(moveItem(['a', 'b', 'c', 'd'], 3, 1)).toEqual(['a', 'd', 'b', 'c'])
    expect(moveItem(['a', 'b'], 1, 1)).toEqual(['a', 'b'])
  })
})

describe('DEFAULT_PINS', () => {
  it('names only apps the dock can show', () => {
    const ids = dockApps.map((a) => a.id)
    for (const id of DEFAULT_PINS) expect(ids).toContain(id)
  })
})
