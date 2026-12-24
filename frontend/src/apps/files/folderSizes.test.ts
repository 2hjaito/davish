import { describe, expect, it } from 'vitest'

import type { Entry, EntryKind, FolderSizes } from '../../lib/api/files'
import { type Measured, selectionSize, sizeCells } from './folderSizes'

const entry = (name: string, kind: EntryKind, size = 0, dir = kind === 'dir'): Entry => ({
  name,
  path: '/srv/' + name,
  kind,
  dir,
  size,
  mode: '',
  perm: 0,
  modTime: 0,
  uid: 0,
  gid: 0,
})

const file = entry('notes.txt', 'file', 2048)
const apps = entry('apps', 'dir', 4096)
const linked = entry('current', 'link', 11, true)

const done = (sizes: Partial<FolderSizes>): Measured => ({
  state: 'done',
  dir: '/srv',
  sizes: { folders: [], locked: [], partial: false, ...sizes },
})
const failed: Measured = { state: 'failed', message: 'du: unrecognized option: 0' }
const none = (why: string | null) => ({ kind: 'none', why })

describe('sizeCells', () => {
  it('shows a file as it is, whatever was measured', () => {
    for (const m of [{ state: 'off' }, { state: 'pending' }, failed, done({})] as Measured[])
      expect(sizeCells(m)(file)).toEqual({ kind: 'bytes', bytes: 2048, atLeast: false })
  })

  it('says why a folder has no size yet or at all', () => {
    expect(sizeCells({ state: 'off' })(apps)).toEqual(none(null))
    expect(sizeCells({ state: 'sftpOnly' })(apps)).toEqual(none('sftpOnly'))
    expect(sizeCells({ state: 'pending' })(apps)).toEqual({ kind: 'pending' })
    expect(sizeCells(failed)(apps)).toEqual(none('failed'))
  })

  it('never measures a link to a folder', () => {
    expect(sizeCells({ state: 'off' })(linked)).toEqual(none(null))
    for (const m of [{ state: 'pending' }, failed, done({ partial: true })] as Measured[])
      expect(sizeCells(m)(linked)).toEqual(none('link'))
  })

  it('shows what was measured, never the 4096 of the folder itself', () => {
    const cell = sizeCells(
      done({ folders: [{ path: '/srv/apps', size: 1_400_000, atLeast: true }] }),
    )
    expect(cell(apps)).toEqual({ kind: 'bytes', bytes: 1_400_000, atLeast: true })
  })

  it('shows an empty folder as 0 bytes, not as unknown', () => {
    const cell = sizeCells(done({ folders: [{ path: '/srv/apps', size: 0, atLeast: false }] }))
    expect(cell(apps)).toEqual({ kind: 'bytes', bytes: 0, atLeast: false })
  })

  it('tells locked, out of time and another disk apart', () => {
    expect(sizeCells(done({ locked: ['/srv/apps'] }))(apps)).toEqual(none('locked'))
    // The folder on screen was refused itself: listed as root, measured as the user.
    expect(sizeCells(done({ locked: ['/srv'] }))(apps)).toEqual(none('locked'))
    expect(sizeCells(done({ partial: true }))(apps)).toEqual(none('timeout'))
    expect(sizeCells(done({}))(apps)).toEqual(none('otherDisk'))
  })
})

describe('selectionSize', () => {
  const logs = entry('logs', 'dir', 4096)

  it('adds files and measured folders', () => {
    const cell = sizeCells(done({ folders: [{ path: '/srv/apps', size: 1000, atLeast: false }] }))
    expect(selectionSize([file, apps], cell)).toEqual({ bytes: 3048, atLeast: false })
  })

  it('is at least the sum when a folder is not fully known', () => {
    const cell = sizeCells(done({ folders: [{ path: '/srv/apps', size: 1000, atLeast: true }] }))
    expect(selectionSize([file, apps], cell)).toEqual({ bytes: 3048, atLeast: true })
    expect(selectionSize([file, logs], cell)).toEqual({ bytes: 2048, atLeast: true })
    expect(selectionSize([file, apps], sizeCells({ state: 'pending' }))).toEqual({
      bytes: 2048,
      atLeast: true,
    })
  })

  it('leaves links out', () => {
    expect(selectionSize([file, linked], sizeCells(done({})))).toEqual({
      bytes: 2048,
      atLeast: false,
    })
  })

  it('counts only files with the setting off, as before', () => {
    expect(selectionSize([file, apps], sizeCells({ state: 'off' }))).toEqual({
      bytes: 2048,
      atLeast: false,
    })
  })
})
