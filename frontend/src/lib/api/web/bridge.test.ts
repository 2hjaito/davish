import { afterEach, describe, expect, it, vi } from 'vitest'

import { WebBridge } from './bridge'

const hooks = () => ({ refused: vi.fn(), reset: vi.fn() })

/** A stream the test writes events to. */
function stream() {
  let c!: ReadableStreamDefaultController<Uint8Array>
  const body = new ReadableStream<Uint8Array>({ start: (x) => void (c = x) })
  return { body, push: (s: string) => c.enqueue(new TextEncoder().encode(s)) }
}

const tick = () => new Promise((r) => setTimeout(r, 0))

afterEach(() => vi.unstubAllGlobals())

describe('WebBridge', () => {
  it('holds calls until the event stream is open, and sends the token', async () => {
    const s = stream()
    const fetch = vi.fn((url: string, _init?: RequestInit) =>
      Promise.resolve(url === '/api/events' ? new Response(s.body) : new Response('{"a":1}')),
    )
    vi.stubGlobal('fetch', fetch)
    const b = new WebBridge('tok', hooks())
    void b.listen()
    const call = b.bindings().Thing!(1, 'x')
    await tick()
    expect(fetch).toHaveBeenCalledTimes(1)
    s.push('id: 4\nevent: hello\ndata: null\n\n')
    expect(await call).toEqual({ a: 1 })
    const [url, init] = fetch.mock.calls[1]!
    expect(url).toBe('/api/call/Thing')
    expect(init).toMatchObject({
      method: 'POST',
      headers: { Authorization: 'Bearer tok' },
      body: '[1,"x"]',
    })
  })

  it('puts events cut across chunks back together', async () => {
    const s = stream()
    vi.stubGlobal('fetch', () => Promise.resolve(new Response(s.body)))
    const b = new WebBridge('tok', hooks())
    const got: unknown[] = []
    b.events.on('term:data', (d) => got.push(d), -1)
    void b.listen()
    s.push('id: 0\nevent: hello\ndata: null\n\n: beat\n\nid: 1\nevent: term:da')
    s.push('ta\ndata: {"b64":"a: b"}\n\n')
    await tick()
    expect(got).toEqual([{ b64: 'a: b' }])
  })

  it('keeps the keystrokes of one terminal in order', async () => {
    const s = stream()
    const sent: string[] = []
    const answer: (() => void)[] = []
    vi.stubGlobal('fetch', (url: string, init: RequestInit) => {
      if (url === '/api/events') return Promise.resolve(new Response(s.body))
      sent.push(String(init.body))
      return new Promise((r) => answer.push(() => r(new Response('null'))))
    })
    const b = new WebBridge('tok', hooks())
    void b.listen()
    s.push('id: 0\nevent: hello\ndata: null\n\n')
    await tick()
    const app = b.bindings()
    const all = [app.TermWrite!('t1', 'l'), app.TermWrite!('t1', 's'), app.TermWrite!('t2', 'x')]
    await tick()
    expect(sent).toEqual(['["t1","l"]', '["t2","x"]'])
    answer.forEach((a) => a())
    await tick()
    expect(sent[2]).toBe('["t1","s"]')
    answer[2]!()
    await Promise.all(all)
  })

  it('rejects with the code and message of the binding, and reports a refused token', async () => {
    const s = stream()
    const h = hooks()
    const replies = [
      new Response('{"code":"CONN_NOT_CONNECTED","message":"gone"}', { status: 422 }),
      new Response('no', { status: 401 }),
    ]
    vi.stubGlobal('fetch', (url: string) =>
      Promise.resolve(url === '/api/events' ? new Response(s.body) : replies.shift()),
    )
    const b = new WebBridge('tok', h)
    void b.listen()
    s.push('id: 0\nevent: hello\ndata: null\n\n')
    await expect(b.call('A', [])).rejects.toThrow('{"code":"CONN_NOT_CONNECTED","message":"gone"}')
    expect(h.refused).not.toHaveBeenCalled()
    await expect(b.call('A', [])).rejects.toThrow()
    expect(h.refused).toHaveBeenCalled()
  })

  it('fetches the result of a slow call when its event comes, before or after the 202', async () => {
    const s = stream()
    const urls: string[] = []
    vi.stubGlobal('fetch', (url: string) => {
      urls.push(url)
      if (url === '/api/events') return Promise.resolve(new Response(s.body))
      if (url.startsWith('/api/result/')) return Promise.resolve(new Response('"late"'))
      return Promise.resolve(new Response(url.endsWith('A') ? 'id-a' : 'id-b', { status: 202 }))
    })
    const b = new WebBridge('tok', hooks())
    void b.listen()
    s.push('id: 0\nevent: hello\ndata: null\n\nid: 1\nevent: web:done\ndata: "id-a"\n\n')
    expect(await b.call('A', [])).toBe('late')
    const second = b.call('B', [])
    await tick()
    expect(urls).not.toContain('/api/result/id-b')
    s.push('id: 2\nevent: web:done\ndata: "id-b"\n\n')
    expect(await second).toBe('late')
  })

  it('starts over when events were lost', async () => {
    const s = stream()
    const h = hooks()
    vi.stubGlobal('fetch', () => Promise.resolve(new Response(s.body)))
    void new WebBridge('tok', h).listen()
    s.push('id: 0\nevent: reset\ndata: null\n\n')
    await tick()
    expect(h.reset).toHaveBeenCalled()
  })
})
