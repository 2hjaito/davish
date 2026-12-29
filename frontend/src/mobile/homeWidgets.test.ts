import { describe, expect, it } from 'vitest'

import { widgetPagesFrom, withoutPage } from './homeWidgets.svelte'

describe('widget pages', () => {
  it('reads known kinds on whole page numbers, the first page left out', () => {
    expect(
      widgetPagesFrom({ disk: 2, docker: 1.5, monitor: 0, nope: 1, services: '1', cron: -1 }),
    ).toEqual({ disk: 2 })
    expect(widgetPagesFrom(null)).toEqual({})
    expect(widgetPagesFrom(['disk'])).toEqual({})
  })

  it('caps a page number past any home screen', () => {
    expect(widgetPagesFrom({ disk: 999 })).toEqual({ disk: 32 })
  })

  it('moves the widgets after a page that went up by one', () => {
    expect(withoutPage({ disk: 3, docker: 1, services: 2 }, 2)).toEqual({
      disk: 2,
      docker: 1,
      services: 0,
    })
  })
})
