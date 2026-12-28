import { describe, expect, it, vi } from 'vitest'

vi.mock('../i18n', () => ({
  t: {
    widgets: {
      waiting: 'waiting',
      connecting: 'connecting',
      notConnected: 'not connected',
      failedConn: (c: string) => `failed ${c}`,
    },
  },
}))

const { waitingText } = await import('./waiting')

describe('waitingText', () => {
  it('says why no reading comes', () => {
    expect(waitingText({ state: 'failed', error: 'CONN_AGENT_UNAVAILABLE' })).toBe(
      'failed CONN_AGENT_UNAVAILABLE',
    )
    expect(waitingText({ state: 'disconnected' })).toBe('not connected')
    expect(waitingText({ state: 'reconnecting' })).toBe('connecting')
    expect(waitingText({ state: 'connected' })).toBe('waiting')
    expect(waitingText(undefined)).toBe('waiting')
  })
})
