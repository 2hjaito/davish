import { describe, expect, it } from 'vitest'

import {
  buildTree,
  knownChildren,
  matchingRows,
  nameOf,
  parentOf,
  skippedWhy,
  visibleRows,
  withoutPath,
  parentDir,
  uniqueBy,
} from './tree'

const dirs = [
  { path: '/var', size: 100 },
  { path: '/var/lib', size: 70 },
  { path: '/var/log', size: 20 },
  { path: '/var/lib/docker', size: 60 },
  { path: '/home', size: 30 },
]

describe('tree', () => {
  it('splits paths', () => {
    expect(parentOf('/var/lib')).toBe('/var')
    expect(parentOf('/var')).toBe('/')
    expect(nameOf('/var/lib')).toBe('lib')
  })

  it('shows the root children, then expanded folders, largest first', () => {
    const tree = buildTree(dirs, {})
    const rows = visibleRows('/', 130, tree, {}, new Set(['/var']))
    expect(rows.map((r) => [r.path, r.depth, r.parentSize])).toEqual([
      ['/var', 0, 130],
      ['/var/lib', 1, 100],
      ['/var/log', 1, 100],
      ['/home', 0, 130],
    ])
    expect(rows[0]?.hasChildren).toBe(true)
    expect(rows[2]?.hasChildren).toBe(false)
  })

  it('knows children within the overview depth or once measured', () => {
    expect(knownChildren('/', '/var/lib', {})).toBe(true)
    expect(knownChildren('/', '/var/lib/docker', {})).toBe(false)
    const measured = {
      '/var/lib/docker': {
        dir: '/var/lib/docker',
        size: 60,
        partial: false,
        unreadable: [],
        entries: [{ path: '/var/lib/docker/overlay2', size: 55 }],
      },
    }
    expect(knownChildren('/', '/var/lib/docker', measured)).toBe(true)
    const tree = buildTree(dirs, measured)
    const rows = visibleRows(
      '/',
      130,
      tree,
      measured,
      new Set(['/var', '/var/lib', '/var/lib/docker']),
    )
    expect(rows.map((r) => r.path)).toContain('/var/lib/docker/overlay2')
  })

  it('counts depth from a mount that is not /', () => {
    expect(knownChildren('/srv', '/srv/a/b', {})).toBe(true)
    expect(knownChildren('/srv', '/srv/a/b/c', {})).toBe(false)
  })

  it('finds folders by name for the search box', () => {
    const rows = matchingRows('/', buildTree(dirs, {}), 'LI')
    expect(rows.map((r) => r.path)).toEqual(['/var/lib'])
  })
})

describe('withoutPath', () => {
  it('drops the path and takes its size off the folders above and the disk', () => {
    const o = {
      mount: { path: '/', total: 200, used: 150 },
      measured: 130,
      dirs,
      files: [{ path: '/var/lib/docker/x.log', size: 40 }],
      unreadable: [],
      deleted: [],
      unmeasured: 20,
      root: false,
      partial: false,
      sudoMeasure: '',
      askSudo: false,
    }
    const got = withoutPath(o, '/var/lib/docker', 60)
    expect(got.mount.used).toBe(90)
    expect(got.measured).toBe(70)
    expect(got.files).toEqual([])
    expect(got.dirs).toEqual([
      { path: '/var', size: 40 },
      { path: '/var/lib', size: 10 },
      { path: '/var/log', size: 20 },
      { path: '/home', size: 30 },
    ])
  })
})

describe('parentDir', () => {
  it('goes one folder up, and stays put at the top', () => {
    expect(parentDir('/var/lib/docker')).toBe('/var/lib')
    expect(parentDir('/var')).toBe('/')
    expect(parentDir('/')).toBe('/')
    // A trailing slash is not a folder of its own.
    expect(parentDir('/srv/photos/')).toBe('/srv')
  })
})

describe('a Usage that arrived without entries', () => {
  it('is read as an empty folder instead of throwing', () => {
    // A scan that timed out can hand back no entries at all; a throw here used
    // to take the whole Disk pane down, map included (#679).
    const broken = { dir: '/var/lib/containerd', size: 22 << 30, partial: true } as never
    const tree = buildTree([{ path: '/var', size: 30 << 30 }], {
      '/var/lib/containerd': broken,
    })
    expect(tree.get('/')?.map((e) => e.path)).toEqual(['/var'])
    expect(tree.get('/var')).toBeUndefined()
  })
})

describe('a mount that was not measured at all', () => {
  const d = { skippedWindows: 'a Windows drive', skippedOther: 'not a filesystem of the system' }

  it('names the Windows drive WSL attaches', () => {
    // A Windows disk at /mnt/c is not walked from inside the distribution: the
    // pane says so instead of hatching a disk as "not measured" (#705).
    expect(skippedWhy('windows-drive', d)).toBe(d.skippedWindows)
  })

  it('still says something for a reason this build does not know', () => {
    expect(skippedWhy('some newer reason', d)).toBe(d.skippedOther)
  })
})

describe('uniqueBy', () => {
  it('keeps the first of each key, in order', () => {
    const list = [
      { path: '/a', n: 1 },
      { path: '/b', n: 2 },
      { path: '/a', n: 3 },
    ]
    expect(uniqueBy(list, (x) => x.path)).toEqual([
      { path: '/a', n: 1 },
      { path: '/b', n: 2 },
    ])
  })

  it('leaves a list without repeats as it was', () => {
    const list = [{ path: '/x' }, { path: '/y' }]
    expect(uniqueBy(list, (x) => x.path)).toEqual(list)
  })
})
