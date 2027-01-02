import { describe, expect, it } from 'vitest'
import type { Caps } from '../api/users'
import { t } from '../i18n'
import { containerRefused, rightsReason, serviceRefused } from './rights'

const base: Caps = { root: false, groups: ['hood'], sudo: 'none', commands: [], podman: false }

describe('rights', () => {
  it('blocks only what is certain', () => {
    expect(rightsReason('docker', base)).toBe(t.launchpad.noDocker)
    expect(rightsReason('docker', { ...base, groups: ['hood', 'docker'] })).toBe('')
    expect(rightsReason('docker', { ...base, podman: true })).toBe('')
    // Single containers granted by the Users app (ADR 0060): the list rule.
    const list = '/usr/bin/docker ps -a --no-trunc --format {{json .}}'
    expect(rightsReason('docker', { ...base, sudo: 'some', commands: [list] })).toBe('')
    expect(
      rightsReason('docker', {
        ...base,
        sudo: 'some',
        commands: ['/usr/bin/docker restart web'],
      }),
    ).toBe(t.launchpad.noDocker)
    expect(rightsReason('users', base)).toBe(t.launchpad.noAdmin)
    expect(rightsReason('access', { ...base, sudo: 'some', commands: ['/usr/bin/nginx -t'] })).toBe(
      t.launchpad.noAdmin,
    )
    for (const c of [
      { ...base, sudo: 'unknown' as const },
      { ...base, sudo: 'all' as const },
      { ...base, root: true },
      null,
      undefined,
    ]) {
      expect(rightsReason('docker', c)).toBe('')
      expect(rightsReason('users', c)).toBe('')
    }
    expect(rightsReason('terminal', base)).toBe('')
  })

  it('disables only the service actions a limited sudo leaves out', () => {
    const some: Caps = {
      ...base,
      sudo: 'some',
      commands: ['/usr/bin/systemctl restart web.service', '/usr/bin/systemctl stop web@1.service'],
    }
    expect(serviceRefused(some, 'restart', 'web.service')).toBe(false)
    expect(serviceRefused(some, 'stop', 'web.service')).toBe(true)
    expect(serviceRefused(some, 'restart', 'webXservice')).toBe(true)
    expect(serviceRefused(some, 'stop', 'web@1.service')).toBe(false)
    expect(serviceRefused(some, 'restart', 'other.service')).toBe(true)
    // No sudo at all: polkit may allow it; the server answers.
    expect(serviceRefused(base, 'stop', 'web.service')).toBe(false)
    expect(serviceRefused({ ...base, sudo: 'unknown' }, 'stop', 'web.service')).toBe(false)
  })

  it('disables only the container actions a limited sudo leaves out (ADR 0060)', () => {
    const c: Caps = {
      ...base,
      sudo: 'some',
      commands: [
        '/usr/bin/docker ps -a --no-trunc --format {{json .}}',
        '/usr/bin/docker restart web',
        '/usr/bin/docker logs --tail 200 --timestamps web',
      ],
    }
    expect(containerRefused(c, 'restart', 'web')).toBe(false)
    expect(containerRefused(c, 'logs', 'web')).toBe(false)
    expect(containerRefused(c, 'stop', 'web')).toBe(true)
    expect(containerRefused(c, 'restart', 'web2')).toBe(true)
    expect(containerRefused(c, 'restart', 'we.')).toBe(true)
    expect(containerRefused(c, 'inspect', 'web')).toBe(true)
    // The docker group, podman, root, full or unknown sudo: nothing dimmed.
    for (const o of [
      { ...c, groups: ['docker'] },
      { ...c, podman: true },
      { ...c, root: true },
      { ...c, sudo: 'all' as const },
      { ...c, sudo: 'unknown' as const },
      null,
    ]) {
      expect(containerRefused(o, 'stop', 'web')).toBe(false)
    }
  })
})
