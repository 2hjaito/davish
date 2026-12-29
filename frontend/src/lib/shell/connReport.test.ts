import { describe, expect, it } from 'vitest'

import type { Server } from '../stores/servers.svelte'
import { connReport, serverLogLines } from './connReport'

const tail = [
  '{"time":"t1","level":"INFO","msg":"connected","server":"a1"}',
  '{"time":"t2","level":"INFO","msg":"ran command","server":"a1","cmd":"cat /srv/secret-project/x"}',
  '{"time":"t3","level":"WARN","msg":"connection state","server":"a1","state":"failed","err":"INTERNAL"}',
  '{"time":"t4","level":"WARN","msg":"connection state","server":"b2","state":"failed"}',
  '',
].join('\n')

const srv: Server = {
  id: 'a1',
  name: 'package',
  host: 'vps.dangth.dev',
  port: 22,
  user: 'dangth',
  auth: 'key',
  keyPath: '~/.ssh/id_ed25519',
  hasPassword: false,
  hasPassphrase: true,
  state: 'failed',
  error: 'INTERNAL',
  errorMessage: "cannot read Davish's known_hosts",
  errorDetail: 'load known_hosts: knownhosts: ~/x:3: illegal base64 data',
} as Server

describe('serverLogLines', () => {
  it('keeps only connection lines of that server', () => {
    const lines = serverLogLines(tail, 'a1')
    expect(lines).toHaveLength(2)
    expect(lines.join()).not.toContain('secret-project')
  })
})

describe('connReport', () => {
  const text = connReport(
    { version: '1.13.7', os: 'windows/amd64', logPath: '', logTail: tail },
    srv,
  )

  it('names the version, auth, code, message and cause', () => {
    expect(text).toContain('Davish 1.13.7 · windows/amd64')
    expect(text).toContain('Auth: private key, passphrase saved')
    expect(text).toContain('Code: INTERNAL')
    expect(text).toContain("Message: cannot read Davish's known_hosts")
    expect(text).toContain('Detail: load known_hosts')
  })

  it('leaves out the host, user and key path', () => {
    expect(text).not.toContain('vps.dangth.dev')
    expect(text).not.toContain('id_ed25519')
  })
})

describe('connReport for CONN_HOSTKEY_OPENSSH', () => {
  const command = 'ssh-keygen -R "192.168.50.173" -f "C:\\Users\\alice\\.ssh\\known_hosts"'
  const opensshTail = [
    '{"time":"t1","level":"WARN","msg":"host key differs from OpenSSH\'s known_hosts, refusing; if the server was reinstalled, remove the entry","server":"a1","entry":"C:\\\\Users\\\\alice\\\\.ssh\\\\known_hosts:2","remove":"ssh-keygen -R \\"192.168.50.173\\" -f \\"C:\\\\Users\\\\alice\\\\.ssh\\\\known_hosts\\""}',
    '{"time":"t2","level":"WARN","msg":"connection state","server":"a1","state":"failed","err":"CONN_HOSTKEY_OPENSSH","detail":""}',
    '',
  ].join('\n')
  const failed: Server = {
    ...srv,
    host: '192.168.50.173',
    user: 'alice',
    error: 'CONN_HOSTKEY_OPENSSH',
    errorMessage: "OpenSSH's known_hosts refuses the host key",
    errorDetail: '',
    removeCommand: command,
  }
  const text = connReport(
    { version: '1.19.1', os: 'windows/amd64', logPath: '', logTail: opensshTail },
    failed,
  )

  it('names the code and the backend message', () => {
    expect(text).toContain('Code: CONN_HOSTKEY_OPENSSH')
    expect(text).toContain("Message: OpenSSH's known_hosts refuses the host key")
  })

  it('leaves out the host, user, known_hosts path and removal command', () => {
    expect(text).not.toContain('192.168.50.173')
    expect(text).not.toContain('alice')
    expect(text).not.toContain('.ssh')
    expect(text).not.toContain('ssh-keygen')
    expect(text).not.toContain(command)
    expect(text).not.toContain('Users')
    expect(text).not.toContain('C:\\')
  })
})
