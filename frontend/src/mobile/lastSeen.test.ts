import { describe, expect, it } from 'vitest'

import { remember } from './lastSeen'
import type { WidgetRow } from './widgetFeed'

const row = (id: string, readings: WidgetRow['readings']): WidgetRow => ({
  id,
  name: id,
  tone: 'ok',
  detail: '',
  readings,
})

describe('remember', () => {
  const cpu = [{ label: 'CPU', value: '3%' }]

  it('takes the readings a server has now, with the time', () => {
    expect(remember({}, [row('a', cpu)], 5)).toEqual({ a: { at: 5, readings: cpu } })
  })

  it('keeps the last readings of a server that has none now', () => {
    const prev = { a: { at: 5, readings: cpu } }
    expect(remember(prev, [row('a', [])], 9)).toEqual(prev)
  })

  it('drops a server that is gone', () => {
    const prev = { a: { at: 5, readings: cpu }, b: { at: 5, readings: cpu } }
    expect(remember(prev, [row('a', [])], 9)).toEqual({ a: prev.a })
  })

  it('has nothing for a server never read', () => {
    expect(remember({}, [row('a', [])], 9)).toEqual({})
  })
})
