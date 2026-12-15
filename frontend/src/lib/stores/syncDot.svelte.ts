// The quiet sync status in the menu bar (spec 8.6, S6b): a dot only when
// something needs the person, nothing while sync is fine, working or not
// used. The engine's state arrives through lib/shell/linkResume.ts, which
// loads after the unlock, so this store holds no sync code of its own.
import type { EngineStatus } from '../api/sync'

/** Failed cycles in a row before "unreachable" shows: about 15 minutes of
 * backoff (15 s doubling). */
const OFFLINE_SHOWN_AFTER = 6

export type SyncDot = '' | 'failing' | 'locked' | 'signed-out' | 'offline' | 'needs-decision'

class SyncDotStore {
  state = $state<SyncDot>('')

  /** Takes the engine's status as the dot shows it. */
  set(s: EngineStatus) {
    switch (s.state) {
      case 'failing':
      case 'locked':
      case 'signed-out':
      case 'needs-decision':
        this.state = s.state
        return
      case 'offline':
        this.state = (s.failures ?? 0) >= OFFLINE_SHOWN_AFTER ? 'offline' : ''
        return
    }
    this.state = ''
  }
}

export const syncDot = new SyncDotStore()
