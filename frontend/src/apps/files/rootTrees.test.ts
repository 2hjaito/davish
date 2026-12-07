import { describe, expect, it, vi } from 'vitest'

import type { Entry } from '../../lib/api/files'
import {
  folderOpensAt,
  insideAny,
  listUnder,
  rootListing,
  type SudoIO,
  type TreeIO,
} from './rootTrees'

const entry = (name: string): Entry => ({
  name,
  path: '/x/' + name,
  kind: 'file',
  dir: false,
  size: 0,
  mode: '',
  perm: 0,
  modTime: 0,
  uid: 0,
  gid: 0,
})

const userEntries = [entry('as-user')]
const rootEntries = [entry('as-root')]
const refused = { code: 'FS_PERMISSION_DENIED', message: 'denied' }

/** The usual listing does what list says; the root one returns rootEntries. */
function fakeIO(
  list: () => Promise<Entry[]>,
  listAsRoot: () => Promise<Entry[] | null> = () => Promise.resolve(rootEntries),
) {
  return { list: vi.fn(list), listAsRoot: vi.fn(listAsRoot) } satisfies TreeIO
}

describe('insideAny', () => {
  it('covers the folder itself and what is below it', () => {
    expect(insideAny('/root', ['/root'])).toBe(true)
    expect(insideAny('/root/.ssh/keys', ['/root'])).toBe(true)
  })

  it('does not cover a folder that only shares the prefix', () => {
    expect(insideAny('/rootfs', ['/root'])).toBe(false)
  })

  it('covers everything once / is confirmed', () => {
    expect(insideAny('/var/lib/docker', ['/'])).toBe(true)
  })

  it('covers nothing before a confirmation', () => {
    expect(insideAny('/root', [])).toBe(false)
  })
})

describe('listUnder', () => {
  it('lists the usual way when allowed, even inside a confirmed folder', async () => {
    const io = fakeIO(() => Promise.resolve(userEntries))
    expect(await listUnder('/root/link', ['/root'], io)).toEqual(userEntries)
    expect(io.listAsRoot).not.toHaveBeenCalled()
  })

  it('lists as root when refused inside a confirmed folder', async () => {
    const io = fakeIO(() => Promise.reject(refused))
    expect(await listUnder('/root/.ssh', ['/root'], io)).toEqual(rootEntries)
    expect(io.listAsRoot).toHaveBeenCalledWith('/root/.ssh')
  })

  it('keeps the refusal outside every confirmed folder', async () => {
    const io = fakeIO(() => Promise.reject(refused))
    await expect(listUnder('/rootfs', ['/root'], io)).rejects.toBe(refused)
    expect(io.listAsRoot).not.toHaveBeenCalled()
  })

  it('does not retry other errors as root', async () => {
    const gone = { code: 'NOT_FOUND', message: 'gone' }
    const io = fakeIO(() => Promise.reject(gone))
    await expect(listUnder('/root/gone', ['/root'], io)).rejects.toBe(gone)
    expect(io.listAsRoot).not.toHaveBeenCalled()
  })

  it('keeps the refusal when the password prompt is cancelled', async () => {
    const io = fakeIO(
      () => Promise.reject(refused),
      () => Promise.resolve(null),
    )
    await expect(listUnder('/root/.ssh', ['/root'], io)).rejects.toBe(refused)
  })

  it('reports a failed root listing as it is', async () => {
    const noSudo = { code: 'CMD_NEEDS_ROOT', message: 'no sudo' }
    const io = fakeIO(
      () => Promise.reject(refused),
      () => Promise.reject(noSudo),
    )
    await expect(listUnder('/root/.ssh', ['/root'], io)).rejects.toBe(noSudo)
  })
})

describe('rootListing', () => {
  const gone = { code: 'SUDO_PASSWORD_REQUIRED', message: 'no password' }

  /** withSudo as the prompt runs it: act, and act again once answered (true). */
  function fakeSudo(list: () => Promise<Entry[]>, answer = true) {
    return {
      command: vi.fn((dir: string) => Promise.resolve('sudo find ' + dir)),
      list: vi.fn(list),
      withSudo: vi.fn(async (_command: string, act: () => Promise<unknown>) => {
        if (!answer) return false
        await act()
        return true
      }),
    } satisfies SudoIO
  }

  it('goes through the password prompt when the user asked for the folder', async () => {
    const io = fakeSudo(() => Promise.resolve(rootEntries))
    expect(await rootListing(io, true)('/root/a')).toEqual(rootEntries)
    expect(io.withSudo).toHaveBeenCalledWith('sudo find /root/a', expect.any(Function))
  })

  it('gives null when the password prompt is cancelled', async () => {
    const io = fakeSudo(() => Promise.resolve(rootEntries), false)
    expect(await rootListing(io, true)('/root/a')).toBeNull()
  })

  it('never opens the password prompt for a reload nobody asked for', async () => {
    const io = fakeSudo(() => Promise.reject(gone))
    await expect(rootListing(io, false)('/root/a')).rejects.toBe(gone)
    expect(io.withSudo).not.toHaveBeenCalled()
  })

  it('still lists as root in a reload while the password is kept', async () => {
    const io = fakeSudo(() => Promise.resolve(rootEntries))
    expect(await rootListing(io, false)('/root/a')).toEqual(rootEntries)
    expect(io.withSudo).not.toHaveBeenCalled()
  })
})

describe('folderOpensAt', () => {
  /** A link to a folder in /root, as a root listing gives it. */
  const link = (target: string): Entry => ({
    ...entry('etc-link'),
    path: '/root/etc-link',
    kind: 'link',
    dir: true,
    target,
  })

  it('opens a link listed as root where it points', () => {
    expect(folderOpensAt(link('/etc'), true)).toBe('/etc')
  })

  it('reads a relative link from the folder that holds it', () => {
    expect(folderOpensAt(link('backups/daily'), true)).toBe('/root/backups/daily')
    expect(folderOpensAt(link('../srv/./www/'), true)).toBe('/srv/www')
  })

  it('stops at / however far a link climbs', () => {
    expect(folderOpensAt(link('../../../etc'), true)).toBe('/etc')
    expect(folderOpensAt(link('//'), true)).toBe('/')
  })

  it('leaves a link listed the usual way at its own path', () => {
    expect(folderOpensAt(link('/etc'), false)).toBe('/root/etc-link')
  })

  it('opens a folder that is no link at its own path', () => {
    const dir: Entry = { ...entry('.ssh'), path: '/root/.ssh', kind: 'dir', dir: true }
    expect(folderOpensAt(dir, true)).toBe('/root/.ssh')
  })

  it('opens a link whose target is unknown at its own path', () => {
    expect(folderOpensAt({ ...link(''), target: undefined }, true)).toBe('/root/etc-link')
    expect(folderOpensAt(link(''), true)).toBe('/root/etc-link')
  })
})
