import { afterEach, describe, expect, it, vi } from 'vitest'

const getText = vi.fn<() => Promise<string>>()
const browserRead = vi.fn<() => Promise<string>>()

vi.mock('../../../wailsjs/runtime/runtime', () => ({
  ClipboardGetText: () => getText(),
  ClipboardSetText: () => Promise.resolve(true),
}))
vi.stubGlobal('navigator', { clipboard: { readText: () => browserRead() } })

// A fresh module per test: hasRuntime is read once at import.
async function load(runtime: boolean) {
  vi.resetModules()
  vi.doMock('./runtime', () => ({ hasRuntime: runtime }))
  return import('./clipboard')
}

afterEach(() => {
  getText.mockReset()
  browserRead.mockReset()
})

describe('readClipboard', () => {
  // WebKitGTK denies navigator.clipboard.readText, so the app must not use it.
  it('reads through the Wails runtime in the app', async () => {
    getText.mockResolvedValue('ls -la')
    const { readClipboard } = await load(true)
    expect(await readClipboard()).toBe('ls -la')
    expect(browserRead).not.toHaveBeenCalled()
  })

  it('is empty when the runtime fails', async () => {
    getText.mockRejectedValue(new Error('no clipboard'))
    const { readClipboard } = await load(true)
    expect(await readClipboard()).toBe('')
  })

  it('reads through the browser API outside the app', async () => {
    browserRead.mockResolvedValue('echo hi')
    const { readClipboard } = await load(false)
    expect(await readClipboard()).toBe('echo hi')
    expect(getText).not.toHaveBeenCalled()
  })

  it('is empty when the browser refuses', async () => {
    browserRead.mockRejectedValue(new DOMException('denied', 'NotAllowedError'))
    const { readClipboard } = await load(false)
    expect(await readClipboard()).toBe('')
  })
})
