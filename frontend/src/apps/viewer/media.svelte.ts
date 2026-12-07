// The file a Viewer window shows (a picture, a video or an audio file):
// which path, the URL Go serves it at (internal/media), keeping that URL
// alive no longer than needed, and where playback picks up after the URL
// had to be replaced.
import { toUserError } from '../../lib/api/errors'
import { mediaKind } from '../../lib/api/media'

export interface MediaBackend {
  url(path: string): Promise<string>
  release(url: string): void
  /** False where the webview cannot play video or audio at all (WebKitGTK cannot stream them from wails://). */
  plays?: boolean
}

/** What the element told about a failure: MediaError code, time, whether metadata had loaded, whether it was playing. */
export interface Failure {
  code?: number
  at?: number
  afterMetadata?: boolean
  playing?: boolean
}

// MediaError codes: the file decoded wrong or its format has no decoder here.
const MEDIA_ERR_DECODE = 3
const MEDIA_ERR_SRC_NOT_SUPPORTED = 4

export class Media {
  path = $state<string | null>(null)
  url = $state<string | null>(null)
  kind = $derived(this.path ? mediaKind(this.path) : null)
  /** Why no URL could be had, as a message to show. */
  error = $state<string | null>(null)
  /** The file failed to load even with a fresh URL. */
  broken = $state(false)
  /** This system cannot play the file's format. */
  unsupported = $state(false)
  /** The file is video or audio and this webview plays neither; no URL is asked for. */
  get noPlayback(): boolean {
    return (this.kind === 'video' || this.kind === 'audio') && this.#backend.plays === false
  }
  /** The second to seek to once the element has metadata; 0 for the start. */
  resumeAt = $state(0)
  /** Whether the element starts playing on its own. */
  autoplay = $state(true)

  #backend: MediaBackend
  /** Bumped on every request, so a late answer for an older one is released. */
  #asked = 0
  #retried = false
  /** The second the last retry picked up at. */
  #retriedAt = 0
  #online = true
  #locked = false

  constructor(backend: MediaBackend) {
    this.#backend = backend
  }

  /** Shows path from the start, releasing the URL of the file it replaces. */
  show(path: string): Promise<void> {
    this.path = path
    this.resumeAt = 0
    this.autoplay = true
    this.unsupported = false
    this.#retried = false
    return this.#fetch()
  }

  /**
   * The file did not load or stopped playing. Its URL may have died under it
   * (Go forgets every URL on lock), so the first failure asks for a fresh one
   * and picks up where it stopped; true when it gives up. A decode error, or
   * a second failure before any metadata, means this system cannot play it.
   */
  failed(f: Failure = {}): boolean {
    if (!this.path) return true
    const playable = this.kind === 'video' || this.kind === 'audio'
    if (
      playable &&
      f.afterMetadata &&
      (f.code === MEDIA_ERR_DECODE || f.code === MEDIA_ERR_SRC_NOT_SUPPORTED)
    ) {
      this.unsupported = true
      this.#drop()
      return true
    }
    if (!this.#retried) {
      this.#retried = true
      this.#retriedAt = f.at ?? 0
      if (f.afterMetadata) {
        this.resumeAt = f.at ?? 0
        this.autoplay = f.playing ?? false
      }
      void this.#fetch()
      return false
    }
    if (playable && !f.afterMetadata) this.unsupported = true
    else this.broken = true
    this.#drop()
    return true
  }

  /**
   * The file loaded. A picture may retry again after a later failure (after
   * another lock); video and audio only once playback has moved past where
   * the retry picked up (progressed), so a spot that keeps failing gives up.
   */
  loaded() {
    if (this.kind === 'picture') this.#retried = false
  }

  /** Playback reached the second at. */
  progressed(at: number) {
    if (this.#retried && at > this.#retriedAt + 1) this.#retried = false
  }

  /** The element has sought to resumeAt. */
  resumed() {
    this.resumeAt = 0
  }

  /** The app locked and Go forgot every URL: remember where playback was, paused. */
  locked(at: number) {
    this.#locked = true
    this.#suspend(at)
  }

  /** The app unlocked: ask again for what was shown. */
  unlocked() {
    this.#locked = false
    this.#resume()
  }

  /** The server went away and Go forgot its URLs: remember where playback was, paused. */
  disconnected(at = 0) {
    this.#online = false
    this.#suspend(at)
  }

  /** The server is back: ask again for what was shown. */
  reconnected() {
    this.#online = true
    this.#resume()
  }

  /**
   * The URL is about to die under the element. A position of 0 keeps any
   * resume point a pending retry had not applied yet.
   */
  #suspend(at: number) {
    this.#asked++
    this.#drop()
    if (!this.path) return
    if (at > 0) this.resumeAt = at
    this.autoplay = false
  }

  /**
   * Ask again for what was shown, with a fresh retry. A file called
   * unplayable may only have met a dead URL; a real decode error comes back.
   */
  #resume() {
    this.#retried = false
    this.unsupported = false
    if (this.path) void this.#fetch()
  }

  /** The window closed. */
  dispose() {
    this.#asked++
    this.#drop()
  }

  async #fetch() {
    const mine = ++this.#asked
    this.#drop()
    this.error = null
    this.broken = false
    const path = this.path
    if (!path || !this.#online || this.#locked || this.noPlayback) return
    try {
      const url = await this.#backend.url(path)
      if (mine === this.#asked) this.url = url
      else this.#backend.release(url)
    } catch (e) {
      if (mine === this.#asked) this.error = toUserError(e).message
    }
  }

  #drop() {
    const old = this.url
    this.url = null
    if (old) this.#backend.release(old)
  }
}
