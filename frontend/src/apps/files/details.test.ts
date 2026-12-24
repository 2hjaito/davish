import { describe, expect, it } from 'vitest'

import { accountName, fullDate, kindOf, permText } from './details'

describe('permText', () => {
  it('writes the mode as ls does and in octal', () => {
    expect(permText({ mode: '-rw-r--r--', perm: 0o644 })).toEqual({
      symbolic: '-rw-r--r--',
      octal: '644',
    })
    expect(permText({ mode: '-rwx------', perm: 0o700 }).octal).toBe('700')
  })

  it('shows setuid, setgid and sticky as a fourth digit, and ignores the file type', () => {
    expect(permText({ mode: '-rwsr-xr-x', perm: 0o4755 }).octal).toBe('4755')
    expect(permText({ mode: 'drwxrwxrwt', perm: 0o41777 }).octal).toBe('1777')
    expect(permText({ mode: '----------', perm: 0 }).octal).toBe('000')
  })
})

describe('accountName', () => {
  const users = [
    { name: 'root', id: 0 },
    { name: 'deploy', id: 1000 },
  ]
  it('names a known account and numbers the rest', () => {
    expect(accountName(users, 1000)).toBe('deploy')
    expect(accountName(users, 0)).toBe('root')
    expect(accountName(users, 33)).toBe('33')
    expect(accountName(undefined, 7)).toBe('7')
  })
})

describe('kindOf', () => {
  it('tells a link from what it points to', () => {
    expect(kindOf({ dir: true, kind: 'link' })).toBe('link')
    expect(kindOf({ dir: false, kind: 'link' })).toBe('link')
    expect(kindOf({ dir: true, kind: 'dir' })).toBe('folder')
    expect(kindOf({ dir: false, kind: 'file' })).toBe('file')
  })
})

describe('fullDate', () => {
  it('holds the year, unlike the list column', () => {
    expect(fullDate(Date.UTC(2024, 0, 15, 12) / 1000, 'en-US')).toContain('2024')
  })
})
