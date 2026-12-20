import { describe, expect, it } from 'vitest'

import { canPublish, hostPorts, upstreamFor } from './publish'

describe('publish', () => {
  it('proxies to loopback when the socket listens everywhere or on loopback', () => {
    expect(upstreamFor('0.0.0.0', 3000)).toBe('127.0.0.1:3000')
    expect(upstreamFor('::', 3000)).toBe('127.0.0.1:3000')
    expect(upstreamFor('[::]', 3000)).toBe('127.0.0.1:3000')
    expect(upstreamFor('127.0.0.53', 53)).toBe('127.0.0.1:53')
    expect(upstreamFor('::1', 8080)).toBe('127.0.0.1:8080')
  })

  it('keeps a specific address, with brackets for IPv6', () => {
    expect(upstreamFor('10.0.0.5', 8080)).toBe('10.0.0.5:8080')
    expect(upstreamFor('fd00::5', 8080)).toBe('[fd00::5]:8080')
  })

  it('offers app ports, not web, SSH or a web server’s own', () => {
    expect(canPublish({ port: 3000, process: 'node' }, 22)).toBe(true)
    expect(canPublish({ port: 443 }, 22)).toBe(false)
    expect(canPublish({ port: 2222 }, 2222)).toBe(false)
    expect(canPublish({ port: 8080, process: 'nginx' }, 22)).toBe(false)
    expect(canPublish({ port: 8443, process: 'caddy' }, 22)).toBe(false)
  })

  it('reads a container’s published TCP host ports', () => {
    expect(
      hostPorts([
        '0.0.0.0:8080→80/tcp',
        ':::8080→80/tcp',
        '127.0.0.1:9000→9000/tcp',
        '0.0.0.0:5353→53/udp',
        '443/tcp',
      ]),
    ).toEqual([8080, 9000])
  })
})
