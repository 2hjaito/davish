import { describe, expect, it } from 'vitest'

import { retryOnNetwork } from './retry'

describe('retryOnNetwork', () => {
  it('retries network failures only', () => {
    expect(
      retryOnNetwork([
        { id: 'a', state: 'failed', error: 'CONN_UNREACHABLE' },
        { id: 'b', state: 'failed', error: 'CONN_AGENT_UNAVAILABLE' },
        { id: 'c', state: 'failed', error: 'CONN_HOSTKEY_UNKNOWN' },
        { id: 'd', state: 'connected' },
        { id: 'e', state: 'failed' },
        { id: 'f', state: 'failed', error: 'CONN_AUTH_FAILED' },
      ]),
    ).toEqual(['a', 'e'])
  })
})
