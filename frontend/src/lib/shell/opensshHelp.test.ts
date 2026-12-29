import { describe, expect, it } from 'vitest'

import { opensshHelp } from './opensshHelp'

describe('opensshHelp', () => {
  it('returns the removal command for a mismatch', () => {
    expect(
      opensshHelp({
        error: 'CONN_HOSTKEY_OPENSSH',
        removeCommand: 'ssh-keygen -R "192.168.50.173" -f "C:\\Users\\alice\\.ssh\\known_hosts"',
      }),
    ).toEqual({
      command: 'ssh-keygen -R "192.168.50.173" -f "C:\\Users\\alice\\.ssh\\known_hosts"',
      revoked: false,
    })
  })

  it('offers no command when the key is @revoked', () => {
    expect(
      opensshHelp({
        error: 'CONN_HOSTKEY_OPENSSH',
        hostKeyRevoked: true,
        removeCommand: 'ssh-keygen -R "srv.example" -f "/home/alice/.ssh/known_hosts"',
      }),
    ).toEqual({ command: '', revoked: true })
  })

  it('is silent for any other failure', () => {
    expect(
      opensshHelp({ error: 'CONN_HOSTKEY_CHANGED', removeCommand: 'ssh-keygen -R x' }),
    ).toBeNull()
  })
})
