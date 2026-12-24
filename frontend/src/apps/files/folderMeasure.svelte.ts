// Measures the subfolders of the folder on screen, one folder at a time.
import { toUserError } from '../../lib/api/errors'
import type { Entry, FolderSizes } from '../../lib/api/files'
import type { Measured } from './folderSizes'
import { searchToken } from './search'

export interface MeasureIO {
  measure(serverID: string, dir: string, token: string): Promise<FolderSizes>
  cancel(token: string): void
}

/**
 * How long a folder stays on screen before it is measured. Passing through
 * folders quickly then starts no du at all: each one holds an SSH session
 * until it notices it was cancelled, and sshd allows only 10 at a time.
 */
export const MEASURE_DELAY_MS = 150

export class FolderMeasure {
  current = $state.raw<Measured>({ state: 'off' })

  readonly #io: MeasureIO
  readonly #delay: number
  /** The measurement under way; an answer to any other comes too late. */
  #running: string | null = null
  /** The measurement waiting for MEASURE_DELAY_MS to pass. */
  #waiting: ReturnType<typeof setTimeout> | undefined

  constructor(io: MeasureIO, delay = MEASURE_DELAY_MS) {
    this.#io = io
    this.#delay = delay
  }

  /** Measures dir, listed as entries, in place of what runs now. */
  start(serverID: string, dir: string, entries: readonly Entry[]) {
    if (!entries.some((e) => e.kind === 'dir')) {
      this.stop({ state: 'done', dir, sizes: { folders: [], locked: [], partial: false } })
      return
    }
    this.stop({ state: 'pending' })
    const run = () => void this.#run(serverID, dir)
    if (this.#delay > 0) this.#waiting = setTimeout(run, this.#delay)
    else run()
  }

  /** Ends what runs now, on the server too, and leaves next in its place. */
  stop(next: Measured = { state: 'off' }) {
    clearTimeout(this.#waiting)
    if (this.#running !== null) this.#io.cancel(this.#running)
    this.#running = null
    this.current = next
  }

  async #run(serverID: string, dir: string) {
    const token = searchToken()
    this.#running = token
    let result: Measured
    try {
      result = { state: 'done', dir, sizes: await this.#io.measure(serverID, dir, token) }
    } catch (e) {
      const { code, message, detail } = toUserError(e)
      // What du answered says more than "the command failed".
      result = { state: 'failed', message: code === 'CMD_FAILED' ? detail : message }
    }
    if (this.#running !== token) return
    this.#running = null
    this.current = result
  }
}
