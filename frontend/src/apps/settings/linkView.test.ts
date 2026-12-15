import { describe, expect, it } from 'vitest'
import type { LinkEntry, LinkPreview } from '../../lib/api/sync'
import { allDecided, entryLabel, stampDate } from './linkView'

const words = {
  types: { server: 'Server', setting: 'Setting', snippet: 'Saved command' },
  newerHere: 'newer here',
  newerAccount: 'newer in the account',
  keptDeleted: 'deleted in the account',
  keptInvalid: 'other devices could not read it',
}

const entry = (over: Partial<LinkEntry>): LinkEntry => ({
  type: 'server',
  localId: 'a',
  name: 'web',
  ...over,
})

describe('stampDate', () => {
  it('reads a backup stamp as UTC', () => {
    const want = new Date(Date.UTC(2026, 11, 10, 4, 5, 6)).toLocaleString('en')
    expect(stampDate('20261210T040506Z', 'en')).toBe(want)
  })
  it('leaves anything else as it is', () => {
    expect(stampDate('../etc/passwd', 'en')).toBe('../etc/passwd')
    expect(stampDate('20261210T040506', 'en')).toBe('20261210T040506')
  })
})

describe('allDecided', () => {
  const preview = {
    pairs: [
      { here: entry({ localId: 'h1' }), account: entry({ localId: 'a1' }) },
      { here: entry({ localId: 'h2' }), account: entry({ localId: 'a2' }) },
    ],
  } as unknown as LinkPreview

  it('needs an answer for every pair, Keep both counting as one', () => {
    expect(allDecided(preview, {})).toBe(false)
    expect(allDecided(preview, { h1: true })).toBe(false)
    expect(allDecided(preview, { h1: true, h2: false })).toBe(true)
  })
  it('does not take the account side id as an answer', () => {
    expect(allDecided(preview, { a1: true, a2: true })).toBe(false)
  })
  it('holds for a preview without pairs', () => {
    expect(allDecided({ pairs: [] } as unknown as LinkPreview, {})).toBe(true)
  })
})

describe('entryLabel', () => {
  it('names the type, the item and its host', () => {
    expect(entryLabel(entry({ host: 'web.example' }), words)).toBe('Server: web · web.example')
  })
  it('says which side is newer, and why an item is kept', () => {
    expect(entryLabel(entry({ type: 'setting', name: 'theme', newer: 'account' }), words)).toBe(
      'Setting: theme (newer in the account)',
    )
    expect(entryLabel(entry({ note: 'invalid' }), words)).toBe(
      'Server: web (other devices could not read it)',
    )
  })
})
