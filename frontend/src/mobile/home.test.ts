import { describe, expect, it } from 'vitest'

import { apps } from '../apps/registry'
import {
  appsFor,
  rowsThatFit,
  shownPages,
  spreadGap,
  DOCK_APPS,
  gridIds,
  isSwipe,
  isSwipeUp,
  PHONE_APP_IDS,
  swipeTarget,
  widgetsFor,
} from './home'

const ids = (list: { id: string }[]) => list.map((a) => a.id)

describe('the phone home screen', () => {
  it('docks the four on-call apps of a Linux server, in order', () => {
    expect(ids(appsFor(apps, DOCK_APPS, 'linux', 'ssh'))).toEqual([
      'terminal',
      'services',
      'docker',
      'logs',
    ])
  })

  it('keeps the home screen to one page of apps', () => {
    const grid = ids(appsFor(apps, gridIds('ssh'), 'linux', 'ssh'))
    expect(grid).toEqual([
      'servers',
      'files',
      'snippets',
      'browser',
      'monitor',
      'disk',
      'cron',
      'ports',
      'security',
      'nginx',
      'database',
      'packages',
      'audit',
      'keys',
      'settings',
    ])
  })

  it('has every other phone app in the library, none of the desktop-only ones', () => {
    for (const id of ['git', 'deploy', 'editor', 'transfers', 'ollama', 'widgets'])
      expect(PHONE_APP_IDS).toContain(id)
    for (const id of ['assistant', 'viewer']) expect(PHONE_APP_IDS).not.toContain(id)
    expect(new Set(PHONE_APP_IDS).size).toBe(PHONE_APP_IDS.length)
  })

  it('opens the library on an upward swipe only', () => {
    expect(isSwipeUp(5, -120)).toBe(true)
    expect(isSwipeUp(0, 120)).toBe(false)
    expect(isSwipeUp(100, -80)).toBe(false)
    expect(isSwipeUp(0, -30)).toBe(false)
  })

  it('gives an SFTP-only server Files and nothing that needs a shell', () => {
    expect(ids(appsFor(apps, DOCK_APPS, 'linux', 'sftp'))).toEqual([])
    expect(ids(appsFor(apps, gridIds('sftp'), 'linux', 'sftp'))).toEqual(['files'])
    expect(widgetsFor('linux', 'sftp')).toEqual([])
  })

  it('shows the four widgets on a Linux server', () => {
    expect(widgetsFor('linux', 'ssh')).toEqual(['monitor', 'services', 'disk', 'docker'])
  })
})

describe('swipeTarget', () => {
  const order = ['a', 'b', 'c']
  it('goes to the next or previous server and stops at the ends', () => {
    expect(swipeTarget(order, 'b', 1)).toBe('c')
    expect(swipeTarget(order, 'b', -1)).toBe('a')
    expect(swipeTarget(order, 'c', 1)).toBeNull()
    expect(swipeTarget(order, 'a', -1)).toBeNull()
    expect(swipeTarget(order, 'x', 1)).toBeNull()
  })

  it('takes only a clear sideways move as a swipe', () => {
    expect(isSwipe(80, 10)).toBe(true)
    expect(isSwipe(-80, 30)).toBe(true)
    expect(isSwipe(40, 0)).toBe(false)
    expect(isSwipe(80, 50)).toBe(false)
  })
})

describe('shownPages', () => {
  const page = (n: number, from = 0) => Array.from({ length: n }, (_, i) => from + i)

  it('keeps pages that fit as they are', () => {
    expect(shownPages([page(12), page(20)], 16, 24)).toEqual([
      { page: 0, apps: page(12) },
      { page: 1, apps: page(20) },
    ])
  })

  it('moves what a short screen cannot show onto a page after, of the same stored page', () => {
    // Three rows of four fit under the widgets, five rows on the others.
    expect(shownPages([page(15), page(22, 100)], 12, 20)).toEqual([
      { page: 0, apps: page(12) },
      { page: 0, apps: page(3, 12) },
      { page: 1, apps: page(20, 100) },
      { page: 1, apps: page(2, 120) },
    ])
  })

  it('shows everything on one page per stored page before measuring', () => {
    expect(shownPages([page(16)], Infinity, Infinity)).toEqual([{ page: 0, apps: page(16) }])
  })

  it('keeps an empty page (the one arranging adds)', () => {
    expect(shownPages([page(4), []], 12, 20)).toEqual([
      { page: 0, apps: page(4) },
      { page: 1, apps: [] },
    ])
  })

  it('never makes a page of nothing out of a page with no room', () => {
    expect(shownPages([page(3)], 0, 0)).toEqual([
      { page: 0, apps: [0] },
      { page: 0, apps: [1] },
      { page: 0, apps: [2] },
    ])
  })
})

describe('rowsThatFit', () => {
  it('counts whole rows with the gap between them', () => {
    // 4 rows of 72 with 18 between take 342.
    expect(rowsThatFit(342, 72, 18)).toBe(4)
    expect(rowsThatFit(341, 72, 18)).toBe(3)
  })

  it('is at least one row, and unlimited before a row is measured', () => {
    expect(rowsThatFit(10, 72, 18)).toBe(1)
    expect(rowsThatFit(500, 0, 18)).toBe(Infinity)
  })
})

describe('spreadGap', () => {
  it('shares the empty strip under the last row between the rows', () => {
    // 3 rows of 72 in 300: 84 left for two gaps, 42 each, capped at 34.
    expect(spreadGap(300, 72, 18, 34, 3)).toBe(34)
    // In 270 the rows take 216 and leave 54 for two gaps: 27 each.
    expect(spreadGap(270, 72, 18, 34, 3)).toBe(27)
  })

  it('keeps the plain gap when nothing is left, or for one row', () => {
    expect(spreadGap(252, 72, 18, 34, 3)).toBe(18)
    expect(spreadGap(100, 72, 18, 34, 1)).toBe(18)
    expect(spreadGap(500, 72, 18, 34, Infinity)).toBe(18)
  })

  it('never shrinks below the gap when the spread height is less than the rows need', () => {
    // Four rows decided over a taller page, spread over one without the dots.
    expect(spreadGap(360, 82, 18, 26, 4)).toBe(18)
  })
})

describe('shownPages with widgets on a later page', () => {
  const page = (n: number, from = 0) => Array.from({ length: n }, (_, i) => from + i)

  it('fits fewer apps at the start of the page that has the widgets', () => {
    const head = (p: number) => (p === 1 ? 8 : 24)
    expect(shownPages([page(4), page(12, 4)], head, 24)).toEqual([
      { page: 0, apps: page(4) },
      { page: 1, apps: page(8, 4) },
      { page: 1, apps: page(4, 12) },
    ])
  })

  it('shows a page with widgets and no apps', () => {
    expect(shownPages([page(4), []], () => 8, 24)).toEqual([
      { page: 0, apps: page(4) },
      { page: 1, apps: [] },
    ])
  })
})

describe('the phone app library', () => {
  // Kept by hand, so a new app is easy to forget: Users came with M76 (and
  // Access moved into it) and the phone had no way to open it.
  const DESKTOP_ONLY = ['assistant', 'viewer']

  it('has every app the desktop shows, and no hidden one', () => {
    const missing = apps
      .filter((a) => !a.hidden && !DESKTOP_ONLY.includes(a.id) && !PHONE_APP_IDS.includes(a.id))
      .map((a) => a.id)
    expect(missing).toEqual([])
    const hidden = PHONE_APP_IDS.filter((id) => apps.find((a) => a.id === id)?.hidden)
    expect(hidden).toEqual([])
  })
})
