import { describe, expect, it, vi } from 'vitest'

import {
  BACK_EVENT,
  bindings,
  call,
  Events,
  PLUGIN,
  runtime,
  SHARE_EVENT,
  OPEN_EVENT,
  type NativeBridge,
} from './bridge'

function fakeNative(answer: (o: { method: string; args: string }) => Promise<unknown>) {
  const listeners = new Map<string, (d: unknown) => void>()
  const native: NativeBridge = {
    nativePromise: vi.fn((plugin: string, method: string, options: unknown) => {
      expect(plugin).toBe(PLUGIN)
      expect(method).toBe('call')
      return answer(options as { method: string; args: string })
    }),
    addListener: vi.fn((_p: string, e: string, cb: (d: unknown) => void) => {
      listeners.set(e, cb)
    }),
  }
  return {
    native,
    fire: (d: unknown) => listeners.get('event')?.(d),
    back: () => listeners.get('back')?.({}),
    share: (d: unknown) => listeners.get('share')?.(d),
    openApp: (d: unknown) => listeners.get('open')?.(d),
  }
}

describe('call', () => {
  it('sends the arguments as a JSON array and parses the result', async () => {
    const { native } = fakeNative(async (o) => {
      expect(o).toEqual({ method: 'Add', args: '[2,{"a":"x"}]' })
      return { result: '{"ok":true}' }
    })
    await expect(call(native, 'Add', [2, { a: 'x' }])).resolves.toEqual({ ok: true })
  })

  it('gives null for a binding without a result', async () => {
    const { native } = fakeNative(async () => ({ result: 'null' }))
    await expect(call(native, 'Nothing', [])).resolves.toBeNull()
    const { native: empty } = fakeNative(async () => ({}))
    await expect(call(empty, 'Nothing', [])).resolves.toBeNull()
  })

  it('rejects with the {code,message} text as the Error message, like Wails', async () => {
    const payload = '{"code":"CONN_NOT_CONNECTED","message":"gone"}'
    const { native } = fakeNative(async () => {
      throw Object.assign(new Error(payload), { code: 'x' })
    })
    const err = await call(native, 'Fail', []).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(Error)
    expect((err as Error).message).toBe(payload)
  })

  it('binds any name through window.go.app.App', async () => {
    const { native } = fakeNative(async (o) => ({ result: JSON.stringify(o.method) }))
    const app = bindings(native)
    await expect(app.ListServers!()).resolves.toBe('ListServers')
  })
})

describe('Events', () => {
  it('calls listeners until their limit and stops after off', () => {
    const ev = new Events()
    const always = vi.fn()
    const once = vi.fn()
    ev.on('x', always, -1)
    ev.on('x', once, 1)
    ev.emit('x', 1)
    ev.emit('x', 2)
    expect(always.mock.calls).toEqual([[1], [2]])
    expect(once.mock.calls).toEqual([[1]])
    ev.off('x')
    ev.emit('x', 3)
    expect(always).toHaveBeenCalledTimes(2)
  })

  it('removes one listener by the function it returned', () => {
    const ev = new Events()
    const a = vi.fn()
    const b = vi.fn()
    const offA = ev.on('x', a, -1)
    ev.on('x', b, -1)
    offA()
    ev.emit('x')
    expect(a).not.toHaveBeenCalled()
    expect(b).toHaveBeenCalledOnce()
  })

  it('keeps calling the others when one throws', () => {
    const ev = new Events()
    const err = vi.spyOn(console, 'error').mockImplementation(() => {})
    const b = vi.fn()
    ev.on(
      'x',
      () => {
        throw new Error('bad')
      },
      -1,
    )
    ev.on('x', b, -1)
    ev.emit('x')
    expect(b).toHaveBeenCalledOnce()
    err.mockRestore()
  })
})

describe('runtime', () => {
  it('passes the core events, decoded, to EventsOn listeners', () => {
    const { native, fire } = fakeNative(async () => ({}))
    const rt = runtime(native, new Events())
    const cb = vi.fn()
    const off = rt.EventsOnMultiple('conn:status', cb, -1)
    fire({ name: 'conn:status', payload: '{"id":"a","state":"up"}' })
    fire({ name: 'other', payload: '1' })
    fire({ name: 'conn:status', payload: 'not json' })
    fire('junk')
    expect(cb.mock.calls).toEqual([[{ id: 'a', state: 'up' }]])
    off()
    fire({ name: 'conn:status', payload: '2' })
    expect(cb).toHaveBeenCalledOnce()
  })

  it('answers the window calls a phone has no use for', async () => {
    const { native } = fakeNative(async () => ({}))
    const rt = runtime(native, new Events())
    await expect(rt.WindowIsMaximised()).resolves.toBe(false)
    expect(() => {
      rt.Quit()
      rt.WindowMinimise()
      rt.OnFileDrop()
    }).not.toThrow()
  })

  it("turns Android's Back button into an event", () => {
    const { native, back } = fakeNative(async () => ({}))
    const rt = runtime(native, new Events())
    const cb = vi.fn()
    rt.EventsOnMultiple(BACK_EVENT, cb, -1)
    back()
    back()
    expect(cb).toHaveBeenCalledTimes(2)
  })

  it("opens links in the phone's browser and ignores a refusal", async () => {
    const calls: unknown[] = []
    const native: NativeBridge = {
      nativePromise: vi.fn((plugin: string, method: string, options: unknown) => {
        calls.push([plugin, method, options])
        return Promise.reject(new Error('not an https link'))
      }),
      addListener: vi.fn(),
    }
    const rt = runtime(native, new Events())
    expect(() => rt.BrowserOpenURL('https://davish.app/device')).not.toThrow()
    await Promise.resolve()
    expect(calls).toEqual([[PLUGIN, 'openUrl', { url: 'https://davish.app/device' }]])
  })

  it('passes text shared from another app on, and only text', () => {
    const { native, share } = fakeNative(async () => ({}))
    const rt = runtime(native, new Events())
    const cb = vi.fn()
    rt.EventsOnMultiple(SHARE_EVENT, cb, -1)
    share({ text: 'uptime' })
    share({ text: 42 })
    share(null)
    expect(cb.mock.calls).toEqual([['uptime']])
  })

  it("passes a launcher shortcut's app on", () => {
    const { native, openApp } = fakeNative(async () => ({}))
    const rt = runtime(native, new Events())
    const cb = vi.fn()
    rt.EventsOnMultiple(OPEN_EVENT, cb, -1)
    openApp({ app: 'terminal' })
    openApp({})
    expect(cb.mock.calls).toEqual([['terminal']])
  })
})
