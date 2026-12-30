import { describe, expect, it } from 'vitest'
import { ruPlural } from './ru'

const forms: readonly [string, string, string] = ['сервер', 'сервера', 'серверов']

describe('ruPlural', () => {
  it('takes one for a single thing and for 21, 101', () => {
    for (const n of [1, 21, 101, 1001]) expect(ruPlural(n, forms)).toBe('сервер')
  })

  it('takes few for 2 to 4 and for 22, 103', () => {
    for (const n of [2, 3, 4, 22, 103]) expect(ruPlural(n, forms)).toBe('сервера')
  })

  it('takes many for 0 and 5 to 20, and for 11 to 14 even though they end in 1 to 4', () => {
    for (const n of [0, 5, 9, 11, 12, 13, 14, 20, 25, 111, 1000])
      expect(ruPlural(n, forms)).toBe('серверов')
  })

  it('counts a negative as its size', () => {
    expect(ruPlural(-1, forms)).toBe('сервер')
    expect(ruPlural(-2, forms)).toBe('сервера')
  })
})
