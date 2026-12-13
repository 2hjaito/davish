import { describe, expect, it } from 'vitest'

import type { AppListing, AppNote } from '../api/servers'
import { mockTabby, mockVoltius, noteText, skipText } from './appimport'

const NOTES: AppNote[] = [
  'password',
  'keyInApp',
  'keyMissing',
  'moreKeys',
  'proxy',
  'tunnel',
  'knock',
  'netbird',
  'jumpMissing',
]

describe('Tabby and Voltius import helpers', () => {
  it('has a text for every note', () => {
    for (const n of NOTES) expect(noteText(n, 'Tabby'), n).toMatch(/\S/)
  })

  it('names the app that keeps the key', () => {
    expect(noteText('keyInApp', 'Voltius')).toContain('Voltius')
  })

  it('marks a password in the Voltius preview only when asked', () => {
    expect(mockVoltius().sessions.some((s) => s.passwordImported)).toBe(false)
    const asked = mockVoltius(true).sessions.filter((s) => s.passwordImported)
    expect(asked.length).toBeGreaterThan(0)
    for (const s of asked) expect(s.notes ?? []).not.toContain('password')
  })

  it('names the host or user Davish refused', () => {
    expect(skipText({ name: 'x', reason: 'badHost', detail: 'web_01' })).toContain('web_01')
    expect(skipText({ name: 'x', reason: 'badUser', detail: 'a b' })).toContain('a b')
    expect(skipText({ name: 'x', reason: 'protocol' })).toMatch(/\S/)
    expect(skipText({ name: 'x', reason: 'noHost' })).toMatch(/\S/)
  })

  it.each([
    ['Tabby', mockTabby],
    ['Voltius', mockVoltius],
  ])('gives the %s preview a sample of every kind of row', (_app, mock: () => AppListing) => {
    const l = mock()
    expect(l.sessions.some((s) => s.exists)).toBe(true)
    expect(l.sessions.some((s) => (s.notes ?? []).length > 0)).toBe(true)
    expect(l.sessions.some((s) => s.via)).toBe(true)
    expect(l.sessions.some((s) => s.group)).toBe(true)
    expect(l.skipped.length).toBeGreaterThan(0)
    // The dialog keys its rows by id.
    expect(new Set(l.sessions.map((s) => s.id)).size).toBe(l.sessions.length)
  })
})
