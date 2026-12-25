// What the phone's shell asks of the phone itself (ADR 0050): Android's
// Back button, and leaving to the launcher. Only the mobile build imports
// this; in a browser preview both do nothing.
import { EventsOn } from '../../../../wailsjs/runtime/runtime'
import { BACK_EVENT, type NativeBridge, PLUGIN } from './bridge'

const native = (): NativeBridge | undefined =>
  (window as unknown as { Capacitor?: NativeBridge }).Capacitor

/** Calls back on each press of Back; returns the function that stops it. */
export function onBack(callback: () => void): () => void {
  return native() ? EventsOn(BACK_EVENT, callback) : () => {}
}

/** Sends the app behind the launcher, as Home does; it keeps running. */
export function toBackground(): void {
  void native()?.nativePromise(PLUGIN, 'background', {})
}
