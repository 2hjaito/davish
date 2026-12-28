// Typed wrappers for the key handoff bindings (internal/app/keyx.go, ADR 0053).
import * as App from '../../../wailsjs/go/app/App'
import { hasRuntime } from './runtime'

/** A transfer the computer offers: the QR text and when it ends (Unix ms). */
export interface KeyxStarted {
  id: string
  code: string
  expires: number
}

/** The phone's side once it has claimed a code. */
export interface KeyxReceiving {
  id: string
  digits: string
  computer: string
}

export const KEYX_PREFIX = 'davish-key1:'

// The browser preview has no Go: the calls play a sample transfer instead.
const mock = () => import('../../apps/keys/keyxMock')

export const keyxOffer = (name: string): Promise<KeyxStarted> =>
  hasRuntime ? App.KeyxOffer(name) : mock().then((m) => m.offer())
export const keyxConfirm = (id: string, digits: string): Promise<number> =>
  hasRuntime ? App.KeyxConfirm(id, digits) : mock().then((m) => m.confirm(id, digits))
export const keyxReceive = (code: string): Promise<KeyxReceiving> =>
  hasRuntime ? App.KeyxReceive(code) : mock().then((m) => m.receive())
export const keyxCancel = (id: string): Promise<void> =>
  hasRuntime ? App.KeyxCancel(id) : Promise.resolve()
export const keyxQR = (code: string): Promise<string> =>
  hasRuntime ? App.KeyxQR(code) : mock().then((m) => m.qr)
