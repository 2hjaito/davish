import { describe, expect, it } from 'vitest'
import { mayReuse, reusableTab, type Reusable } from './reuse'

const idle: Reusable = { session: 's1' }

describe('mayReuse', () => {
  it('types into a tab whose shell is waiting at a prompt', () => {
    expect(mayReuse(idle, { input: 'sudo apt update' })).toBe(true)
  })

  it('opens a new tab for a request with no text to type', () => {
    expect(mayReuse(idle, {})).toBe(false)
  })

  it('opens a new tab when the request names a folder', () => {
    expect(mayReuse(idle, { input: 'ls', dir: '/etc' })).toBe(false)
  })

  it('opens a new tab while text waits to be typed there', () => {
    expect(mayReuse({ ...idle, startInput: 'sudo apt update' }, { input: 'ls' })).toBe(false)
  })

  it('opens a new tab when keys went into the shell since the last Enter', () => {
    expect(mayReuse({ ...idle, typedSinceEnter: true }, { input: 'ls' })).toBe(false)
  })

  it('opens a new tab while a deploy run is watched there', () => {
    expect(mayReuse({ ...idle, deploy: 'abc' }, { input: 'ls' })).toBe(false)
  })

  it('opens a new tab for one that is starting, lost or has no shell', () => {
    expect(mayReuse({ ...idle, starting: true }, { input: 'ls' })).toBe(false)
    expect(mayReuse({ ...idle, lost: 'dropped' }, { input: 'ls' })).toBe(false)
    expect(mayReuse({}, { input: 'ls' })).toBe(false)
  })
})

describe('reusableTab', () => {
  it('takes the most recent tab that may be reused', () => {
    const tabs = [{ session: 'a' }, { session: 'b', typedSinceEnter: true }, { session: 'c' }]
    expect(reusableTab(tabs, { input: 'ls' })?.session).toBe('c')
  })

  it('skips the newer tab that has keys typed into it', () => {
    const tabs = [{ session: 'a' }, { session: 'b', typedSinceEnter: true }]
    expect(reusableTab(tabs, { input: 'ls' })?.session).toBe('a')
  })

  it('answers nothing when no tab may be reused', () => {
    expect(reusableTab([{ typedSinceEnter: true, session: 'a' }], { input: 'ls' })).toBeUndefined()
    expect(reusableTab([], { input: 'ls' })).toBeUndefined()
  })
})

describe('a tab on this computer', () => {
  const local = { session: 'l1', local: true }
  it('never takes a command for the server', () => {
    expect(mayReuse(local, { input: 'sudo apt-get upgrade' })).toBe(false)
    expect(reusableTab([{ session: 's1' }, local], { input: 'uptime' })?.session).toBe('s1')
    expect(reusableTab([local], { input: 'uptime', local: false })).toBeUndefined()
  })
  it('takes a command for this computer', () => {
    expect(mayReuse(local, { input: 'ls', local: true })).toBe(true)
    expect(mayReuse({ session: 's1' }, { input: 'ls', local: true })).toBe(false)
  })
})
