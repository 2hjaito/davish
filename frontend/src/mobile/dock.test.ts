import { describe, expect, it } from 'vitest'

import { dockFrom, setSlot } from './dock'
import { DOCK_APPS } from './home'

describe('the phone Dock', () => {
  it('is the default Dock when nothing is stored', () => {
    expect(dockFrom(undefined)).toEqual(DOCK_APPS)
    expect(dockFrom('junk')).toEqual(DOCK_APPS)
  })

  it('keeps known apps once and fills up to four', () => {
    expect(dockFrom(['files', 'nope', 'files', 'monitor'])).toEqual([
      'files',
      'monitor',
      'terminal',
      'services',
    ])
  })

  it('swaps when an app already in the Dock is put in another slot', () => {
    expect(setSlot(DOCK_APPS, 0, 'logs')).toEqual(['logs', 'services', 'docker', 'terminal'])
    expect(setSlot(DOCK_APPS, 1, 'files')).toEqual(['terminal', 'files', 'docker', 'logs'])
  })
})
