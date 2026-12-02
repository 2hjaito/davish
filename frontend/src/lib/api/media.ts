// Pictures read from a server for the Viewer (internal/media).
import * as App from '../../../wailsjs/go/app/App'

import { hasRuntime } from './runtime'

// As internal/media's table: what every webview Davish runs on can show.
const PICTURES = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp', 'ico', 'svg'])

/** Whether the Viewer shows path, by its extension. A dotfile such as ".png" has none. */
export function isPicture(path: string): boolean {
  const name = path.slice(path.lastIndexOf('/') + 1)
  const dot = name.lastIndexOf('.')
  return dot > 0 && PICTURES.has(name.slice(dot + 1).toLowerCase())
}

/** A URL the webview loads serverID's picture from, valid until mediaRelease, a lock or a disconnect. */
export function mediaURL(serverID: string, path: string): Promise<string> {
  if (!hasRuntime) return Promise.resolve(demoPicture(path))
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
