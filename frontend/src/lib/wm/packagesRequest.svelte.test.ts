import { beforeEach, describe, expect, it } from 'vitest'

import { openPackagesUpdates, selectRequests } from './intents.svelte'
import { wm } from './windowManager.svelte'
import { wanted } from '../../apps/packages/section'

const opts = { title: 'T', size: { w: 400, h: 300 } }

describe('a security alert opening Packages', () => {
  beforeEach(() => {
    wm.windows = []
    selectRequests.list = []
  })

  // The card's "3 security updates pending" line: one click, and the window it
  // opens shows the Updates section, not the program list it showed before.
  it('opens the window there and asks for its Updates section', () => {
    const win = wm.open('packages', 's1', opts)
    openPackagesUpdates('s1')

    const req = selectRequests.take('packages', 's1')
    expect(req?.filter).toBe('updates')
    expect(wanted(req!).filter).toBe('updates')
    // Nothing to select: the section is what was asked for.
    expect(wanted(req!).key).toBeNull()
    expect(wm.visible('s1').map((w) => w.id)).toEqual([win.id])
  })

  it('opens a window when the app has none', () => {
    openPackagesUpdates('s2')
    expect(wm.visible('s2').map((w) => w.appId)).toEqual(['packages'])
  })

  // Spotlight's request names a program, and a program is in Apps.
  it('still shows a named program in Apps', () => {
    expect(wanted({ appId: 'packages', serverID: 's1', key: 'nginx' })).toEqual({
      filter: 'apps',
      key: 'nginx',
    })
  })
})
