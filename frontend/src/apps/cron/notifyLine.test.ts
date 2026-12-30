import { describe, expect, it } from 'vitest'

import { jobLabel, splitNotify, withNotify } from './notifyLine'

describe('a cron job that reports its failure', () => {
  it('wraps the command and names it by its program', () => {
    const line = withNotify('/opt/backup.sh --full > /var/log/b.log 2>&1', 'zalo')
    expect(line).toBe(
      '( /opt/backup.sh --full > /var/log/b.log 2>&1 ) || "$HOME/.local/bin/davish-notify" -c zalo "cron failed on $(hostname): backup.sh"',
    )
    expect(line).not.toMatch(/%/)
  })

  it('reads the line back into its command and channel', () => {
    const cmd = 'cd /srv/app && npm run sync; echo done'
    expect(splitNotify(withNotify(cmd, 'ops'))).toEqual({ command: cmd, channel: 'ops' })
    expect(splitNotify('/opt/backup.sh')).toBeNull()
    // A suffix someone typed differently is left as the command.
    expect(splitNotify('x || davish-notify -c ops hi')).toBeNull()
  })

  it('keeps quotes and dollars out of the message', () => {
    expect(jobLabel('"$(rm -rf /)" x')).toBe('rm')
    expect(jobLabel('')).toBe('job')
    expect(() => withNotify('x', 'bad name')).toThrow()
  })
})
