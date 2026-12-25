import { describe, expect, it } from 'vitest'

import { terminalTabs } from './terminalTabs.svelte'

describe('terminalTabs', () => {
  it('lists the tabs of one server across windows, and closes through the window', async () => {
    const closed: string[] = []
    const window = (id: string, serverID: string, tabs: number[]) =>
      terminalTabs.add(id, {
        serverID,
        tabs: () => tabs.map((tabId) => ({ windowId: id, tabId, label: `${id}/${tabId}` })),
        close: (tabId) => {
          closed.push(`${id}/${tabId}`)
          return Promise.resolve()
        },
      })
    const offA = window('w1', 'srv', [1, 2])
    const offB = window('w2', 'srv', [5])
    const offC = window('w3', 'other', [9])

    expect(terminalTabs.of('srv').map((x) => x.label)).toEqual(['w1/1', 'w1/2', 'w2/5'])
    const second = terminalTabs.of('srv')[2]
    if (second) await terminalTabs.close(second)
    expect(closed).toEqual(['w2/5'])

    offB()
    expect(terminalTabs.of('srv').map((x) => x.label)).toEqual(['w1/1', 'w1/2'])
    // A window gone: closing one of its tabs does nothing.
    await terminalTabs.close({ windowId: 'w2', tabId: 5, label: '' })
    expect(closed).toEqual(['w2/5'])
    offA()
    offC()
    expect(terminalTabs.of('srv')).toEqual([])
  })
})
