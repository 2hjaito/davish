import { describe, expect, it } from 'vitest'
import { t } from '../../lib/i18n'
import { accountName, checkUserForm } from './formCheck'

const c = t.access.check

describe('checkUserForm', () => {
  it('sends a name typed with capitals in lower case', () => {
    expect(accountName(' Hood ')).toBe('hood')
    expect(checkUserForm('Hood', ['/srv/team'])).toBe('')
  })

  it('names what internal/access refuses in a name', () => {
    for (const n of ['', 'a', '1abc', 'ab_c', 'a'.repeat(22), 'g-team', 'tên'])
      expect(checkUserForm(n, []), n).toBe(c.name)
    expect(checkUserForm('a'.repeat(21), [])).toBe('')
  })

  it('refuses a folder under /root, with what to do instead', () => {
    expect(checkUserForm('hood', ['/root/projects/intern'])).toBe(
      c.refused('/root/projects/intern'),
    )
    expect(c.refused('/root/x')).toContain('/srv/team')
  })

  it('refuses the folders internal/access refuses', () => {
    for (const f of ['/etc/ssh/x', '/proc/1', '/var/lib/docker/v', '/dev', '/root'])
      expect(checkUserForm('hood', [f]), f).toBe(c.refused(f))
    for (const f of ['/', '/etc', '/home', '/var', '/srv', '/opt', '/tmp'])
      expect(checkUserForm('hood', [f]), f).toBe(c.wide(f))
    for (const f of [
      'var/www',
      '/var/www/',
      '/var//www',
      '/var/../etc',
      '/var/./www',
      '/a;b',
      '/a$b',
    ])
      expect(checkUserForm('hood', [f]), f).toBe(c.bad(f))
    expect(checkUserForm('hood', ['/srv/a', '/srv/a'])).toBe(c.twice('/srv/a'))
    expect(
      checkUserForm(
        'hood',
        Array.from({ length: 21 }, (_, i) => `/srv/${i}`),
      ),
    ).toBe(c.tooMany)
  })

  it('lets folders inside the wide ones through', () => {
    expect(
      checkUserForm('hood', ['/var/www/site', '/home/dang/shared', '/srv/team', '/opt/app']),
    ).toBe('')
  })
})
