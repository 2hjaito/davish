import { beforeEach, describe, expect, it, vi } from 'vitest'

import { MockShell } from './mockShell'

// Strips ANSI so assertions read like what the user sees.
// eslint-disable-next-line no-control-regex -- matching ESC is the point
const plain = (s: string) => s.replace(/\x1b\[[0-9;]*[A-Za-z]/g, '')

describe('MockShell', () => {
  let output: string
  let shell: MockShell
  const onExit = vi.fn()
  const onCwd = vi.fn()

  beforeEach(() => {
    output = ''
    onExit.mockReset()
    onCwd.mockReset()
    shell = new MockShell({
      user: 'dangth',
      host: 'dangth-vps',
      banner: 'hi',
      emit: (d) => (output += d),
      onExit,
      onCwd,
    })
    shell.start()
    output = ''
  })

  const type = (s: string) => shell.input(s + '\r')
  // The Davish prompt without its colors: segments, then ❯ on its own line.
  const prompt = (dir: string, branch = '') =>
    `\ue0b6 dangth@dangth-vps \ue0b0 \uf07b ${dir} ` +
    (branch ? `\ue0b0 \ue0a0 ${branch} ` : '') +
    '\ue0b0\r\n\u276f '

  it('echoes typed characters and runs commands', () => {
    type('echo xin chào')
    expect(plain(output)).toBe('echo xin chào\r\nxin chào\r\n' + prompt('~'))
  })

  it('changes directory and reports the new cwd', () => {
    type('cd /etc/nginx')
    expect(shell.cwd).toBe('/etc/nginx')
    expect(onCwd).toHaveBeenCalledWith('/etc/nginx')
    type('cd ..')
    expect(shell.cwd).toBe('/etc')
  })

  it('rejects unknown directories and commands', () => {
    type('cd /nope')
    type('rm -rf /')
    expect(plain(output)).toContain('No such file or directory')
    expect(plain(output)).toContain('bash: rm: command not found')
    expect(shell.cwd).toBe('/home/dangth')
  })

  it('handles backspace before running', () => {
    shell.input('pwdd')
    shell.input('\x7f')
    shell.input('\r')
    expect(plain(output)).toContain('\r\n/home/dangth\r\n')
  })

  it('recalls history with the up arrow', () => {
    type('whoami')
    output = ''
    shell.input('\x1b[A')
    expect(plain(output)).toBe('whoami')
  })

  it('cancels the line on Ctrl+C', () => {
    shell.input('ls')
    shell.input('\x03')
    expect(plain(output)).toBe('ls^C\r\n' + prompt('~'))
  })

  it('shows the branch inside the demo repository, and git there only', () => {
    type('git status')
    expect(plain(output)).toContain('not a git repository')
    output = ''
    type('cd projects/shop')
    expect(plain(output)).toContain(prompt('~/projects/shop', 'main'))
    type('git status')
    expect(plain(output)).toContain('On branch main')
  })

  it('exits on exit', () => {
    type('exit')
    expect(onExit).toHaveBeenCalled()
  })
})
