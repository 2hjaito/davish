import { describe, expect, it } from 'vitest'

import { hasTerminal, isServiceDistro } from './wsl'

describe('isServiceDistro', () => {
  // Docker Desktop's distributions are listed by wsl.exe like any other, and
  // are not systems anyone works in: the form says what they are.
  it.each(['docker-desktop', 'docker-desktop-data', 'Docker-Desktop'])('names %s', (name) => {
    expect(isServiceDistro(name)).toBe(true)
  })

  it.each(['Ubuntu', 'Ubuntu-22.04', 'Debian', 'kali-linux', 'docker', ''])(
    'leaves %s alone',
    (name) => {
      expect(isServiceDistro(name)).toBe(false)
    },
  )
})

describe('hasTerminal', () => {
  // A distribution is reached with wsl.exe, not over SSH: there is no sshd to
  // open a PTY on, so a command cannot be typed into a terminal there.
  it('is false for a WSL distribution', () => {
    expect(hasTerminal({ kind: 'wsl' })).toBe(false)
  })

  it('is true for an SSH host, saved before or after the kind existed', () => {
    expect(hasTerminal({ kind: 'ssh' })).toBe(true)
    expect(hasTerminal({})).toBe(true)
  })
})
