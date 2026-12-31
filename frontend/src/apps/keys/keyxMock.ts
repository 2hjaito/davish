// The key handoff in the plain browser preview (no Go): a sample code that
// holds no key, a phone that claims it after a moment, and digits 482 913.
// Loaded only when there is no runtime.
import type { KeyxEvent } from '../../lib/api/events'
import type { KeyxReceiving, KeyxStarted, KeyxUploading } from '../../lib/api/keyx'

type Name = 'keyx:claimed' | 'keyx:second' | 'keyx:sent' | 'keyx:received' | 'keyx:ended'
const listeners = new Map<Name, Set<(e: KeyxEvent) => void>>()

export function on(name: Name, h: (e: KeyxEvent) => void): () => void {
  const set = listeners.get(name) ?? new Set()
  set.add(h)
  listeners.set(name, set)
  return () => set.delete(h)
}

function emit(name: Name, e: KeyxEvent) {
  for (const h of listeners.get(name) ?? []) h(e)
}

const DIGITS = '482913'

export function offer(): KeyxStarted {
  const id = 'demo-send'
  setTimeout(() => emit('keyx:claimed', { id, device: 'iPhone' }), 2500)
  return { id, code: 'davish-key1:demo', expires: Date.now() + 180_000 }
}

let tries = 3
export function confirm(id: string, digits: string): number {
  if (digits.replace(/\D/g, '') !== DIGITS) {
    tries--
    throw new Error(tries > 0 ? 'The digits do not match the phone’s.' : 'Too many wrong codes.')
  }
  setTimeout(() => emit('keyx:sent', { id, device: 'iPhone' }), 400)
  return 3
}

export function await_(): KeyxStarted {
  const id = 'demo-await'
  setTimeout(() => emit('keyx:claimed', { id, device: 'iPhone', digits: DIGITS }), 2500)
  return { id, code: 'davish-keyr1:demo', expires: Date.now() + 180_000 }
}

export function sendTo(): KeyxUploading {
  return { id: 'demo-up', computer: 'MacBook' }
}

export function receive(): KeyxReceiving {
  return { id: 'demo-recv', digits: DIGITS, computer: 'MacBook' }
}

// A stand-in square: the preview has no QR encoder, and a real code here
// would only weigh on the bundle.
export const qr =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 7 7'%3E%3Cpath d='M0 0h3v3H0zM4 0h3v3H4zM0 4h3v3H0zM4 4h1v1H4zM6 6h1v1H6zM5 5h1v1H5z'/%3E%3C/svg%3E"
