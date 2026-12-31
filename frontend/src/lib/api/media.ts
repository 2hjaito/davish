// Pictures, video and audio read from a server for the Viewer (internal/media).
import * as App from '../../../wailsjs/go/app/App'

import { hasRuntime } from './runtime'

export type MediaKind = 'picture' | 'video' | 'audio'

// As internal/media's table. Pictures are what every webview Davish runs on
// can draw; which video and audio formats play depends on the system.
const KINDS: Record<string, MediaKind> = {
  png: 'picture',
  jpg: 'picture',
  jpeg: 'picture',
  gif: 'picture',
  webp: 'picture',
  avif: 'picture',
  bmp: 'picture',
  ico: 'picture',
  svg: 'picture',
  mp4: 'video',
  m4v: 'video',
  mov: 'video',
  webm: 'video',
  ogv: 'video',
  mkv: 'video',
  mp3: 'audio',
  m4a: 'audio',
  aac: 'audio',
  wav: 'audio',
  ogg: 'audio',
  oga: 'audio',
  opus: 'audio',
  flac: 'audio',
}

/** What the Viewer shows path as, by its extension; null when it does not open it. A dotfile such as ".png" has none. */
export function mediaKind(path: string): MediaKind | null {
  const name = path.slice(path.lastIndexOf('/') + 1)
  const dot = name.lastIndexOf('.')
  if (dot <= 0) return null
  return KINDS[name.slice(dot + 1).toLowerCase()] ?? null
}

/** Whether the Viewer opens path. */
export function isMedia(path: string): boolean {
  return mediaKind(path) !== null
}

/** What mediaURL gives in the browser preview for a file it has nothing to play for. */
export const NO_DEMO_MEDIA = 'data:,'

/** A URL the webview loads serverID's file from, valid until mediaRelease, a lock or a disconnect. */
export function mediaURL(serverID: string, path: string): Promise<string> {
  // The browser preview has no server: a picture is drawn, video and audio
  // get NO_DEMO_MEDIA and the Viewer says the preview has none, unless the page was handed real files for path
  // (the README demo is recorded that way).
  if (!hasRuntime) {
    const given = (globalThis as { davishDemoMedia?: Record<string, string> }).davishDemoMedia
    return Promise.resolve(
      given?.[path] ?? (mediaKind(path) === 'picture' ? demoPicture(path) : NO_DEMO_MEDIA),
    )
  }
  return App.MediaURL(serverID, path)
}

/** Lets the app forget a URL from mediaURL. */
export function mediaRelease(url: string): Promise<void> {
  if (!hasRuntime) return Promise.resolve()
  return App.MediaRelease(url)
}

// The browser preview has no server: a plain picture stands in.
function demoPicture(path: string): string {
  const name = path.slice(path.lastIndexOf('/') + 1).replace(/[<&]/g, '')
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="800" height="500"><rect width="100%" height="100%" fill="#3a6ea5"/><text x="50%" y="50%" font-size="28" fill="#fff" text-anchor="middle">${name}</text></svg>`
  return `data:image/svg+xml,${encodeURIComponent(svg)}`
}
