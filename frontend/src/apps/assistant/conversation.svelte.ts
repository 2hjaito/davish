// One conversation with the Assistant's agent: the turns as the window
// draws them, built from the backend's events (ADR 0049).
import type { AssistantEvent } from '../../lib/api/events'

/** A step of an answer: some text, or a tool the agent called. */
export type Part =
  | { kind: 'text'; text: string }
  | {
      kind: 'tool'
      id: string
      tool: string
      input: Record<string, unknown>
      /** What the tool answered, once it has. */
      result: string
      failed: boolean
      done: boolean
    }

export interface Turn {
  role: 'user' | 'assistant'
  /** The question, for the user's turn. */
  text: string
  parts: Part[]
  busy: boolean
  stopped: boolean
  error: string
}

const turn = (role: Turn['role'], text = ''): Turn => ({
  role,
  text,
  parts: [],
  busy: role === 'assistant',
  stopped: false,
  error: '',
})

export class Conversation {
  turns = $state<Turn[]>([])
  /** The backend's id, once started; events for other ids are ignored. */
  session = $state<string | null>(null)
  /** The agent's process has ended: a new conversation is needed. */
  ended = $state(false)
  /** Why it ended, when it ended badly. */
  endError = $state('')

  /** The answer being written, if any. */
  get busy(): boolean {
    return this.turns.at(-1)?.busy ?? false
  }

  /** Adds the question and an answer waiting for the agent. */
  ask(text: string) {
    this.turns.push(turn('user', text), turn('assistant'))
  }

  /** The last answer: an error instead of what was coming. */
  fail(message: string) {
    const last = this.answer()
    if (!last) return
    last.busy = false
    last.error = message
  }

  /** The user pressed Stop. */
  stop() {
    const last = this.answer()
    if (last?.busy) {
      last.busy = false
      last.stopped = true
    }
  }

  private answer(): Turn | undefined {
    const last = this.turns.at(-1)
    return last?.role === 'assistant' ? last : undefined
  }

  apply(e: AssistantEvent) {
    if (!this.session || e.session !== this.session) return
    const last = this.answer()
    switch (e.kind) {
      case 'text':
        if (last && e.text) last.parts.push({ kind: 'text', text: e.text })
        break
      case 'tool':
        last?.parts.push({
          kind: 'tool',
          id: e.id ?? '',
          tool: e.tool ?? '',
          input: e.input ?? {},
          result: '',
          failed: false,
          done: false,
        })
        break
      case 'toolResult':
        for (const p of last?.parts ?? []) {
          if (p.kind === 'tool' && p.id === e.id) {
            p.result = e.text ?? ''
            p.failed = !!e.failed
            p.done = true
          }
        }
        break
      case 'done':
        if (last?.busy) {
          last.busy = false
          if (e.failed) last.error = e.text ?? ''
        }
        break
      case 'error':
        this.fail(e.text ?? '')
        break
      case 'exit':
        this.ended = true
        if (e.failed) this.endError = e.text ?? ''
        if (last?.busy) {
          last.busy = false
          if (!last.stopped) last.error = e.text ?? ''
        }
        break
    }
  }
}

/**
 * The command a code block holds, when it can be typed at a prompt: one
 * line, no control characters. A block of several lines is only copied:
 * typed into a shell, each new line would run what is before it.
 */
export function oneLine(code: string): string | null {
  const text = code.trim()
  // eslint-disable-next-line no-control-regex
  if (!text || text.length > 2000 || /[\u0000-\u001f\u007f]/.test(text)) return null
  return text
}
