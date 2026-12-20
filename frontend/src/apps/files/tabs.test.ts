import { describe, expect, it, vi } from 'vitest'

import { makeTab, savedTabs, saveTabs, stepTab, withoutTab } from './tabs'

// persist writes to localStorage outside the app; a map stands in for it.
const memory = new Map<string, string>()
vi.stubGlobal('localStorage', {
  getItem: (key: string) => memory.get(key) ?? null,
  setItem: (key: string, value: string) => memory.set(key, value),
  removeItem: (key: string) => memory.delete(key),
})

const three = () => [makeTab('/a'), makeTab('/b'), makeTab('/c')]

describe('Files tabs', () => {
  it('steps to the next and previous tab, wrapping round', () => {
    expect(stepTab(3, 2, 1)).toBe(0)
    expect(stepTab(3, 0, -1)).toBe(2)
    expect(stepTab(1, 0, 1)).toBe(0)
  })

  it('closing a tab keeps the one on screen, or shows its neighbour', () => {
    const tabs = three()
    expect(withoutTab(tabs, 0, 2)).toMatchObject({ active: 1 })
    expect(withoutTab(tabs, 2, 0)).toMatchObject({ active: 0 })
    const closed = withoutTab(tabs, 1, 1)
    expect(closed.tabs.map((t) => t.cwd)).toEqual(['/a', '/c'])
    expect(closed.active).toBe(1)
    expect(withoutTab(tabs, 2, 2).active).toBe(1)
  })

  it('never closes the last tab', () => {
    const one = [makeTab('/a')]
    expect(withoutTab(one, 0, 0).tabs).toHaveLength(1)
  })

  it('keeps each server’s tabs, and forgets them at one tab', () => {
    saveTabs('s1', three(), 2)
    saveTabs('s2', [makeTab('/x'), makeTab('/y')], 0)
    expect(savedTabs('s1')).toEqual({ paths: ['/a', '/b', '/c'], active: 2 })
    saveTabs('s1', [makeTab('/a')], 0)
    expect(savedTabs('s1')).toBeNull()
    expect(savedTabs('s2')?.paths).toEqual(['/x', '/y'])
  })

  it('reads only full paths back, and an active index in range', () => {
    memory.set(
      'davish:files.tabs',
      JSON.stringify({ s3: { paths: ['/ok', 'relative', 7], active: 9 } }),
    )
    expect(savedTabs('s3')).toEqual({ paths: ['/ok'], active: 0 })
  })
})
