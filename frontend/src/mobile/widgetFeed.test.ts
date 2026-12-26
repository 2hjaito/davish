import { describe, expect, it } from 'vitest'

import { WIDGET_ROWS, widgetRows } from './widgetFeed'

describe('widgetRows', () => {
  it('keeps the first servers in order with their dot and readings', () => {
    const list = ['a', 'b', 'c', 'd', 'e'].map((id) => ({ id, name: id.toUpperCase() }))
    const rows = widgetRows(
      list,
      (id) => (id === 'a' ? 'ok' : 'idle'),
      (id) =>
        id === 'a'
          ? [
              { short: 'CPU', text: '3%' },
              { short: '', text: '1.9 GB' },
            ]
          : [],
    )
    expect(rows).toHaveLength(WIDGET_ROWS)
    expect(rows[0]).toEqual({ name: 'A', tone: 'ok', detail: 'CPU 3% · 1.9 GB' })
    expect(rows[1]).toEqual({ name: 'B', tone: 'idle', detail: '' })
  })
})
