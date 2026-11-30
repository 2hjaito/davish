import { t } from '../i18n'

// Keep in sync with internal/apperr.
export type ErrorCode = keyof typeof t.errors

export interface UserError {
  code: ErrorCode
  message: string
  /** The backend's own English text ("download answered 504 …"), for a bug report. */
  detail: string
}

function isErrorCode(code: unknown): code is ErrorCode {
  return typeof code === 'string' && code in t.errors
}

/**
 * What a rejected binding call carries. In the app the Wails runtime rejects
 * with new Error(payload), so the Go ErrorFormatter sends {code, message} as
 * JSON text and it is read back out of the message here. Tests and the
 * browser preview reject with the plain object, which passes through.
 */
function payload(e: unknown): unknown {
  if (e instanceof Error && e.message.startsWith('{')) {
    try {
      return JSON.parse(e.message) as unknown
    } catch {
      // Text that only looks like JSON: keep the Error as it is.
    }
  }
  return e
}

/** Maps a rejected binding call to a Vietnamese message for the UI. */
export function toUserError(e: unknown): UserError {
  const p = payload(e)
  const code =
    typeof p === 'object' && p !== null && 'code' in p && isErrorCode(p.code) ? p.code : 'INTERNAL'
  const detail =
    typeof p === 'object' && p !== null && 'message' in p && typeof p.message === 'string'
      ? p.message
      : String(p)
  return { code, message: t.errors[code], detail }
}
