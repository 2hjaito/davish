import { describe, expect, it } from 'vitest'

import { Conversation, oneLine } from './conversation.svelte'

const started = () => {
  const c = new Conversation()
  c.session = 's1'
  c.ask('why slow?')
  return c
}

describe('Conversation', () => {
  it('builds an answer from text and tool steps', () => {
    const c = started()
    c.apply({ session: 's1', kind: 'ready' })
    c.apply({ session: 's1', kind: 'tool', id: 't1', tool: 'disk_usage', input: { server: 'a' } })
    expect(c.busy).toBe(true)
    c.apply({ session: 's1', kind: 'toolResult', id: 't1', text: '/ 91%' })
    c.apply({ session: 's1', kind: 'text', text: 'The disk is full.' })
    c.apply({ session: 's1', kind: 'done' })
    const a = c.turns[1]!
    expect(c.busy).toBe(false)
    expect(a.parts).toEqual([
      {
        kind: 'tool',
        id: 't1',
        tool: 'disk_usage',
        input: { server: 'a' },
        result: '/ 91%',
        failed: false,
        done: true,
      },
      { kind: 'text', text: 'The disk is full.' },
    ])
  })

  it('ignores another conversation, and events before it started', () => {
    const c = started()
    c.apply({ session: 'other', kind: 'text', text: 'not mine' })
    c.session = null
    c.apply({ session: 's1', kind: 'text', text: 'too early' })
    expect(c.turns[1]?.parts).toEqual([])
  })

  it('shows a failed turn and an agent that ended', () => {
    const c = started()
    c.apply({ session: 's1', kind: 'done', failed: true, text: 'Please run /login' })
    expect(c.turns[1]?.error).toBe('Please run /login')
    c.ask('again')
    c.apply({ session: 's1', kind: 'exit', failed: true, text: 'killed' })
    expect(c.ended).toBe(true)
    expect(c.endError).toBe('killed')
    expect(c.turns[3]).toMatchObject({ busy: false, error: 'killed' })
  })

  it('keeps a stopped answer stopped when the agent exits', () => {
    const c = started()
    c.stop()
    c.apply({ session: 's1', kind: 'exit' })
    expect(c.turns[1]).toMatchObject({ busy: false, stopped: true, error: '' })
  })
})

describe('oneLine', () => {
  it('offers one line, never several or control characters', () => {
    expect(oneLine('  df -h /var\n')).toBe('df -h /var')
    expect(oneLine('cd /tmp\nrm -rf x')).toBeNull()
    expect(oneLine('echo a\rreboot')).toBeNull()
    expect(oneLine('printf \u001b[2J')).toBeNull()
    expect(oneLine('')).toBeNull()
  })
})
