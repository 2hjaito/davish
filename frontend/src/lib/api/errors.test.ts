import { describe, expect, it } from 'vitest'

import { toUserError } from './errors'

describe('toUserError', () => {
  it('maps a known code', () => {
    expect(toUserError({ code: 'CMD_NEEDS_ROOT', message: 'x' }).code).toBe('CMD_NEEDS_ROOT')
  })

  it("keeps the backend's text as detail", () => {
    const e = toUserError({ code: 'UPDATE_DOWNLOAD_FAILED', message: 'download answered 504' })
    expect(e.detail).toBe('download answered 504')
    expect(e.message).not.toBe('download answered 504')
  })

  // What a binding call rejects with in the app: the Wails runtime wraps the
  // ErrorFormatter's payload as new Error(payload) unless it already is one
  // (wails/v2 internal/frontend/runtime/desktop/calls.js).
  const wailsReject = (payload: unknown) =>
    payload instanceof Error ? payload : new Error(payload as string)

  it('reads the code out of the Error the Wails runtime rejects with', () => {
    const payload = JSON.stringify({ code: 'SUDO_PASSWORD_REQUIRED', message: 'sudo asks' })
    const e = toUserError(wailsReject(payload))
    expect(e.code).toBe('SUDO_PASSWORD_REQUIRED')
    expect(e.detail).toBe('sudo asks')
  })

  it('keeps the text of an Error that carries no code', () => {
    const e = toUserError(new Error('Call to App.FilesList timed out'))
    expect(e.code).toBe('INTERNAL')
    expect(e.detail).toBe('Call to App.FilesList timed out')
  })

  it.each([
    ['unknown code', { code: 'NOPE' }],
    ['unknown code from the app', new Error('{"code":"NOPE","message":"x"}')],
    ['an Error whose text only looks like JSON', new Error('{not json')],
    ['plain string', 'boom'],
    ['null', null],
  ])('falls back to INTERNAL for %s', (_label, input) => {
    expect(toUserError(input).code).toBe('INTERNAL')
  })
})
