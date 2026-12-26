import { describe, expect, it } from 'vitest'

import { THRESHOLD, travel } from './pull'

describe('travel', () => {
  it('follows the finger at half speed, never up and never past its end', () => {
    expect(travel(-20)).toBe(0)
    expect(travel(40)).toBe(20)
    expect(travel(1000)).toBe(96)
    expect(travel(2 * THRESHOLD)).toBe(THRESHOLD)
  })
})
