import { describe, expect, it } from 'vitest'

import {
  accountName,
  fullDate,
  kindOf,
  mayHoldSecrets,
  permText,
  PREVIEW_PICTURE_MAX,
  PREVIEW_TEXT_MAX,
  previewOf,
  textHead,
} from './details'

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

describe('previewOf', () => {
  const file = (size: number) => ({ dir: false, size })
  it('draws a picture the Viewer opens, unless it is huge', () => {
    expect(previewOf(file(1000), 'picture')).toBe('picture')
    expect(previewOf(file(PREVIEW_PICTURE_MAX + 1), 'picture')).toBe('tooLarge')
  })
  it('reads only small files for text', () => {
    expect(previewOf(file(PREVIEW_TEXT_MAX), null)).toBe('text')
    expect(previewOf(file(PREVIEW_TEXT_MAX + 1), null)).toBe('tooLarge')
  })
  it('shows nothing for a folder, an empty file, a video or audio', () => {
    expect(previewOf({ dir: true, size: 4096 }, null)).toBe('none')
    expect(previewOf(file(0), null)).toBe('none')
    expect(previewOf(file(10), 'video')).toBe('none')
    expect(previewOf(file(10), 'audio')).toBe('none')
  })
})

describe('textHead', () => {
  const bytes = (s: string) => new TextEncoder().encode(s)
  it('keeps the first lines', () => {
    const many = Array.from({ length: 100 }, (_, i) => `line ${i}`).join('\n')
    const head = textHead(bytes(many), 3)
    expect(head).toBe('line 0\nline 1\nline 2')
  })
  it('reads UTF-8', () => {
    expect(textHead(bytes('xin chào\n'))).toBe('xin chào\n')
  })
  it('calls a file with a NUL byte binary', () => {
    expect(textHead(new Uint8Array([0x7f, 0x45, 0x4c, 0x46, 0, 1]))).toBeNull()
  })
})

describe('mayHoldSecrets', () => {
  it('knows the usual names', () => {
    for (const n of [
      '.env',
      '.env.production',
      'server.key',
      'cert.pem',
      'id_ed25519',
      'aws-credentials',
      '.git-credentials',
      'secrets.yaml',
      '.pgpass',
      '.htpasswd',
    ])
      expect(mayHoldSecrets(n), n).toBe(true)
  })
  // Narrow: a public key, an example file or ordinary text is shown.
  it('leaves the rest alone', () => {
    for (const n of [
      'id_ed25519.pub',
      'CLAUDE.md',
      'environment.ts',
      'keyboard.txt',
      'README.md',
      'deploy.sh',
    ])
      expect(mayHoldSecrets(n), n).toBe(false)
  })
})
