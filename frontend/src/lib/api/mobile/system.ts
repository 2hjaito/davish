// What the phone's shell asks of the phone itself (ADR 0050): Android's
// Back button, leaving to the launcher, and installing an update. Only the mobile build imports
// this; in a browser preview both do nothing.
import { EventsOn } from '../../../../wailsjs/runtime/runtime'
import {
  BACK_EVENT,
  type NativeBridge,
  OPEN_EVENT,
  LINK_EVENT,
  OPEN_ALERT_EVENT,
  NETWORK_EVENT,
  PLUGIN,
  SHARE_EVENT,
  SHARE_FILES_EVENT,
} from './bridge'

export const native = (): NativeBridge | undefined =>
  (window as unknown as { Capacitor?: NativeBridge }).Capacitor

/** Calls back on each press of Back; returns the function that stops it. */
export function onBack(callback: () => void): () => void {
  return native() ? EventsOn(BACK_EVENT, callback) : () => {}
}

/** Sends the app behind the launcher, as Home does; it keeps running. */
export function toBackground(): void {
  void native()?.nativePromise(PLUGIN, 'background', {})
}

/**
 * Opens Android's installer on the update Go downloaded and verified
 * (internal/update); the plugin accepts that one file only.
 */
export function installUpdate(path: string): Promise<unknown> {
  return native()?.nativePromise(PLUGIN, 'installApk', { path }) ?? Promise.resolve()
}

/** Calls back with the APK's path when the update dialog's Restart is pressed. */
export function onUpdateInstall(callback: (path: string) => void): () => void {
  return native() ? EventsOn('update:install', callback) : () => {}
}

/**
 * Light status and navigation bar icons over a dark theme, dark ones over a
 * light theme (Capacitor's SystemBars: "DARK" is the style for dark pages).
 */
export function setBarsDark(dark: boolean): void {
  void native()
    ?.nativePromise('SystemBars', 'setStyle', { style: dark ? 'DARK' : 'LIGHT' })
    .catch(() => {})
}

/** Calls back with text another app shared to Davish. */
export function onShare(callback: (text: string) => void): () => void {
  return native() ? EventsOn(SHARE_EVENT, callback) : () => {}
}

/** Calls back with a davish:// link opened in another app or the browser. */
export function onLink(callback: (url: string) => void): () => void {
  return native() ? EventsOn(LINK_EVENT, callback) : () => {}
}

/** Calls back with the app a launcher shortcut opens ("terminal"). */
export function onOpenApp(callback: (app: string) => void): () => void {
  return native() ? EventsOn(OPEN_EVENT, callback) : () => {}
}

/** Calls back with a tapped alert notification's id and server. */
export function onOpenAlert(callback: (id: string, serverID: string) => void): () => void {
  return native() ? EventsOn(OPEN_ALERT_EVENT, callback) : () => {}
}

/** Calls back when the phone's default network changes. */
export function onNetworkChange(callback: () => void): () => void {
  return native() ? EventsOn(NETWORK_EVENT, callback) : () => {}
}

/** A short buzz for a confirmed destructive action. */
export function haptic(): void {
  void native()
    ?.nativePromise(PLUGIN, 'haptic', {})
    .catch(() => {})
}

/** Hands the home-screen widget its rows (mobile/widgetFeed.ts) as JSON. */
export function updateWidget(rowsJSON: string): void {
  void native()
    ?.nativePromise(PLUGIN, 'widget', { rows: rowsJSON })
    .catch(() => {})
}

/** Offers a downloaded file to the phone's share sheet (save, open with). */
export function shareFile(path: string): Promise<unknown> {
  return native()?.nativePromise(PLUGIN, 'shareFile', { path }) ?? Promise.resolve()
}

/**
 * The phone's biometric: Face ID or Touch ID on an iPhone, a fingerprint
 * (or face) sheet on Android, whose plugin has no such method.
 */
export async function biometryKind(): Promise<'fingerprint' | 'face' | 'touch'> {
  try {
    const r = (await native()?.nativePromise(PLUGIN, 'biometry', {})) as
      { kind?: string } | undefined
    return r?.kind === 'face' || r?.kind === 'touch' ? r.kind : 'fingerprint'
  } catch {
    return 'fingerprint'
  }
}

/** Offers text to the phone's share sheet; nothing is written to storage. */
export function shareText(text: string, title = ''): Promise<unknown> {
  return native()?.nativePromise(PLUGIN, 'shareText', { text, title }) ?? Promise.resolve()
}

/** Offers a PNG (base64) to the phone's share sheet. */
export function shareImage(pngBase64: string): Promise<unknown> {
  return native()?.nativePromise(PLUGIN, 'shareImage', { png: pngBase64 }) ?? Promise.resolve()
}

/** Asks the phone for permission to show notifications (once). */
export function askNotify(): void {
  void native()
    ?.nativePromise(PLUGIN, 'askNotify', {})
    .catch(() => {})
}

/**
 * The words for alerts shown while Davish is in the background, and
 * whether the app lock is on: the plugin turns the core's alerts into the
 * phone's notifications itself, since the webview sleeps there.
 */
export function alertConfig(body: string, locked: boolean, watch: boolean, access = ''): void {
  void native()
    ?.nativePromise(PLUGIN, 'alertConfig', { body, locked, watch, access })
    .catch(() => {})
}

/** Files picked with the phone's chooser, copied into the app's cache; none if cancelled. */
export async function pickFiles(): Promise<string[]> {
  const r = (await native()?.nativePromise(PLUGIN, 'pickFiles', {})) as
    { paths?: string[] } | undefined
  return r?.paths ?? []
}

/** Calls back with the paths of files another app shared to Davish. */
export function onShareFiles(callback: (paths: string[]) => void): () => void {
  return native() ? EventsOn(SHARE_FILES_EVENT, callback) : () => {}
}
