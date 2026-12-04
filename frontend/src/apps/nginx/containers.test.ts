import { expect, it } from 'vitest'

import type { Container } from '../../lib/api/docker'
import type { NginxContainer, NginxSite } from '../../lib/api/nginx'
import { fileTarget, lookForNginx, nginxContainers, pickContainer, siteNote } from './containers'

const c = (name: string, image: string, state = 'running'): Container => ({
  id: name,
  name,
  image,
  state,
  status: '',
  ports: '',
  command: '',
  created: '',
  runningFor: '',
})

const names = (list: Container[]) => list.map((x) => x.name)

it('keeps running containers with an nginx image, by name', () => {
  const list = [
    c('web', 'nginx:1.27-alpine'),
    c('npm', 'jc21/nginx-proxy-manager:latest'),
    c('app', 'nginxinc/nginx-unprivileged:stable'),
    c('edge', 'docker.io/library/nginx'),
  ]
  expect(names(nginxContainers(list))).toEqual(['app', 'edge', 'npm', 'web'])
})

it('ignores stopped and restarting nginx containers', () => {
  const list = [c('old', 'nginx', 'exited'), c('loop', 'nginx', 'restarting')]
  expect(nginxContainers(list)).toEqual([])
})

it('ignores other images', () => {
  const list = [
    c('db', 'postgres:16'),
    c('cfg', 'myapp/nginx-config:1'),
    c('or', 'openresty/openresty'),
  ]
  expect(nginxContainers(list)).toEqual([])
})

it('falls back to none when docker fails', async () => {
  expect(await lookForNginx(() => Promise.reject({ code: 'SUDO_PASSWORD_REQUIRED' }))).toEqual([])
})

it('looks through the docker list', async () => {
  expect(names(await lookForNginx(() => Promise.resolve([c('web', 'nginx')])))).toEqual(['web'])
})

it('picks the container chosen before while it still runs, else the first', () => {
  const list = [c('a', 'nginx'), c('b', 'nginx')]
  expect(pickContainer(list, 'b')).toBe('b')
  expect(pickContainer(list, 'gone')).toBe('a')
  expect(pickContainer(list, undefined)).toBe('a')
  expect(pickContainer([], 'b')).toBeNull()
})

const site = (over: Partial<NginxSite> = {}): NginxSite => ({
  name: 'app.conf',
  path: '/etc/nginx/conf.d/app.conf',
  kind: 'conf',
  enabled: true,
  toggleable: false,
  servers: [],
  upstreams: [],
  certs: [],
  ...over,
})

const cfg = (over: Partial<NginxContainer> = {}): NginxContainer => ({
  container: 'web',
  image: 'nginx:1.27',
  managed: false,
  sites: [],
  test: 'docker exec web nginx -t',
  reload: 'docker exec web nginx -t && docker exec web nginx -s reload',
  ...over,
})

it('opens a file of nginx on the server in the Editor', () => {
  expect(fileTarget('/etc/nginx/conf.d/a.conf', undefined, null)).toEqual({
    editor: '/etc/nginx/conf.d/a.conf',
  })
})

it('opens a mounted file of a container where it lives on the server', () => {
  expect(fileTarget('/etc/nginx/conf.d/a.conf', '/srv/web/conf.d/a.conf', cfg())).toEqual({
    editor: '/srv/web/conf.d/a.conf',
  })
})

it('shows a file only in the container, or written by nginx-proxy-manager, read-only', () => {
  expect(fileTarget('/etc/nginx/nginx.conf', undefined, cfg())).toEqual({
    view: '/etc/nginx/nginx.conf',
  })
  expect(
    fileTarget(
      '/data/nginx/proxy_host/1.conf',
      '/srv/npm/data/nginx/proxy_host/1.conf',
      cfg({ managed: true }),
    ),
  ).toEqual({ view: '/data/nginx/proxy_host/1.conf' })
})

it('says why a file of a container is not edited like the others', () => {
  expect(siteNote(site(), null)).toBeNull()
  expect(siteNote(site({ hostPath: '/srv/a.conf' }), cfg())).toBeNull()
  expect(siteNote(site(), cfg())).toBe('inside')
  expect(siteNote(site({ hostPath: '/srv/nginx.conf', fileMount: true }), cfg())).toBe('fileMount')
  expect(siteNote(site({ hostPath: '/srv/a.conf' }), cfg({ managed: true }))).toBe('managed')
})
