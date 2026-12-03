import { describe, expect, it } from 'vitest'

import { appMenus } from './menus.svelte'

describe('appMenus', () => {
  it('joins what a window added with separators and forgets it on removal', () => {
    const r = () => {}
    const off1 = appMenus.add('w1', { items: () => [{ label: 'a', run: r }], refresh: r })
    const off2 = appMenus.add('w1', { items: () => [{ label: 'b', run: r }] })
    expect(appMenus.items('w1').map((x) => x?.label ?? '-')).toEqual(['a', '-', 'b'])
    expect(appMenus.refresh('w1')).toBe(r)
    off1()
    off2()
    expect(appMenus.items('w1')).toEqual([])
    expect(appMenus.refresh('w1')).toBeUndefined()
  })
})
