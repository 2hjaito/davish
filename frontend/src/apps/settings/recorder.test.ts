import { describe, expect, it, vi } from 'vitest'

import { recordKey } from './recorder'

type Ev = Parameters<typeof recordKey>[0]

/** A key event with spies for what the recorder must stop. */
function ev(e: Partial<Ev> & Pick<Ev, 'key' | 'code'>): Ev {
  return {
    metaKey: false,
    ctrlKey: false,
    altKey: false,
    shiftKey: false,
    preventDefault: vi.fn(),
    stopPropagation: vi.fn(),
    ...e,
  }
}

const cmdW = () => ev({ key: 'w', code: 'KeyW', metaKey: true })
const cmdK = () => ev({ key: 'k', code: 'KeyK', metaKey: true })
const shift = () => ev({ key: 'Shift', code: 'ShiftLeft', shiftKey: true })
const enter = () => ev({ key: 'Enter', code: 'Enter' })
const escape = () => ev({ key: 'Escape', code: 'Escape' })

describe('recordKey', () => {
  it('swallows every key while recording', () => {
    for (const e of [cmdW(), cmdK(), shift(), enter(), escape()]) {
      recordKey(e, 'mac')
      expect(e.preventDefault, e.key).toHaveBeenCalledOnce()
      expect(e.stopPropagation, e.key).toHaveBeenCalledOnce()
    }
  })

  it('keeps on Enter and cancels on Escape', () => {
    expect(recordKey(enter(), 'mac')).toEqual({ kind: 'keep' })
    expect(recordKey(escape(), 'mac')).toEqual({ kind: 'cancel' })
  })

  it('waits for more than a modifier', () => {
    expect(recordKey(shift(), 'mac')).toEqual({ kind: 'ignore' })
  })

  it('shows any other key, with why it cannot be used', () => {
    expect(recordKey(cmdW(), 'mac')).toEqual({ kind: 'pending', key: 'cmd+w', refusal: null })
    expect(recordKey(ev({ key: 'q', code: 'KeyQ', metaKey: true }), 'mac')).toEqual({
      kind: 'pending',
      key: 'cmd+q',
      refusal: 'reserved',
    })
    expect(recordKey(ev({ key: 'a', code: 'KeyA' }), 'mac')).toEqual({
      kind: 'pending',
      key: 'a',
      refusal: 'typing',
    })
  })

  it('records Enter and Escape with a modifier like any key', () => {
    expect(recordKey(ev({ key: 'Enter', code: 'Enter', metaKey: true }), 'mac')).toEqual({
      kind: 'pending',
      key: 'cmd+enter',
      refusal: null,
    })
    expect(recordKey(ev({ key: 'Escape', code: 'Escape', shiftKey: true }), 'mac')).toEqual({
      kind: 'pending',
      key: 'shift+escape',
      refusal: 'navigation',
    })
  })
})
