import { afterEach, describe, expect, it, vi } from 'vitest'

import type { Entry, EntryKind, FolderSizes } from '../../lib/api/files'
import { t } from '../../lib/i18n'
import { FolderMeasure, MEASURE_DELAY_MS } from './folderMeasure.svelte'

const entry = (name: string, kind: EntryKind): Entry => ({
  name,
  path: '/srv/' + name,
  kind,
  dir: kind === 'dir',
  size: 1,
  mode: '',
  perm: 0,
  modTime: 0,
  uid: 0,
  gid: 0,
})

const folders = [entry('apps', 'dir'), entry('a.txt', 'file')]
const sizes = (size: number): FolderSizes => ({
  folders: [{ path: '/srv/apps', size, atLeast: false }],
  locked: [],
  partial: false,
})

/** A server whose answers come when the test says so. */
function server(delay = 0) {
  const asked: {
    dir: string
    token: string
    answer: (s: FolderSizes) => void
    refuse: (e: unknown) => void
  }[] = []
  const cancelled: string[] = []
  const measure = new FolderMeasure(
    {
      measure: (_id, dir, token) =>
        new Promise((answer, refuse) => asked.push({ dir, token, answer, refuse })),
      cancel: (token) => cancelled.push(token),
    },
    delay,
  )
  return { asked, cancelled, measure }
}

const settled = () => new Promise((r) => setTimeout(r))

describe('FolderMeasure', () => {
  it('is off, then pending, then done', async () => {
    const { asked, cancelled, measure } = server()
    expect(measure.current).toEqual({ state: 'off' })
    measure.start('s1', '/srv', folders)
    expect(measure.current).toEqual({ state: 'pending' })
    expect(asked[0]?.dir).toBe('/srv')
    asked[0]?.answer(sizes(5))
    await settled()
    expect(measure.current).toEqual({ state: 'done', dir: '/srv', sizes: sizes(5) })
    // What has finished has nothing left to cancel.
    measure.stop()
    expect(cancelled).toEqual([])
  })

  it('asks nothing of the server for a folder without subfolders', () => {
    const { asked, measure } = server()
    measure.start('s1', '/srv', [entry('a.txt', 'file'), entry('current', 'link')])
    expect(asked).toEqual([])
    expect(measure.current).toEqual({
      state: 'done',
      dir: '/srv',
      sizes: { folders: [], locked: [], partial: false },
    })
  })

  it('cancels the folder left behind and ignores its late answer', async () => {
    const { asked, cancelled, measure } = server()
    measure.start('s1', '/srv', folders)
    measure.start('s1', '/var', folders)
    expect(cancelled).toEqual([asked[0]?.token])
    asked[0]?.answer(sizes(5))
    await settled()
    expect(measure.current).toEqual({ state: 'pending' })
    asked[1]?.answer(sizes(7))
    await settled()
    expect(measure.current).toEqual({ state: 'done', dir: '/var', sizes: sizes(7) })
  })

  it('ignores the error a cancel comes back with', async () => {
    const { asked, measure } = server()
    measure.start('s1', '/srv', folders)
    measure.start('s1', '/var', folders)
    asked[0]?.refuse(new Error('context canceled'))
    await settled()
    expect(measure.current).toEqual({ state: 'pending' })
  })

  it('keeps what the server said when it cannot measure', async () => {
    const { asked, measure } = server()
    measure.start('s1', '/srv', folders)
    asked[0]?.refuse({ code: 'CMD_FAILED', message: 'du: unrecognized option: 0' })
    await settled()
    expect(measure.current).toEqual({ state: 'failed', message: 'du: unrecognized option: 0' })
  })

  it('says a lost connection in the words of the app', async () => {
    const { asked, measure } = server()
    measure.start('s1', '/srv', folders)
    asked[0]?.refuse({ code: 'CONN_NOT_CONNECTED', message: 'cannot open a session' })
    await settled()
    expect(measure.current).toEqual({ state: 'failed', message: t.errors.CONN_NOT_CONNECTED })
  })

  it('stops with the state it is given', async () => {
    const { asked, cancelled, measure } = server()
    measure.stop()
    expect(cancelled).toEqual([])
    measure.start('s1', '/srv', folders)
    measure.stop({ state: 'sftpOnly' })
    expect(cancelled).toEqual([asked[0]?.token])
    asked[0]?.answer(sizes(5))
    await settled()
    expect(measure.current).toEqual({ state: 'sftpOnly' })
  })
})

describe('FolderMeasure, waiting before it measures', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('measures a folder only once it has stayed on screen', () => {
    vi.useFakeTimers()
    const { asked, measure } = server(MEASURE_DELAY_MS)
    measure.start('s1', '/srv', folders)
    expect(measure.current).toEqual({ state: 'pending' })
    vi.advanceTimersByTime(MEASURE_DELAY_MS - 1)
    expect(asked).toEqual([])
    vi.advanceTimersByTime(1)
    expect(asked.map((a) => a.dir)).toEqual(['/srv'])
  })

  // Each du holds an SSH session until it notices the cancel; passing
  // through folders must not start one per folder.
  it('starts nothing for the folders passed through quickly', () => {
    vi.useFakeTimers()
    const { asked, cancelled, measure } = server(MEASURE_DELAY_MS)
    for (const dir of ['/a', '/b', '/c', '/d']) {
      measure.start('s1', dir, folders)
      vi.advanceTimersByTime(MEASURE_DELAY_MS / 2)
    }
    vi.advanceTimersByTime(MEASURE_DELAY_MS)
    expect(asked.map((a) => a.dir)).toEqual(['/d'])
    expect(cancelled).toEqual([])
  })

  it('starts nothing when stopped while it waits', () => {
    vi.useFakeTimers()
    const { asked, measure } = server(MEASURE_DELAY_MS)
    measure.start('s1', '/srv', folders)
    measure.stop()
    vi.advanceTimersByTime(MEASURE_DELAY_MS * 2)
    expect(asked).toEqual([])
    expect(measure.current).toEqual({ state: 'off' })
  })
})
