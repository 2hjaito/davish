import { describe, expect, it } from 'vitest'

import { tabMove } from './recorder'

const k = (
  key: string,
  mods: Partial<Record<'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey', boolean>> = {},
) => ({
  key,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...mods,
})

describe('tabMove', () => {
  it('moves forward on Tab and back on Shift+Tab', () => {
    expect(tabMove(k('Tab'))).toBe('forward')
    expect(tabMove(k('Tab', { shiftKey: true }))).toBe('back')
  })

  it('leaves Tab with ⌘, ⌃ or ⌥ and every other key to the recorder', () => {
    expect(tabMove(k('Tab', { metaKey: true }))).toBeNull()
    expect(tabMove(k('Tab', { ctrlKey: true }))).toBeNull()
    expect(tabMove(k('Tab', { altKey: true }))).toBeNull()
    for (const key of ['Enter', 'Escape', 'Backspace', 'Delete', 'a']) {
      expect(tabMove(k(key))).toBeNull()
    }
  })
})
