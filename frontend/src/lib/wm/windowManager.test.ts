import { beforeEach, describe, expect, it } from 'vitest'

import { WindowManager } from './windowManager.svelte'

const opts = { title: 'T', size: { w: 400, h: 300 } }

describe('WindowManager', () => {
  let wm: WindowManager

  beforeEach(() => {
    wm = new WindowManager()
  })

  it('focuses the newest window', () => {
    const a = wm.open('terminal', 's1', opts)
    const b = wm.open('files', 's1', opts)
    expect(wm.focused('s1')?.id).toBe(b.id)
    wm.focus(a.id)
    expect(wm.focused('s1')?.id).toBe(a.id)
  })

  it('keeps workspaces separate', () => {
    wm.open('terminal', 's1', opts)
    wm.open('files', 's2', opts)
    expect(wm.visible('s1').map((w) => w.appId)).toEqual(['terminal'])
    expect(wm.isOpen('files', 's1')).toBe(false)
  })

  it('toggles an app from the Dock: opens, hides when in front, shows again', () => {
    // Closed: opens.
    expect(wm.toggleApp('terminal', 's1', opts)).toBe(true)
    const term = wm.front('terminal', 's1')!
    const second = wm.openNew('terminal', 's1', opts)
    const files = wm.open('files', 's1', opts)
    // Open but behind another app: comes to the front, nothing minimized.
    expect(wm.toggleApp('terminal', 's1', opts)).toBe(false)
    expect(wm.focused('s1')?.appId).toBe('terminal')
    expect(files.minimized).toBe(false)
    // In front: every window of it hides; the other app stays and is in front.
    wm.toggleApp('terminal', 's1', opts)
    expect(term.minimized && (second?.minimized ?? true)).toBe(true)
    expect(wm.focused('s1')?.id).toBe(files.id)
    // All hidden: all come back, and it is in front again.
    wm.toggleApp('terminal', 's1', opts)
    expect(term.minimized || (second?.minimized ?? false)).toBe(false)
    expect(wm.focused('s1')?.appId).toBe('terminal')
    // Another server's windows are left alone.
    const other = wm.open('terminal', 's2', opts)
    wm.toggleApp('terminal', 's1', opts)
    expect(other.minimized).toBe(false)
  })

  it('reuses an existing window instead of opening a second one', () => {
    expect(wm.openOrFocus('terminal', 's1', opts)).toBe(true)
    expect(wm.openOrFocus('terminal', 's1', opts)).toBe(false)
    expect(wm.windows).toHaveLength(1)
  })

  it('skips minimized windows when finding focus and restores on focus', () => {
    const a = wm.open('terminal', 's1', opts)
    const b = wm.open('files', 's1', opts)
    wm.minimize(b.id)
    expect(wm.focused('s1')?.id).toBe(a.id)
    wm.focus(b.id)
    expect(wm.windows.find((w) => w.id === b.id)?.minimized).toBe(false)
  })

  it('maximizes to the work area and back', () => {
    const a = wm.open('terminal', 's1', opts)
    wm.toggleMaximize(a.id)
    expect(wm.frame(wm.windows[0]!)).toEqual(wm.area)
    wm.toggleMaximize(a.id)
    expect(wm.frame(wm.windows[0]!)).toEqual(a.rect)
  })

  it('keeps a window on screen while the work area is smaller, without losing its place', () => {
    const a = wm.open('terminal', 's1', opts)
    wm.setRect(a.id, { x: 900, y: 200, w: 300, h: 300 })
    const area = wm.area
    wm.area = { ...area, w: 960 }
    const frame = wm.frame(wm.windows[0]!)
    expect(frame.x).toBeLessThan(960)
    wm.area = area
    expect(wm.frame(wm.windows[0]!).x).toBe(900)
  })

  it('reopens an app where it was closed', () => {
    const a = wm.open('terminal', 's1', opts)
    wm.setRect(a.id, { x: 200, y: 150, w: 500, h: 350 })
    wm.close(a.id)
    expect(wm.open('terminal', 's1', opts).rect).toEqual({ x: 200, y: 150, w: 500, h: 350 })
  })

  it('lets a guard keep a window open until closed with force', () => {
    const a = wm.open('editor', 's1', opts)
    let asked = 0
    const off = wm.guardClose(a.id, () => {
      asked++
      return false
    })
    wm.close(a.id)
    expect(asked).toBe(1)
    expect(wm.windows).toHaveLength(1)
    wm.close(a.id, { force: true })
    expect(wm.windows).toHaveLength(0)
    off()
  })

  it('opens at the default size in the middle of the work area', () => {
    // Default area: x 0, y 30, 1280 × 670.
    expect(wm.open('terminal', 's1', opts).rect).toEqual({ x: 440, y: 215, w: 400, h: 300 })
  })

  it('cascades a window that would land exactly on another', () => {
    const a = wm.open('terminal', 's1', opts)
    const b = wm.open('files', 's1', opts)
    expect(b.rect).toEqual({ ...a.rect, x: a.rect.x + 28, y: a.rect.y + 28 })
    // Another workspace does not count.
    expect(wm.open('monitor', 's2', opts).rect).toEqual(a.rect)
  })

  it('pulls a saved window back fully on screen', () => {
    wm = new WindowManager({ files: { rect: { x: 1100, y: 600, w: 900, h: 2000 }, snap: null } })
    expect(wm.open('files', 's1', opts).rect).toEqual({ x: 380, y: 30, w: 900, h: 670 })
  })

  it('gives a clamped window its saved size back once the screen is measured', () => {
    // A cold start: the saved 1110×912 opens on a desktop that still thinks it
    // is 1280×664, and it must not stay 664 high for the rest of the session.
    wm = new WindowManager({ servers: { rect: { x: 23, y: 34, w: 1110, h: 912 }, snap: null } })
    wm.area = { x: 0, y: 30, w: 1280, h: 664 }
    wm.screen = { x: 0, y: 30, w: 1280, h: 664 }
    const w = wm.open('servers', 's1', opts)
    expect(w.rect).toEqual({ x: 23, y: 30, w: 1110, h: 664 })

    wm.area = { x: 0, y: 30, w: 1920, h: 943 }
    wm.screen = { x: 0, y: 30, w: 1920, h: 943 }
    wm.refit()
    expect(w.rect).toEqual({ x: 23, y: 34, w: 1110, h: 912 })
    expect(w.wanted).toBeUndefined()
  })

  it('leaves a window alone once the user has resized it', () => {
    wm = new WindowManager({ files: { rect: { x: 23, y: 34, w: 1110, h: 912 }, snap: null } })
    wm.area = { x: 0, y: 30, w: 1280, h: 664 }
    const w = wm.open('files', 's1', opts)
    wm.setRect(w.id, { ...w.rect, w: 800, h: 500 })
    wm.commit(w.id)
    wm.area = { x: 0, y: 30, w: 1920, h: 943 }
    wm.refit()
    expect(w.rect).toEqual({ x: 23, y: 30, w: 800, h: 500 })
  })

  it('reopens maximized or snapped as it was left', () => {
    const a = wm.open('terminal', 's1', opts)
    wm.toggleMaximize(a.id)
    wm.close(a.id)
    expect(wm.open('terminal', 's1', opts).snap).toBe('top')
  })

  it('reads geometry saved by older versions', () => {
    wm = new WindowManager({ files: { x: 10, y: 40, w: 500, h: 400 } })
    const w = wm.open('files', 's1', opts)
    expect(w.rect).toEqual({ x: 10, y: 40, w: 500, h: 400 })
    expect(w.snap).toBeNull()
  })

  it('keeps the pointer position when dragging out of a snap', () => {
    const a = wm.open('terminal', 's1', opts)
    wm.snap(a.id, 'left')
    const half = wm.frame(wm.windows[0]!)
    const px = half.x + half.w / 2
    const r = wm.unsnapForDrag(a.id, px)!
    expect(r.x + r.w / 2).toBeCloseTo(px, 0)
    expect(wm.windows[0]!.snap).toBeNull()
  })
})

describe('several windows of one app (#557)', () => {
  let wm: WindowManager

  beforeEach(() => {
    wm = new WindowManager()
    wm.allowMany((id) => id === 'files')
  })

  it('opens a second window only for an app that may have several', () => {
    wm.open('files', 's1', opts)
    wm.open('monitor', 's1', opts)
    expect(wm.openNew('files', 's1', opts)).toBeDefined()
    expect(wm.openNew('monitor', 's1', opts)).toBeUndefined()
    expect(wm.visible('s1').map((w) => w.appId)).toEqual(['files', 'monitor', 'files'])
  })

  it('numbers the windows after the first, reusing a freed number', () => {
    const a = wm.open('files', 's1', { ...opts, title: 'Files' })
    const b = wm.openNew('files', 's1', { ...opts, title: 'Files' })!
    const c = wm.openNew('files', 's1', { ...opts, title: 'Files' })!
    expect([a.title, b.title, c.title]).toEqual(['Files', 'Files 2', 'Files 3'])
    wm.close(b.id)
    expect(wm.openNew('files', 's1', { ...opts, title: 'Files' })?.title).toBe('Files 2')
    // Another server counts its own.
    expect(wm.open('files', 's2', { ...opts, title: 'Files' }).seq).toBe(1)
  })

  it('does not put a new window exactly on top of the one it opens beside', () => {
    const a = wm.open('files', 's1', opts)
    const b = wm.openNew('files', 's1', opts)!
    expect(b.rect.x).not.toBe(a.rect.x)
    expect(wm.focused('s1')?.id).toBe(b.id)
  })

  it('brings the front window of the app forward rather than the first', () => {
    const a = wm.open('files', 's1', opts)
    const b = wm.openNew('files', 's1', opts)!
    wm.open('monitor', 's1', opts)
    expect(wm.front('files', 's1')?.id).toBe(b.id)
    expect(wm.reveal('files', 's1', opts)?.id).toBe(b.id)
    expect(wm.openOrFocus('files', 's1', opts)).toBe(false)
    wm.focus(a.id)
    expect(wm.reveal('files', 's1', opts)?.id).toBe(a.id)
    expect(wm.windows).toHaveLength(3)
  })

  it('keeps every window of the app in the layout and reopens them all', () => {
    const rect1 = { x: 20, y: 60, w: 500, h: 400 }
    const rect2 = { x: 540, y: 60, w: 500, h: 400 }
    const first = new WindowManager()
    first.allowMany((id) => id === 'files')
    const a = first.open('files', 's1', opts)
    first.setRect(a.id, rect1)
    first.commit(a.id)
    const b = first.openNew('files', 's1', opts)!
    first.setRect(b.id, rect2)
    first.commit(b.id)
    expect(first.layoutOf('s1')).toHaveLength(2)

    const next = new WindowManager({}, { s1: [...first.layoutOf('s1')] })
    next.allowMany((id) => id === 'files')
    expect(next.restoreLayout('s1', (id) => ({ title: id, size: { w: 400, h: 300 } }))).toBe(2)
    expect(next.visible('s1').map((w) => [w.rect.x, w.seq])).toEqual([
      [20, 1],
      [540, 2],
    ])
  })

  it('reopens one window of an app that may no longer have several', () => {
    const rect = { x: 20, y: 60, w: 500, h: 400 }
    const one = new WindowManager(
      {},
      {
        s1: [
          { appId: 'monitor', rect, snap: null, minimized: false },
          { appId: 'monitor', rect, snap: null, minimized: false },
        ],
      },
    )
    expect(one.restoreLayout('s1', (id) => ({ title: id, size: { w: 400, h: 300 } }))).toBe(1)
  })
})

describe('layouts', () => {
  const options = (appId: string) =>
    appId === 'gone' ? undefined : { title: appId, size: { w: 400, h: 300 } }

  it('remembers what each server had open, back to front', () => {
    const wm = new WindowManager()
    const term = wm.open('terminal', 's1', opts)
    const files = wm.open('files', 's1', opts)
    wm.open('monitor', 's2', opts)
    wm.focus(term.id)
    wm.minimize(files.id)
    expect(wm.layoutOf('s1').map((l) => [l.appId, l.minimized])).toEqual([
      ['files', true],
      ['terminal', false],
    ])
    expect(wm.layoutOf('s2').map((l) => l.appId)).toEqual(['monitor'])
    wm.close(term.id)
    expect(wm.layoutOf('s1').map((l) => l.appId)).toEqual(['files'])
  })

  it('leaves out apps that need context to reopen', () => {
    const wm = new WindowManager()
    wm.keepInLayout((id) => id !== 'editor')
    wm.open('editor', 's1', opts)
    wm.open('files', 's1', opts)
    expect(wm.layoutOf('s1').map((l) => l.appId)).toEqual(['files'])
  })

  it('restores a layout once, into an empty workspace', () => {
    const rect = { x: 50, y: 60, w: 500, h: 400 }
    const wm = new WindowManager(
      {},
      {
        s1: [
          { appId: 'files', rect, snap: null, minimized: true },
          { appId: 'gone', rect, snap: null, minimized: false },
          { appId: 'terminal', rect, snap: 'left', minimized: false },
        ],
      },
    )
    expect(wm.restoreLayout('s1', options)).toBe(2)
    const [files, term] = wm.visible('s1')
    expect(files?.appId).toBe('files')
    expect(files?.minimized).toBe(true)
    expect(files?.rect).toEqual(rect)
    expect(term?.snap).toBe('left')
    expect(wm.focused('s1')?.appId).toBe('terminal')
    // Already populated: nothing more opens.
    expect(wm.restoreLayout('s1', options)).toBe(0)
  })

  it('opens an app where this server last had it', () => {
    const wm = new WindowManager()
    const a = wm.open('files', 's1', opts)
    wm.setRect(a.id, { x: 10, y: 40, w: 300, h: 200 })
    wm.commit(a.id)
    const b = wm.open('files', 's2', opts)
    wm.setRect(b.id, { x: 600, y: 40, w: 300, h: 200 })
    wm.commit(b.id)
    wm.close(a.id)
    wm.close(b.id)
    expect(wm.open('files', 's1', opts).rect.x).toBe(10)
    expect(wm.open('files', 's2', opts).rect.x).toBe(600)
    // A server that never had it: where the app was last used.
    expect(wm.open('files', 's3', opts).rect.x).toBe(600)
  })
})
