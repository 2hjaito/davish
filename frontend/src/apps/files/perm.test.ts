import { describe, expect, it } from 'vitest'

import { bit, common, formatOctal, parseOctal, symbolic, toggle } from './perm'

describe('permission grid', () => {
  it('places each bit where chmod reads it', () => {
    expect(bit('owner', 'read')).toBe(0o400)
    expect(bit('group', 'write')).toBe(0o020)
    expect(bit('others', 'run')).toBe(0o001)
  })

  it('turns one bit on or off and leaves the rest', () => {
    expect(toggle(0o644, 'owner', 'run', true)).toBe(0o744)
    expect(toggle(0o644, 'group', 'read', false)).toBe(0o604)
    expect(toggle(0o644, 'others', 'write', false)).toBe(0o644)
  })

  it('writes and reads three octal digits', () => {
    expect(formatOctal(0o7)).toBe('007')
    expect(formatOctal(0o4755)).toBe('755')
    expect(parseOctal(' 640 ')).toBe(0o640)
    for (const bad of ['', '64', '6400', '648', 'rwx', '-644']) expect(parseOctal(bad)).toBeNull()
  })

  it('shows the mode as ls does', () => {
    expect(symbolic(0o750)).toBe('rwxr-x---')
    expect(symbolic(0o644)).toBe('rw-r--r--')
  })

  it('finds a value all items share', () => {
    expect(common([0o644, 0o644])).toBe(0o644)
    expect(common([0o644, 0o600])).toBeNull()
    expect(common([])).toBeNull()
  })
})
