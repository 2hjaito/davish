import { describe, expect, it } from 'vitest'

import { workspaceToOpen } from './workspace'

const ssh = (id: string) => ({ id, protocol: 'ssh' as const })
const rdp = (id: string) => ({ id, protocol: 'rdp' as const })

describe('workspaceToOpen', () => {
  it('keeps a saved SSH or SFTP server', () => {
    const list = [rdp('a'), ssh('b'), { id: 'c', protocol: 'sftp' as const }]
    expect(workspaceToOpen(list, 'b')).toBe('b')
    expect(workspaceToOpen(list, 'c')).toBe('c')
  })

  it('does not restore an RDP server, which would launch the client', () => {
    expect(workspaceToOpen([rdp('a'), ssh('b')], 'a')).toBe('b')
  })

  it('after a delete, skips a leading RDP server', () => {
    expect(workspaceToOpen([rdp('first'), ssh('next')], '')).toBe('next')
  })

  it('is empty when every remaining server is RDP', () => {
    expect(workspaceToOpen([rdp('a'), rdp('b')], 'a')).toBe('')
  })

  it('is empty when nothing is saved', () => {
    expect(workspaceToOpen([], 'gone')).toBe('')
  })
})
