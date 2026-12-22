import { beforeEach, describe, expect, it } from 'vitest'

import {
  filesFolders,
  filesRequests,
  logsRequests,
  openFilesAt,
  openLogs,
  openTerminalAt,
  seedNewWindow,
  terminalRequests,
} from './intents.svelte'
import { wm } from './windowManager.svelte'

const opts = { title: 'T', size: { w: 400, h: 300 } }

describe('requests to an app with several windows (#557)', () => {
  beforeEach(() => {
    wm.windows = []
    wm.allowMany(() => true)
    filesRequests.list = []
    terminalRequests.list = []
    logsRequests.list = []
    for (const k of Object.keys(filesFolders)) delete filesFolders[k]
  })

  it('go to the front window only, so two windows never both take one', () => {
    const a = wm.open('files', 's1', opts)
    const b = wm.openNew('files', 's1', opts)!
    openFilesAt('s1', '/etc')
    expect(filesRequests.waiting(a)).toBe(false)
    expect(filesRequests.take(a)).toEqual([])
    expect(filesRequests.take(b).map((r) => r.path)).toEqual(['/etc'])
    expect(filesRequests.list).toEqual([])
  })

  it('follow the window the user brought forward', () => {
    const a = wm.open('terminal', 's1', opts)
    wm.openNew('terminal', 's1', opts)
    wm.focus(a.id)
    openTerminalAt('s1', '/srv')
    expect(terminalRequests.take(a).map((r) => r.dir)).toEqual(['/srv'])
  })

  it('open a window when the app has none and send it there', () => {
    openLogs('s1', { kind: 'journal', target: 'nginx' })
    const [win] = wm.visible('s1')
    expect(win?.appId).toBe('logs')
    expect(logsRequests.take(win!).map((r) => r.source.target)).toEqual(['nginx'])
  })

  it('leave other servers alone', () => {
    const other = wm.open('files', 's2', opts)
    openFilesAt('s1', '/etc')
    expect(filesRequests.take(other)).toEqual([])
    expect(filesRequests.list).toHaveLength(1)
  })

  it('start a new Files window in the folder of the one it opened beside', () => {
    const a = wm.open('files', 's1', opts)
    filesFolders[a.id] = '/var/www'
    const b = wm.openNew('files', 's1', opts)!
    seedNewWindow(a, b)
    expect(filesRequests.take(a)).toEqual([])
    expect(filesRequests.take(b).map((r) => r.path)).toEqual(['/var/www'])
  })

  it('start other new windows as they always do', () => {
    const a = wm.open('terminal', 's1', opts)
    const b = wm.openNew('terminal', 's1', opts)!
    seedNewWindow(a, b)
    expect(terminalRequests.list).toEqual([])
    expect(filesRequests.list).toEqual([])
  })
})
