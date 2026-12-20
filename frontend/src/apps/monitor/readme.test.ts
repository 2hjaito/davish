import { describe, expect, it } from 'vitest'

import { programOf, type ReadmeData, type ReadmeWords, renderReadme, servicesOf } from './readme'

const w: ReadmeWords = {
  generated: (d) => `Written by Davish on ${d}`,
  system: 'System',
  websites: 'Websites',
  services: 'Services',
  containers: 'Containers',
  ports: 'Listening ports',
  cron: 'Scheduled jobs',
  notes: 'Notes',
  notesEmpty: 'No notes yet.',
  none: 'None.',
  unreadable: (why) => `Could not be read: ${why}`,
  https: (until) => `HTTPS until ${until}`,
  httpsNoDate: 'HTTPS',
  httpOnly: 'HTTP only',
  disabled: 'off',
  publicPort: 'open to the Internet',
  threads: (n) => `${n} threads`,
}

const base: ReadmeData = {
  name: 'web-1',
  host: '203.0.113.10',
  at: new Date('2026-12-18T08:00:00Z'),
  notes: '',
}

describe('server README', () => {
  it('writes every part that was read, in order', () => {
    const text = renderReadme(
      {
        ...base,
        system: { os: 'Ubuntu 24.04', threads: 4, memTotal: 8 * 1024 ** 3, virt: 'kvm' },
        sites: {
          items: [
            {
              names: ['shop.example.com'],
              serves: ['http://127.0.0.1:3000'],
              https: true,
              expires: 1802563200,
              enabled: true,
            },
            { names: ['old.example.com'], serves: ['/var/www/old'], https: false, enabled: false },
          ],
        },
        services: { items: ['myapp', 'nginx'] },
        containers: {
          items: [{ name: 'shop-db', image: 'postgres:16', state: 'running', ports: '5432/tcp' }],
        },
        ports: {
          items: [
            { port: 443, process: 'nginx', exposed: 'yes' },
            { port: 5432, exposed: 'no' },
          ],
        },
        cron: { items: [{ when: '0 3 * * *', program: '/opt/backup.sh' }] },
        notes: 'Client: ACME\n- deploy from main',
      },
      w,
    )
    expect(text).toBe(
      [
        '# web-1 (203.0.113.10)',
        '',
        '_Written by Davish on 2026-12-18_',
        '',
        '## System',
        '',
        'Ubuntu 24.04 · 4 threads · 8.0 GB RAM · kvm',
        '',
        '## Websites',
        '',
        '- shop.example.com → `http://127.0.0.1:3000` · HTTPS until 2027-02-14',
        '- old.example.com → `/var/www/old` · HTTP only · off',
        '',
        '## Services',
        '',
        '- `myapp`',
        '- `nginx`',
        '',
        '## Containers',
        '',
        '- `shop-db` (postgres:16) · running · `5432/tcp`',
        '',
        '## Listening ports',
        '',
        '- 443 `nginx` · open to the Internet',
        '- 5432',
        '',
        '## Scheduled jobs',
        '',
        '- `0 3 * * *` `/opt/backup.sh`',
        '',
        '## Notes',
        '',
        'Client: ACME\n- deploy from main',
        '',
      ].join('\n'),
    )
  })

  it('says what could not be read, leaves out what the server lacks', () => {
    const text = renderReadme(
      { ...base, sites: undefined, services: { error: 'permission denied' }, cron: { items: [] } },
      w,
    )
    expect(text).not.toContain('## Websites')
    expect(text).toContain('## Services\n\n_Could not be read: permission denied_')
    expect(text).toContain('## Scheduled jobs\n\n_None._')
    expect(text).toContain('## Notes\n\n_No notes yet._')
  })

  it('keeps names from the server from turning into Markdown', () => {
    const text = renderReadme(
      {
        ...base,
        name: '# evil',
        containers: {
          items: [{ name: 'a`b', image: '[x](http://e)', state: 'up\n# h', ports: '' }],
        },
      },
      w,
    )
    expect(text).toContain('# \\# evil (203.0.113.10)')
    expect(text).toContain('- `` a`b `` (\\[x\\](http://e)) · up \\# h')
  })

  it('lists the services that say what the server is for', () => {
    const units = [
      { name: 'nginx.service', active: 'active', sub: 'running' },
      { name: 'systemd-journald.service', active: 'active', sub: 'running' },
      { name: 'ssh.service', active: 'active', sub: 'running' },
      { name: 'myapp.service', active: 'active', sub: 'running' },
      { name: 'old.service', active: 'inactive', sub: 'dead' },
      { name: 'backup.timer', active: 'active', sub: 'waiting' },
    ]
    expect(servicesOf(units)).toEqual(['myapp', 'nginx'])
  })

  it('keeps only the program of a cron command, never its arguments', () => {
    expect(programOf('/opt/backup.sh --to s3://bucket')).toBe('/opt/backup.sh')
    expect(programOf('PGPASSWORD=hunter2 pg_dump -U app shop > /tmp/x')).toBe('pg_dump')
    expect(programOf('mysqldump -psecret db')).toBe('mysqldump')
    expect(programOf('cd /srv && ./run.sh')).toBe('cd')
    expect(programOf('certbot;rm -rf /')).toBe('certbot')
  })
})
