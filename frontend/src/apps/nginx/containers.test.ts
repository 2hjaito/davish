import { expect, it } from 'vitest'

import type { Container } from '../../lib/api/docker'
import { lookForNginx, nginxContainers } from './containers'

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
