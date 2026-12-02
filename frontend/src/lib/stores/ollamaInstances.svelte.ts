import type { ManualInstance } from '../../apps/ollama/ollama'
import { load, save } from './persist'

const KEY = 'ollamaInstances'

/**
 * The Ollama instances added by hand, per server: where the server reaches
 * each one. In settings.json on this computer (ADR 0017); nothing secret.
 */
class OllamaInstances {
  byServer = $state<Record<string, ManualInstance[]>>(load(KEY, {}))

  of(serverID: string): ManualInstance[] {
    return this.byServer[serverID] ?? []
  }

  add(serverID: string, i: ManualInstance) {
    if (this.of(serverID).some((m) => m.host === i.host && m.port === i.port)) return
    this.byServer = { ...this.byServer, [serverID]: [...this.of(serverID), i] }
    save(KEY, this.byServer)
  }

  remove(serverID: string, i: ManualInstance) {
    this.byServer = {
      ...this.byServer,
      [serverID]: this.of(serverID).filter((m) => m.host !== i.host || m.port !== i.port),
    }
    save(KEY, this.byServer)
  }
}

export const ollamaInstances = new OllamaInstances()
