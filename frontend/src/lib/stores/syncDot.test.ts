import { describe, expect, it } from 'vitest'
import { syncDot } from './syncDot.svelte'

describe('syncDot', () => {
  it('shows only what needs the person', () => {
    for (const state of ['idle', 'syncing', 'stopped', 'not-linked'] as const) {
      syncDot.set({ state })
      expect(syncDot.state).toBe('')
    }
    syncDot.set({ state: 'locked' })
    expect(syncDot.state).toBe('locked')
    syncDot.set({ state: 'signed-out' })
    expect(syncDot.state).toBe('signed-out')
    syncDot.set({ state: 'failing', failures: 3 })
    expect(syncDot.state).toBe('failing')
    syncDot.set({ state: 'needs-decision' })
    expect(syncDot.state).toBe('needs-decision')
  })

  it('stays quiet while offline for a short time', () => {
    syncDot.set({ state: 'offline', failures: 2 })
    expect(syncDot.state).toBe('')
    syncDot.set({ state: 'offline', failures: 6 })
    expect(syncDot.state).toBe('offline')
    syncDot.set({ state: 'idle' })
    expect(syncDot.state).toBe('')
  })
})
