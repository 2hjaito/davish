import { describe, expect, it } from 'vitest'

import { statusCard } from './statusImage'

describe('statusCard', () => {
  it('keeps the name, the dot and up to six readings, and no address', () => {
    const readings = Array.from({ length: 8 }, (_, i) => ({
      label: `L${i}`,
      hero: i === 0 ? '' : `${i}%`,
      text: `t${i}`,
    }))
    const card = statusCard(
      'web-1',
      'ok',
      readings,
      new Date(Date.UTC(2026, 11, 26, 4, 25)),
      'en-US',
    )
    expect(card.name).toBe('web-1')
    expect(card.tone).toBe('ok')
    expect(card.rows).toHaveLength(6)
    expect(card.rows[0]).toEqual({ label: 'L0', value: 't0' })
    expect(card.rows[1]).toEqual({ label: 'L1', value: '1%' })
    expect(card.time).toMatch(/2026/)
    expect(JSON.stringify(card)).not.toMatch(/\d+\.\d+\.\d+\.\d+/)
  })
})
