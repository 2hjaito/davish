import { describe, expect, it } from 'vitest'

import type { OllamaFound, OllamaInstance, OllamaModel, PullProgress } from '../../lib/api/ollama'
import {
  age,
  fences,
  findFailed,
  isInstalled,
  mergeInstances,
  needsConfirm,
  paneFor,
  pullPercent,
  splitThinking,
  tokensPerSecond,
} from './ollama'

const found: OllamaInstance[] = [
  { id: 'container:ollama', name: 'ollama', source: 'container', host: '127.0.0.1', port: 11435 },
]

describe('mergeInstances', () => {
  it('lists found instances first and drops a hand-added duplicate', () => {
    const r = mergeInstances(found, [
      { host: '127.0.0.1', port: 11435 },
      { host: '10.0.0.5', port: 11434 },
    ])
    expect(r.map((i) => i.id)).toEqual(['container:ollama', 'manual:10.0.0.5:11434'])
    expect(r[1]).toMatchObject({
      source: 'manual',
      name: '10.0.0.5:11434',
      host: '10.0.0.5',
      port: 11434,
    })
  })

  it('treats localhost as 127.0.0.1 when looking for duplicates', () => {
    expect(mergeInstances(found, [{ host: 'localhost', port: 11435 }])).toHaveLength(1)
  })
})

describe('pullPercent', () => {
  it('shows no percent before the size is known', () => {
    expect(pullPercent({ completed: 0, total: 0 } as PullProgress)).toBeNull()
  })

  it('rounds down, so 100 means done', () => {
    expect(pullPercent({ completed: 1250, total: 1500 } as PullProgress)).toBe(83)
    expect(pullPercent({ completed: 1499, total: 1500 } as PullProgress)).toBe(99)
  })
})

describe('tokensPerSecond', () => {
  it('computes tokens per second with one decimal', () => {
    expect(tokensPerSecond(42, 2_000_000_000)).toBe(21)
    expect(tokensPerSecond(100, 3_000_000_000)).toBe(33.3)
  })

  it('is null without numbers', () => {
    expect(tokensPerSecond(0, 0)).toBeNull()
    expect(tokensPerSecond(10, 0)).toBeNull()
  })
})

describe('splitThinking', () => {
  it('splits a leading think block', () => {
    expect(splitThinking('<think>hmm</think>\nHi')).toEqual({ thinking: 'hmm', answer: 'Hi' })
  })

  it('keeps an unclosed block as thinking', () => {
    expect(splitThinking('<think>still')).toEqual({ thinking: 'still', answer: '' })
  })

  it('leaves a plain reply alone', () => {
    expect(splitThinking('Hi')).toEqual({ thinking: '', answer: 'Hi' })
    expect(splitThinking('Use <think> tags')).toEqual({ thinking: '', answer: 'Use <think> tags' })
  })
})

describe('isInstalled', () => {
  const m = (name: string) => ({ name }) as OllamaModel

  it('treats a name without tag as :latest', () => {
    expect(isInstalled([m('llama3.2:latest')], 'llama3.2')).toBe(true)
    expect(isInstalled([m('llama3.2:3b')], 'llama3.2')).toBe(false)
    expect(isInstalled([m('llama3.2:3b')], 'llama3.2:3b')).toBe(true)
  })

  it('ignores surrounding spaces', () => {
    expect(isInstalled([m('llama3.2:3b')], ' llama3.2:3b ')).toBe(true)
  })
})

describe('age', () => {
  const now = Date.parse('2026-12-02T12:00:00Z')

  it('says how long ago, in the largest whole unit', () => {
    expect(age('2026-11-30T09:00:00+00:00', now, 'en-US')).toBe('2 days ago')
    expect(age('2026-12-02T11:15:00Z', now, 'en-US')).toBe('45 minutes ago')
    expect(age('2026-09-01T12:00:00Z', now, 'en-US')).toBe('3 months ago')
    expect(age('2026-12-02T11:59:58Z', now, 'en-US')).toBe('now')
  })

  it('reads Ollama’s nanosecond timestamps', () => {
    expect(age('2026-12-01T12:00:00.123456789+01:00', now, 'en-US')).toBe('yesterday')
  })

  it('keeps text it cannot read', () => {
    expect(age('soon', now, 'en-US')).toBe('soon')
  })
})

describe('fences', () => {
  it('splits text and fenced code', () => {
    expect(fences('Run this:\n```sh\nls -la\n```\nDone.')).toEqual([
      { code: false, text: 'Run this:\n' },
      { code: true, text: 'ls -la\n' },
      { code: false, text: 'Done.' },
    ])
  })

  it('shows a fence still being written as code', () => {
    expect(fences('Here:\n```py\nprint(1)')).toEqual([
      { code: false, text: 'Here:\n' },
      { code: true, text: 'print(1)' },
    ])
  })

  it('leaves plain text whole', () => {
    expect(fences('Hello')).toEqual([{ code: false, text: 'Hello' }])
    expect(fences('')).toEqual([])
  })
})

describe('isInstalled, letter case', () => {
  it('matches names whatever their case, as Ollama does', () => {
    expect(isInstalled([{ name: 'llama3.2:3b' } as OllamaModel], 'Llama3.2:3B')).toBe(true)
  })
})

describe('needsConfirm', () => {
  const m = (name: string) => ({ name }) as OllamaModel

  it('asks before replacing an installed model', () => {
    expect(needsConfirm([m('llama3.2:3b')], 'llama3.2:3b')).toBe(true)
    expect(needsConfirm([m('llama3.2:3b')], 'gemma3:4b')).toBe(false)
  })

  it('asks while the list is not known, since it may replace one', () => {
    expect(needsConfirm(null, 'gemma3:4b')).toBe(true)
  })
})

describe('paneFor', () => {
  const manual = {
    id: 'manual:10.0.0.5:11434',
    name: '10.0.0.5:11434',
    source: 'manual' as const,
    host: '10.0.0.5',
    port: 11434,
    version: '0.12.3',
  }

  it('lets an instance added by hand be used while Find still runs', () => {
    expect(paneFor(true, null, manual)).toBe('panes')
  })

  it('waits for Find when nothing is listed yet', () => {
    expect(paneFor(true, null, undefined)).toBe('loading')
  })

  it('says nothing was found once Find is done', () => {
    expect(paneFor(true, { instances: [], docker: 'none' }, undefined)).toBe('none')
  })

  it('shows why an instance does not answer', () => {
    expect(
      paneFor(true, null, { ...manual, version: undefined, error: 'OLLAMA_UNREACHABLE' }),
    ).toBe('error')
  })

  it('needs the server first', () => {
    expect(paneFor(false, null, manual)).toBe('offline')
  })
})

describe('findFailed', () => {
  it('keeps what an earlier Find saw', () => {
    const prev: OllamaFound = { instances: [found[0]!], docker: 'ok' }
    expect(findFailed(prev)).toBe(prev)
  })

  it('lists nothing found the first time, so instances added by hand still show', () => {
    expect(findFailed(null)).toEqual({ instances: [], docker: 'error' })
  })
})
