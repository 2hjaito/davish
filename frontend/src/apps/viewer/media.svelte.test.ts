import { describe, expect, it } from 'vitest'
import { Media } from './media.svelte'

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

describe('Media', () => {
  it('shows the URL for the path asked for', async () => {
    const b = backend()
    const pic = new Media(b)
    void pic.show('/a.png')
    expect(pic.path).toBe('/a.png')
    const u = b.answer()
    await settle()
    expect(pic.url).toBe(u)
  })

  it('releases a late answer for a picture no longer wanted, and the one it replaces', async () => {
    const b = backend()
    const pic = new Media(b)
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
    const pic = new Media(b)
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
    const pic = new Media(b)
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
    const pic = new Media(b)
    void pic.show('/a.png')
    b.pending.shift()!.reject(new Error('nope'))
    await settle()
    expect(pic.url).toBeNull()
    expect(pic.error).toBeTruthy()
  })

  it('drops the URL on disconnect and asks again for the same picture on reconnect', async () => {
    const b = backend()
    const pic = new Media(b)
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
    const pic = new Media(b)
    void pic.show('/a.png')
    pic.disconnected()
    const late = b.answer()
    await settle()
    expect(pic.url).toBeNull()
    expect(b.released).toEqual([late])
  })

  it('releases its URL and any late answer once disposed', async () => {
    const b = backend()
    const pic = new Media(b)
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
    const pic = new Media(b)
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

describe('Media: review fixes', () => {
  it('comes back paused at the same second after a disconnect', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/v.mp4')
    b.answer()
    await settle()
    m.loaded()
    m.disconnected(330)
    expect(m.url).toBeNull()
    m.reconnected()
    b.answer()
    await settle()
    expect(m.resumeAt).toBe(330)
    expect(m.autoplay).toBe(false)
  })

  it.each(['unlock', 'reconnect'] as const)(
    'tries again after %s a file it guessed it could not play',
    async (how) => {
      const b = backend()
      const m = new Media(b)
      void m.show('/v.mp4')
      b.answer()
      await settle()
      m.failed({ afterMetadata: false })
      b.answer()
      await settle()
      m.failed({ afterMetadata: false })
      expect(m.unsupported).toBe(true)
      if (how === 'unlock') {
        m.locked(0)
        m.unlocked()
      } else {
        m.disconnected(0)
        m.reconnected()
      }
      expect(m.unsupported).toBe(false)
      expect(b.pending.map((p) => p.path)).toEqual(['/v.mp4'])
    },
  )

  it('keeps where a retry was to resume when a lock comes before metadata', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/v.mp4')
    b.answer()
    await settle()
    m.loaded()
    m.failed({ code: 2, at: 120, afterMetadata: true, playing: true })
    m.locked(0)
    expect(m.resumeAt).toBe(120)
  })

  it('gives up when the same spot keeps failing, and retries again once playback moves past it', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/v.mp4')
    b.answer()
    await settle()
    m.loaded()
    expect(m.failed({ code: 2, at: 50, afterMetadata: true, playing: true })).toBe(false)
    b.answer()
    await settle()
    m.loaded()
    m.resumed()
    expect(m.failed({ code: 2, at: 50, afterMetadata: true, playing: true })).toBe(true)
    expect(m.broken).toBe(true)

    const m2 = new Media(b)
    void m2.show('/w.mp4')
    b.answer()
    await settle()
    m2.loaded()
    m2.failed({ code: 2, at: 50, afterMetadata: true, playing: true })
    b.answer()
    await settle()
    m2.loaded()
    m2.resumed()
    m2.progressed(52)
    expect(m2.failed({ code: 2, at: 60, afterMetadata: true, playing: true })).toBe(false)
  })

  it.each([
    ['a picture it cannot show', '/p.png', {}],
    ['a format it cannot decode', '/v.mp4', { code: 4, afterMetadata: true }],
  ] as const)('releases the URL once it gives up on %s', async (_, path, f) => {
    const b = backend()
    const m = new Media(b)
    void m.show(path)
    b.answer()
    await settle()
    if (path.endsWith('.png')) {
      m.failed()
      b.answer()
      await settle()
    } else m.loaded()
    const u = m.url
    expect(m.failed(f)).toBe(true)
    expect(m.url).toBeNull()
    expect(b.released).toContain(u)
  })
})

describe('Media: video and audio', () => {
  it('plays from the start the first time a file is shown', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/v.mp4')
    expect(m.kind).toBe('video')
    expect(m.autoplay).toBe(true)
    expect(m.resumeAt).toBe(0)
  })

  it('retries once on an error before metadata, then calls the file unsupported', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/v.mkv')
    b.answer()
    await settle()
    expect(m.failed({ afterMetadata: false })).toBe(false)
    expect(b.pending).toHaveLength(1)
    b.answer()
    await settle()
    expect(m.failed({ afterMetadata: false })).toBe(true)
    expect(m.unsupported).toBe(true)
    expect(m.broken).toBe(false)
    expect(b.pending).toHaveLength(0)
  })

  it.each([3, 4])(
    'calls the file unsupported at once on a decode error (code %i) after metadata',
    async (code) => {
      const b = backend()
      const m = new Media(b)
      void m.show('/v.mp4')
      b.answer()
      await settle()
      m.loaded()
      expect(m.failed({ code, at: 12, afterMetadata: true, playing: true })).toBe(true)
      expect(m.unsupported).toBe(true)
      expect(b.pending).toHaveLength(0)
    },
  )

  it('retries a network error after metadata where it stopped, playing if it was', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/v.mp4')
    const first = b.answer()
    await settle()
    m.loaded()
    expect(m.failed({ code: 2, at: 30, afterMetadata: true, playing: true })).toBe(false)
    expect(b.released).toEqual([first])
    const second = b.answer()
    await settle()
    expect(m.url).toBe(second)
    expect(m.resumeAt).toBe(30)
    expect(m.autoplay).toBe(true)
    expect(m.unsupported).toBe(false)
  })

  it('drops the URL on lock and comes back paused at the same second on unlock', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/s.mp3')
    const u = b.answer()
    await settle()
    m.loaded()
    m.locked(42)
    expect(m.url).toBeNull()
    expect(b.released).toEqual([u])
    expect(m.resumeAt).toBe(42)
    expect(m.autoplay).toBe(false)
    expect(b.pending).toHaveLength(0)
    m.unlocked()
    expect(b.pending.map((p) => p.path)).toEqual(['/s.mp3'])
    const again = b.answer()
    await settle()
    expect(m.url).toBe(again)
    m.loaded()
    expect(m.resumeAt).toBe(42)
    expect(m.autoplay).toBe(false)
    m.resumed()
    expect(m.resumeAt).toBe(0)
  })

  it('ignores an answer that arrives after a lock', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/v.mp4')
    m.locked(0)
    const late = b.answer()
    await settle()
    expect(m.url).toBeNull()
    expect(b.released).toEqual([late])
  })

  it('does not ask for a URL while locked, and asks on unlock', async () => {
    const b = backend()
    const m = new Media(b)
    m.locked(0)
    void m.show('/v.mp4')
    expect(b.pending).toHaveLength(0)
    m.unlocked()
    expect(b.pending.map((p) => p.path)).toEqual(['/v.mp4'])
  })

  it('releases the playing video when another file is shown, and starts the next one fresh', async () => {
    const b = backend()
    const m = new Media(b)
    void m.show('/v.mp4')
    const u = b.answer()
    await settle()
    m.loaded()
    m.locked(10)
    m.unlocked()
    b.answer()
    await settle()
    void m.show('/p.png')
    expect(m.url).toBeNull()
    expect(b.released).toContain(u)
    expect(m.kind).toBe('picture')
    expect(m.resumeAt).toBe(0)
    expect(m.autoplay).toBe(true)
    expect(m.unsupported).toBe(false)
  })
})

describe('Media: a webview that cannot play video or audio', () => {
  for (const file of ['/clip.mp4', '/song.mp3']) {
    it(`asks for no URL for ${file} and says so, but still shows pictures`, async () => {
      const b = { ...backend(), plays: false }
      const m = new Media(b)
      void m.show(file)
      await settle()
      expect(b.pending).toHaveLength(0)
      expect(m.url).toBeNull()
      expect(m.noPlayback).toBe(true)

      void m.show('/a.png')
      expect(m.noPlayback).toBe(false)
      const u = b.answer()
      await settle()
      expect(m.url).toBe(u)
    })
  }

  it('asks for no URL on unlock or reconnect either', async () => {
    const b = { ...backend(), plays: false }
    const m = new Media(b)
    void m.show('/song.flac')
    m.locked(0)
    m.unlocked()
    m.disconnected()
    m.reconnected()
    await settle()
    expect(b.pending).toHaveLength(0)
    expect(m.noPlayback).toBe(true)
  })

  it('plays video and audio when the backend does not say otherwise', () => {
    const m = new Media(backend())
    void m.show('/clip.mp4')
    expect(m.noPlayback).toBe(false)
    void m.show('/song.mp3')
    expect(m.noPlayback).toBe(false)
  })
})
