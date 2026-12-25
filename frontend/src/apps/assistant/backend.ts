// The Assistant calls, or a scripted agent in the plain browser preview.
import {
  assistantFind,
  assistantSend,
  assistantStart,
  assistantStop,
  type AssistantInfo,
} from '../../lib/api/assistant'
import { onAssistantEvent, type AssistantEvent } from '../../lib/api/events'
import { hasRuntime } from '../../lib/api/runtime'

type Handler = (e: AssistantEvent) => void
const handlers = new Set<Handler>()
const emit = (e: AssistantEvent) => handlers.forEach((h) => h(e))

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))

/** The preview's agent: looks at the disk, then answers. */
async function demoTurn(session: string) {
  emit({ session, kind: 'ready' })
  await wait(400)
  emit({ session, kind: 'tool', id: 'd1', tool: 'disk_usage', input: { server: 'davi-prod' } })
  await wait(700)
  emit({
    session,
    kind: 'toolResult',
    id: 'd1',
    text: 'Filesystem  Size  Used Avail Use% Mounted on\n/dev/vda1    40G   37G  3.1G  93% /\n/dev/vdb1   100G   41G   59G  41% /data',
  })
  emit({
    session,
    kind: 'tool',
    id: 'd2',
    tool: 'journal',
    input: { server: 'davi-prod', lines: 50 },
  })
  await wait(700)
  emit({
    session,
    kind: 'toolResult',
    id: 'd2',
    text: 'systemd-journald[312]: /var/log/journal is 12.4G',
  })
  await wait(300)
  emit({
    session,
    kind: 'text',
    text:
      'The root disk is **93% full** (37 of 40 GB). Most of it is the systemd journal: `/var/log/journal` holds **12.4 GB**.\n\n' +
      'To see how much the journal keeps:\n\n```sh\njournalctl --disk-usage\n```\n\n' +
      'To keep only the last two weeks, which deletes older journal files:\n\n```sh\nsudo journalctl --vacuum-time=2weeks\n```',
  })
  emit({ session, kind: 'done' })
}

let demoID = 0

export const backend = {
  find: (cliPath: string): Promise<AssistantInfo> =>
    hasRuntime
      ? assistantFind(cliPath)
      : Promise.resolve({
          path: '/Users/davi/.local/bin/claude',
          version: '2.1.280 (Claude Code)',
          problem: '',
        }),
  start: (serverID: string, cliPath: string): Promise<string> =>
    hasRuntime ? assistantStart(serverID, cliPath) : Promise.resolve(`demo-${++demoID}`),
  send: (id: string, text: string): Promise<void> => {
    if (hasRuntime) return assistantSend(id, text)
    void demoTurn(id)
    return Promise.resolve()
  },
  stop: (id: string): Promise<void> => {
    if (hasRuntime) return assistantStop(id)
    emit({ session: id, kind: 'exit' })
    return Promise.resolve()
  },
  /** Every event, from the app or the preview; returns the unsubscribe. */
  onEvent(h: Handler): () => void {
    handlers.add(h)
    const off = hasRuntime ? onAssistantEvent(h) : () => {}
    return () => {
      handlers.delete(h)
      off()
    }
  },
}
