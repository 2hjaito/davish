// The picture a Viewer window shows: which path, the URL Go serves it at
// (internal/media), and keeping that URL alive no longer than needed.
import { toUserError } from '../../lib/api/errors'

export interface PictureBackend {
  url(path: string): Promise<string>
  release(url: string): void
}

export class Picture {
  path = $state<string | null>(null)
  url = $state<string | null>(null)
  /** Why no URL could be had, as a message to show. */
  error = $state<string | null>(null)
  /** The picture failed to load even with a fresh URL. */
  broken = $state(false)

  #backend: PictureBackend
  /** Bumped on every request, so a late answer for an older one is released. */
  #asked = 0
  #retried = false
  #online = true

  constructor(backend: PictureBackend) {
    this.#backend = backend
  }

  /** Shows path, releasing the URL of the picture it replaces. */
  async show(path: string, retry = false) {
    const mine = ++this.#asked
    this.#drop()
    this.path = path
    this.#retried = retry
    this.error = null
    this.broken = false
    if (!this.#online) return
    try {
      const url = await this.#backend.url(path)
      if (mine === this.#asked) this.url = url
      else this.#backend.release(url)
    } catch (e) {
      if (mine === this.#asked) this.error = toUserError(e).message
    }
  }

  /**
   * The picture did not load. Its URL may have died under it (Go forgets
   * every URL on lock), so the first failure asks for a fresh one; true
   * when it gives up.
   */
  failed(): boolean {
    if (this.path && !this.#retried) {
      void this.show(this.path, true)
      return false
    }
    this.broken = true
    return true
  }

  /** The picture loaded: a later failure (after another lock) may retry again. */
  loaded() {
    this.#retried = false
  }

  /** The server went away and Go forgot its URLs. */
  disconnected() {
    this.#online = false
    this.#asked++
    this.#drop()
  }

  /** The server is back: ask again for what was shown. */
  reconnected() {
    this.#online = true
    if (this.path) void this.show(this.path)
  }

  /** The window closed. */
  dispose() {
    this.#asked++
    this.#drop()
  }

  #drop() {
    const old = this.url
    this.url = null
    if (old) this.#backend.release(old)
  }
}
