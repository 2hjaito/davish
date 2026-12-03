import { describe, expect, it } from 'vitest'
import { Picture } from './picture.svelte'

/** A fake backend whose answers the test hands out by hand. */
function backend() {
  const pending: { path: string; resolve: (u: string) => void; reject: (e: unknown) => void }[] = []
  const released: string[] = []
  let n = 0
  return {
    pending,
    released,
    url: (path: string) =>
      new Promise<string>((resolve, reject) => {
        pending.push({ path, resolve, reject })
      }),
    release: (u: string) => void released.push(u),
    /** Answers the oldest request with a fresh URL. */
    answer() {
      const p = pending.shift()!
      const u = `/media/${++n}/${p.path}`
      p.resolve(u)
      return u
    },
  }
}

const settle = () => new Promise((r) => setTimeout(r, 0))

describe('Picture', () => {
  it('shows the URL for the path asked for', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    expect(pic.path).toBe('/a.png')
    const u = b.answer()
    await settle()
    expect(pic.url).toBe(u)
  })

  it('releases a late answer for a picture no longer wanted, and the one it replaces', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    void pic.show('/b.png')
    const late = b.answer()
    const wanted = b.answer()
    await settle()
    expect(pic.url).toBe(wanted)
    expect(b.released).toEqual([late])
    void pic.show('/c.png')
    expect(b.released).toEqual([late, wanted])
  })

  it('asks again once when a picture fails to load, then gives up', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    const first = b.answer()
    await settle()
    expect(pic.failed()).toBe(false)
    expect(b.released).toEqual([first])
    const second = b.answer()
    await settle()
    expect(pic.url).toBe(second)
    expect(pic.failed()).toBe(true)
  })

  it('starts the retry budget over for each picture', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    b.answer()
    await settle()
    pic.failed()
    b.answer()
    await settle()
    void pic.show('/b.png')
    b.answer()
    await settle()
    expect(pic.failed()).toBe(false)
  })

  it('keeps the error when asking for a URL fails', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    b.pending.shift()!.reject(new Error('nope'))
    await settle()
    expect(pic.url).toBeNull()
    expect(pic.error).toBeTruthy()
  })

  it('drops the URL on disconnect and asks again for the same picture on reconnect', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    const u = b.answer()
    await settle()
    pic.disconnected()
    expect(pic.url).toBeNull()
    expect(b.released).toEqual([u])
    pic.reconnected()
    expect(b.pending.map((p) => p.path)).toEqual(['/a.png'])
  })

  it('ignores an answer that arrives after a disconnect', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    pic.disconnected()
    const late = b.answer()
    await settle()
    expect(pic.url).toBeNull()
    expect(b.released).toEqual([late])
  })

  it('releases its URL and any late answer once disposed', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    const u = b.answer()
    await settle()
    void pic.show('/b.png')
    pic.dispose()
    const late = b.answer()
    await settle()
    expect(b.released).toEqual([u, late])
    expect(pic.url).toBeNull()
  })
  it('gets a fresh retry once a retried picture has loaded', async () => {
    const b = backend()
    const pic = new Picture(b)
    void pic.show('/a.png')
    b.answer()
    await settle()
    pic.failed()
    b.answer()
    await settle()
    pic.loaded()
    expect(pic.failed()).toBe(false)
  })
})
