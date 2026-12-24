// What the details pane shows of the selected file: a picture, the first
// lines of text, or why there is none. One file at a time; an answer for a
// file no longer selected is dropped.
import type { Entry } from '../../lib/api/files'
import { mediaKind } from '../../lib/api/media'
import { mayHoldSecrets, PREVIEW_DELAY_MS, previewOf, textHead } from './details'

export interface PreviewIO {
  read(serverID: string, path: string): Promise<Uint8Array>
  pictureURL(serverID: string, path: string): Promise<string>
  release(url: string): void
}

export type Shown =
  | { kind: 'none' }
  | { kind: 'picture'; url: string }
  | { kind: 'text'; text: string }
  | { kind: 'tooLarge' | 'binary' | 'unreadable' | 'secret' }

export class FilePreview {
  shown = $state.raw<Shown>({ kind: 'none' })

  readonly #io: PreviewIO
  readonly #delay: number
  /** Whether text can be read at all: the browser preview has no files. */
  readonly #canRead: boolean
  /** Counts what was asked; an answer to an older ask comes too late. */
  #ask = 0
  #timer: ReturnType<typeof setTimeout> | undefined
  #url = ''

  constructor(io: PreviewIO, canRead = true, delay = PREVIEW_DELAY_MS) {
    this.#io = io
    this.#canRead = canRead
    this.#delay = delay
  }

  /**
   * Shows e in place of what is shown now. reveal reads a file named like
   * one holding secrets, which is otherwise only named, and reads at once.
   */
  show(serverID: string, e: Pick<Entry, 'dir' | 'size' | 'path' | 'name'>, reveal = false) {
    this.stop()
    const what = previewOf(e, mediaKind(e.path))
    if (what === 'none') return
    if (what === 'tooLarge') {
      this.shown = { kind: 'tooLarge' }
      return
    }
    if (what === 'text' && !reveal && mayHoldSecrets(e.name)) {
      this.shown = { kind: 'secret' }
      return
    }
    if (what === 'text' && !this.#canRead) return
    const ask = this.#ask
    const run = async () => {
      try {
        if (what === 'picture') {
          const url = await this.#io.pictureURL(serverID, e.path)
          if (ask !== this.#ask) {
            this.#io.release(url)
            return
          }
          this.#url = url
          this.shown = { kind: 'picture', url }
          return
        }
        const head = textHead(await this.#io.read(serverID, e.path))
        if (ask !== this.#ask) return
        this.shown = head === null ? { kind: 'binary' } : { kind: 'text', text: head }
      } catch {
        if (ask === this.#ask) this.shown = { kind: 'unreadable' }
      }
    }
    if (reveal || this.#delay <= 0) void run()
    else this.#timer = setTimeout(() => void run(), this.#delay)
  }

  /** Shows nothing, and lets go of a picture's URL. */
  stop() {
    this.#ask++
    clearTimeout(this.#timer)
    if (this.#url) this.#io.release(this.#url)
    this.#url = ''
    this.shown = { kind: 'none' }
  }
}
