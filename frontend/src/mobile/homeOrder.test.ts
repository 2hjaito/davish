import { describe, expect, it } from 'vitest'

import { GRID_APPS } from './home'
import { addApp, HOME_MAX, homeFrom, moveApp, removeApp } from './homeOrder'

describe('the home screen order', () => {
  it('starts as the default grid', () => {
    expect(homeFrom(null)).toEqual(GRID_APPS)
  })

  it('keeps known apps once, a page at most', () => {
    expect(homeFrom(['git', 'nope', 'git', 'files'])).toEqual(['git', 'files'])
    expect(homeFrom(Array(40).fill(['files', 'git', 'logs']).flat()).length).toBeLessThanOrEqual(
      HOME_MAX,
    )
  })

  it('adds an app at the end, once, while there is room', () => {
    expect(addApp(['files'], 'git')).toEqual(['files', 'git'])
    expect(addApp(['files'], 'files')).toEqual(['files'])
    const full = homeFrom([...GRID_APPS, 'git', 'deploy', 'editor', 'ollama'])
    expect(addApp(full, 'transfers')).toEqual(full)
  })

  it('removes an app', () => {
    expect(removeApp(['files', 'git'], 'files')).toEqual(['git'])
  })

  it('moves an app to where another is', () => {
    expect(moveApp(['a', 'b', 'c', 'd'] as never, 'a' as never, 'c' as never)).toEqual([
      'b',
      'c',
      'a',
      'd',
    ])
    expect(moveApp(['a', 'b', 'c'] as never, 'c' as never, 'a' as never)).toEqual(['c', 'a', 'b'])
  })
})
