// Pure helpers for the Ollama app.
import type { OllamaFound, OllamaInstance, OllamaModel, PullProgress } from '../../lib/api/ollama'

/** An instance added by hand: where the server reaches it. */
export interface ManualInstance {
  host: string
  port: number
}

/** An instance as the sidebar lists it. */
export interface ShownInstance extends Omit<OllamaInstance, 'source'> {
  source: 'container' | 'host' | 'manual'
}

const addr = (host: string, port: number) => `${host === 'localhost' ? '127.0.0.1' : host}:${port}`

/** Found instances first, then those added by hand that Find did not see. */
export function mergeInstances(found: OllamaInstance[], manual: ManualInstance[]): ShownInstance[] {
  const seen = new Set(found.map((i) => addr(i.host, i.port)))
  const out: ShownInstance[] = [...found]
  for (const m of manual) {
    const a = addr(m.host, m.port)
    if (seen.has(a)) continue
    seen.add(a)
    out.push({
      id: `manual:${m.host}:${m.port}`,
      name: `${m.host}:${m.port}`,
      source: 'manual',
      host: m.host,
      port: m.port,
    })
  }
  return out
}

/** Percent done, rounded down; null while the size is not known. */
export function pullPercent(p: Pick<PullProgress, 'completed' | 'total'>): number | null {
  if (p.total <= 0) return null
  return Math.min(100, Math.floor((100 * p.completed) / p.total))
}

/** Tokens per second of a reply, one decimal; null without numbers. */
export function tokensPerSecond(evalCount: number, evalDurationNs: number): number | null {
  if (evalCount <= 0 || evalDurationNs <= 0) return null
  return Math.round((evalCount / (evalDurationNs / 1e9)) * 10) / 10
}

/** A reply that starts with <think>…</think>: the reasoning and the answer. */
export function splitThinking(text: string): { thinking: string; answer: string } {
  const start = text.trimStart()
  if (!start.startsWith('<think>')) return { thinking: '', answer: text }
  const body = start.slice('<think>'.length)
  const end = body.indexOf('</think>')
  if (end < 0) return { thinking: body.trim(), answer: '' }
  return { thinking: body.slice(0, end).trim(), answer: body.slice(end + '</think>'.length).trim() }
}

/** Ollama's tag defaults to latest: "llama3.2" is "llama3.2:latest". Names ignore case. */
function withTag(name: string): string {
  const n = name.trim().toLowerCase()
  const last = n.slice(n.lastIndexOf('/') + 1)
  return last.includes(':') ? n : `${n}:latest`
}

/** Whether name is one of the models, as Ollama would read the name. */
export function isInstalled(models: Pick<OllamaModel, 'name'>[], name: string): boolean {
  const want = withTag(name)
  return models.some((m) => withTag(m.name) === want)
}

const AGE_UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 31_536_000],
  ['month', 2_592_000],
  ['week', 604_800],
  ['day', 86_400],
  ['hour', 3_600],
  ['minute', 60],
]

/** "2 days ago" in the UI's language; the text itself when unreadable. */
export function age(rfc3339: string, now: number, locale: string): string {
  // Ollama writes nanoseconds; Date reads milliseconds.
  const t = Date.parse(rfc3339.replace(/(\.\d{3})\d+/, '$1'))
  if (Number.isNaN(t)) return rfc3339
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
  const s = Math.max(0, (now - t) / 1000)
  for (const [unit, len] of AGE_UNITS) {
    if (s >= len) return rtf.format(-Math.floor(s / len), unit)
  }
  return rtf.format(0, 'second')
}

/** A reply cut into prose and ``` fenced code; a fence still open is code. */
export function fences(text: string): { code: boolean; text: string }[] {
  const out: { code: boolean; text: string }[] = []
  const fence = /^```[^\n]*(?:\n|$)/gm
  let last = 0
  let code = false
  for (let m = fence.exec(text); m; m = fence.exec(text)) {
    const part = text.slice(last, m.index)
    if (part) out.push({ code, text: part })
    code = !code
    last = m.index + m[0].length
  }
  const rest = text.slice(last)
  if (rest) out.push({ code, text: rest })
  return out
}

/** The same instance, however often Find hands it out again. */
export function instanceKey(i: Pick<ShownInstance, 'id' | 'host' | 'port'>): string {
  return `${i.id}|${i.host}:${i.port}`
}

/**
 * Whether pulling name needs the Update confirmation: it replaces an
 * installed model, or the list is not known, so it might.
 */
export function needsConfirm(models: Pick<OllamaModel, 'name'>[] | null, name: string): boolean {
  return models === null || isInstalled(models, name)
}

export type Pane = 'offline' | 'loading' | 'none' | 'error' | 'panes'

/**
 * What the window shows beside the instances. An instance added by hand is
 * usable while Find still runs or after it failed (an anti-goal otherwise).
 */
export function paneFor(
  connected: boolean,
  found: OllamaFound | null,
  selected: ShownInstance | undefined,
): Pane {
  if (!connected) return 'offline'
  if (selected) return selected.error ? 'error' : 'panes'
  return found === null ? 'loading' : 'none'
}

/** What Find leaves when it fails: what it saw before, else nothing found. */
export function findFailed(prev: OllamaFound | null): OllamaFound {
  return prev ?? { instances: [], docker: 'error' }
}
