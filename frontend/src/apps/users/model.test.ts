import { describe, expect, it } from 'vitest'
import { t } from '../../lib/i18n'
import {
  applyRole,
  changeWords,
  filled,
  grantsProblem,
  nameProblem,
  noGrants,
  normal,
  sameGrants,
  unitOf,
} from './model'

describe('users model', () => {
  it('compares rights as the server stores them', () => {
    const a = {
      ...noGrants(),
      folders: [
        { path: '/srv/b', write: false },
        { path: '/srv/a', write: true },
      ],
      services: [{ unit: 'web.service', actions: ['restart', 'start'] as ('restart' | 'start')[] }],
    }
    const b = {
      ...noGrants(),
      folders: [
        { path: '/srv/a', write: true },
        { path: '/srv/b', write: false },
      ],
      services: [
        { unit: 'web.service', actions: ['start', 'restart'] as ('restart' | 'start')[] },
        { unit: 'idle.service', actions: [] },
      ],
    }
    expect(sameGrants(a, b)).toBe(true)
    expect(normal(b).services).toEqual([{ unit: 'web.service', actions: ['start', 'restart'] }])
    expect(sameGrants(a, { ...b, docker: true })).toBe(false)
  })

  it('names the change in words', () => {
    expect(changeWords('folder-w /srv/a b')).toBe(t.users.change.write('/srv/a b'))
    expect(changeWords('service restart web.service')).toBe(
      t.users.change.service(t.users.actions.restart, 'web.service'),
    )
    expect(changeWords('group docker')).toBe(t.users.docker)
    expect(changeWords('group sudo')).toBe(t.users.sudo)
    expect(changeWords('cron')).toBe(t.users.cron)
    expect(changeWords('something new')).toBe('something new')
  })

  it('checks names as useradd and Davish do', () => {
    for (const n of ['hood', '_svc', 'dev-01', 'a']) expect(nameProblem(n)).toBe('')
    for (const n of ['', 'Hood', '1a', 'a b', 'davish-x', 'x'.repeat(33)])
      expect(nameProblem(n)).toBe(t.users.nameRule)
  })

  it('checks rights before asking the server', () => {
    expect(grantsProblem({ ...noGrants(), folders: [{ path: '/root/x', write: false }] })).toBe(
      t.access.check.refused('/root/x'),
    )
    expect(
      grantsProblem({
        ...noGrants(),
        folders: [
          { path: '/srv/a', write: false },
          { path: '/srv/a', write: true },
        ],
      }),
    ).toBe(t.access.check.twice('/srv/a'))
    expect(grantsProblem({ ...noGrants(), services: [{ unit: 'a:b.service', actions: [] }] })).toBe(
      t.users.unitRule('a:b.service'),
    )
    expect(
      grantsProblem({ ...noGrants(), services: [{ unit: 'nginx.service', actions: ['reload'] }] }),
    ).toBe(t.users.nginxUnit)
    expect(grantsProblem({ ...noGrants(), folders: [{ path: '/srv/team', write: true }] })).toBe('')
  })

  it('adds .service to a bare unit name', () => {
    expect(unitOf(' myapp ')).toBe('myapp.service')
    expect(unitOf('app@1.service')).toBe('app@1.service')
    expect(unitOf('')).toBe('')
  })

  it('fills lists the server sent as null', () => {
    const g = filled({ folders: null, services: null, docker: true } as never)
    expect(g.folders).toEqual([])
    expect(g.services).toEqual([])
    expect(g.docker).toBe(true)
    expect(filled(null)).toEqual(noGrants())
  })

  it('fills in a role on the listed services and containers, never root', () => {
    const g = {
      ...noGrants(),
      docker: true,
      sudo: true,
      services: [{ unit: 'web.service', actions: ['reload' as const] }],
      containers: [{ name: 'web', actions: ['stop' as const] }],
    }
    const view = applyRole(g, 'view')
    expect(view.docker || view.sudo).toBe(false)
    expect(view.journal).toBe(true)
    expect(view.containers[0]?.actions).toEqual(['logs'])
    expect(normal(view).services).toEqual([])
    const ops = applyRole(g, 'ops')
    expect(ops.containers[0]?.actions).toEqual(['logs', 'start', 'stop', 'restart'])
    expect(ops.services[0]?.actions).toEqual(['start', 'stop', 'restart'])
  })

  it('checks container names', () => {
    const g = { ...noGrants(), containers: [{ name: 'web;id', actions: ['logs' as const] }] }
    expect(grantsProblem(g)).toBe(t.users.boxRule('web;id'))
    g.containers = [{ name: 'web-1', actions: ['logs'] }]
    expect(grantsProblem(g)).toBe('')
  })
})
