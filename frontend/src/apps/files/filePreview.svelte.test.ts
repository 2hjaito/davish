import { afterEach, describe, expect, it, vi } from 'vitest'

import { PREVIEW_DELAY_MS, PREVIEW_TEXT_MAX } from './details'
import { FilePreview } from './filePreview.svelte'

const file = (name: string, size = 100) => ({ name, path: '/srv/' + name, dir: false, size })
const bytes = (s: string) => new TextEncoder().encode(s)

function io() {
  const reads: string[] = []
  const released: string[] = []
  const answers: ((b: Uint8Array) => void)[] = []
  let refuse: (e: unknown) => void = () => {}
  const preview = new FilePreview(
    {
      read: (_id, path) => {
        reads.push(path)
        return new Promise((a, r) => {
          answers.push(a)
          refuse = r
        })
      },
      pictureURL: (_id, path) => Promise.resolve('url:' + path),
      release: (url) => released.push(url),
    },
    true,
    0,
  )
  return {
    preview,
    reads,
    released,
    answer: (s: string) => answers.at(-1)?.(bytes(s)),
    answerTo: (i: number, s: string) => answers[i]?.(bytes(s)),
    refuse: () => refuse(new Error('denied')),
  }
}

const settled = () => new Promise((r) => setTimeout(r))

describe('FilePreview', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('shows the first lines of a text file such as CLAUDE.md', async () => {
    const s = io()
    s.preview.show('s1', file('CLAUDE.md', 4300))
    expect(s.reads).toEqual(['/srv/CLAUDE.md'])
    s.answer('# Project\n\nRules')
    await settled()
    expect(s.preview.shown).toEqual({ kind: 'text', text: '# Project\n\nRules' })
  })

  it('says a file is binary, or could not be read', async () => {
    const s = io()
    s.preview.show('s1', file('app'))
    s.answer('\u007fELF\u0000')
    await settled()
    expect(s.preview.shown).toEqual({ kind: 'binary' })
    s.preview.show('s1', file('locked.txt'))
    s.refuse()
    await settled()
    expect(s.preview.shown).toEqual({ kind: 'unreadable' })
  })

  it('reads nothing of a file too large, and says so', () => {
    const s = io()
    s.preview.show('s1', file('big.log', PREVIEW_TEXT_MAX + 1))
    expect(s.reads).toEqual([])
    expect(s.preview.shown).toEqual({ kind: 'tooLarge' })
  })

  // Picking .env while the screen is shared must not put its passwords on it.
  it('names a file that may hold secrets without reading it, until asked', async () => {
    const s = io()
    s.preview.show('s1', file('.env'))
    expect(s.reads).toEqual([])
    expect(s.preview.shown).toEqual({ kind: 'secret' })
    s.preview.show('s1', file('.env'), true)
    expect(s.reads).toEqual(['/srv/.env'])
    s.answer('DB_PASSWORD=x')
    await settled()
    expect(s.preview.shown).toEqual({ kind: 'text', text: 'DB_PASSWORD=x' })
  })

  it('drops the answer for a file no longer selected', async () => {
    const s = io()
    s.preview.show('s1', file('a.txt'))
    s.preview.show('s1', file('b.txt'))
    s.answerTo(0, 'old')
    await settled()
    expect(s.preview.shown).toEqual({ kind: 'none' })
    s.answerTo(1, 'new')
    await settled()
    expect(s.preview.shown).toEqual({ kind: 'text', text: 'new' })
  })

  it('shows a picture and lets its URL go when the selection moves on', async () => {
    const s = io()
    s.preview.show('s1', file('lake.jpg', 500_000))
    await settled()
    expect(s.preview.shown).toEqual({ kind: 'picture', url: 'url:/srv/lake.jpg' })
    s.preview.stop()
    expect(s.released).toEqual(['url:/srv/lake.jpg'])
  })

  it('reads a file only once it has stayed selected', () => {
    vi.useFakeTimers()
    const reads: string[] = []
    const preview = new FilePreview({
      read: (_id, path) => {
        reads.push(path)
        return new Promise(() => {})
      },
      pictureURL: () => Promise.resolve(''),
      release: () => {},
    })
    for (const n of ['a.txt', 'b.txt', 'c.txt']) {
      preview.show('s1', file(n))
      vi.advanceTimersByTime(PREVIEW_DELAY_MS / 2)
    }
    vi.advanceTimersByTime(PREVIEW_DELAY_MS)
    expect(reads).toEqual(['/srv/c.txt'])
  })
})
