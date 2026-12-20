import { describe, expect, it, vi } from 'vitest'

import { cameFrom } from './memory'
import { forgetRecent, RECENT_MAX, recentDirs, rememberRecent, withRecent } from './recent'

// persist writes to localStorage outside the app; a map stands in for it.
const memory = new Map<string, string>()
vi.stubGlobal('localStorage', {
  getItem: (key: string) => memory.get(key) ?? null,
  setItem: (key: string, value: string) => memory.set(key, value),
  removeItem: (key: string) => memory.delete(key),
})

describe('cameFrom', () => {
  it('names the child leading back to where we were', () => {
    expect(cameFrom('/etc/nginx/sites-enabled', '/etc')).toBe('/etc/nginx')
    expect(cameFrom('/etc/nginx', '/etc')).toBe('/etc/nginx')
    expect(cameFrom('/etc', '/')).toBe('/etc')
  })

  it('is null when not going up', () => {
    expect(cameFrom('/etc', '/etc/nginx')).toBeNull()
    expect(cameFrom('/etc', '/etc')).toBeNull()
    expect(cameFrom('/etcetera', '/etc')).toBeNull()
    expect(cameFrom('/var/log', '/etc')).toBeNull()
  })
})

describe('recent folders', () => {
  it('puts the folder first, once, and keeps at most RECENT_MAX', () => {
    expect(withRecent(['/a', '/b', '/c'], '/b')).toEqual(['/b', '/a', '/c'])
    const many = Array.from({ length: RECENT_MAX }, (_, i) => `/d${i}`)
    const next = withRecent(many, '/new')
    expect(next).toHaveLength(RECENT_MAX)
    expect(next[0]).toBe('/new')
    expect(next).not.toContain(`/d${RECENT_MAX - 1}`)
  })

  it('keeps each server’s list apart, and forgets one without the others', () => {
    rememberRecent('s1', '/srv')
    rememberRecent('s1', '/etc')
    rememberRecent('s2', '/home/ann')
    expect(recentDirs('s1')).toEqual(['/etc', '/srv'])
    forgetRecent('s1')
    expect(recentDirs('s1')).toEqual([])
    expect(recentDirs('s2')).toEqual(['/home/ann'])
  })
})
