import { describe, expect, it } from 'vitest'

import { importName } from './importName'

describe('importName', () => {
  it('keeps a key file name ssh would use', () => {
    expect(importName('id_ed25519', [])).toBe('id_ed25519')
    expect(importName('deploy.pem', [])).toBe('deploy')
  })

  it('makes any other name one ~/.ssh accepts', () => {
    expect(importName('my key (1).txt', [])).toBe('my_key__1_')
    expect(importName('..hidden', [])).toBe('hidden')
    expect(importName('known_hosts', [])).toBe('imported_key')
    expect(importName('ключ', [])).toBe('imported_key')
    expect(importName('x'.repeat(100), [])).toHaveLength(60)
  })

  it('adds a number when the name is taken', () => {
    expect(importName('id_ed25519', ['id_ed25519', 'id_ed25519_2'])).toBe('id_ed25519_3')
  })
})
