import { describe, expect, it } from 'vitest'

import { tmuxSession } from './tmux'

describe('tmuxSession', () => {
  it('takes the lowest number no other tab uses', () => {
    expect(tmuxSession([])).toBe('davish-1')
    expect(tmuxSession(['davish-1', undefined, 'davish-3'])).toBe('davish-2')
    expect(tmuxSession(['davish-1', 'davish-2'])).toBe('davish-3')
  })
})
