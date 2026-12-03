import { describe, expect, it } from 'vitest'

import { formatKey, keyFromEvent, keyLabel, keyParts, parseKey } from './keys'

type Ev = Parameters<typeof keyFromEvent>[0]

function ev(e: Partial<Ev> & Pick<Ev, 'key' | 'code'>): Ev {
  return { metaKey: false, ctrlKey: false, altKey: false, shiftKey: false, ...e }
}

describe('parseKey and formatKey', () => {
  it('reads any case and order, and formats canonically', () => {
    const c = parseKey('Shift+CMD+w')
    expect(c).toEqual({ cmd: true, ctrl: false, alt: false, shift: true, key: 'w' })
    expect(formatKey(c!)).toBe('cmd+shift+w')
  })

  it('drops Shift from punctuation keys', () => {
    expect(formatKey(parseKey('cmd+shift+/')!)).toBe('cmd+/')
  })

  it('writes + as plus', () => {
    expect(parseKey('cmd+plus')?.key).toBe('plus')
  })

  it('rejects what is not a key string', () => {
    for (const s of ['', 'cmd+', 'cmd+foo', 'hyper+a']) expect(parseKey(s)).toBeNull()
  })
})

describe('keyFromEvent', () => {
  it('reads letters by physical key, so ⌥ on macOS does not change them', () => {
    const e = ev({ key: 'ß', code: 'KeyS', metaKey: true, altKey: true })
    expect(keyFromEvent(e, 'mac')).toBe('cmd+alt+s')
  })

  it('reads punctuation by character whatever Shift does', () => {
    expect(
      keyFromEvent(ev({ key: '/', code: 'Digit7', metaKey: true, shiftKey: true }), 'mac'),
    ).toBe('cmd+/')
    expect(
      keyFromEvent(ev({ key: '!', code: 'Digit1', ctrlKey: true, shiftKey: true }), 'windows'),
    ).toBe('ctrl+shift+1')
    expect(
      keyFromEvent(ev({ key: '“', code: 'BracketLeft', metaKey: true, altKey: true }), 'mac'),
    ).toBe('cmd+alt+[')
  })

  it('reads punctuation by character on AZERTY, where ⌘, sits on KeyM', () => {
    expect(keyFromEvent(ev({ key: ',', code: 'KeyM', metaKey: true }), 'mac')).toBe('cmd+,')
  })

  it('reads a letter by character when its key is not a letter key', () => {
    // French AZERTY: M sits where QWERTY has ;.
    expect(keyFromEvent(ev({ key: 'm', code: 'Semicolon', metaKey: true }), 'mac')).toBe('cmd+m')
    expect(
      keyFromEvent(ev({ key: 'M', code: 'Semicolon', ctrlKey: true, shiftKey: true }), 'windows'),
    ).toBe('ctrl+shift+m')
  })

  it('reads keypad digits as digits', () => {
    expect(keyFromEvent(ev({ key: '1', code: 'Numpad1', metaKey: true }), 'mac')).toBe('cmd+1')
    // Without Num Lock the key is End.
    expect(keyFromEvent(ev({ key: 'End', code: 'Numpad1', ctrlKey: true }), 'windows')).toBe(
      'ctrl+end',
    )
  })

  it('reads named keys', () => {
    expect(keyFromEvent(ev({ key: 'ArrowUp', code: 'ArrowUp', metaKey: true }), 'mac')).toBe(
      'cmd+up',
    )
    expect(keyFromEvent(ev({ key: 'F2', code: 'F2' }), 'windows')).toBe('f2')
    expect(keyFromEvent(ev({ key: 'Delete', code: 'Delete' }), 'linux')).toBe('delete')
    expect(keyFromEvent(ev({ key: ' ', code: 'Space' }), 'linux')).toBe('space')
  })

  it('writes + as plus', () => {
    expect(
      keyFromEvent(ev({ key: '+', code: 'Equal', ctrlKey: true, shiftKey: true }), 'linux'),
    ).toBe('ctrl+plus')
  })

  it('is null for a lone modifier', () => {
    for (const key of ['Shift', 'Meta', 'Control', 'Alt', 'AltGraph'])
      expect(keyFromEvent(ev({ key, code: key }), 'mac')).toBeNull()
  })

  it('is null for Meta off macOS', () => {
    expect(keyFromEvent(ev({ key: 'a', code: 'KeyA', metaKey: true }), 'windows')).toBeNull()
  })
})

describe('keyLabel', () => {
  it('uses symbols on macOS', () => {
    expect(keyLabel('cmd+shift+w', 'mac')).toBe('⌘⇧W')
    expect(keyLabel('cmd+alt+s', 'mac')).toBe('⌘⌥S')
    expect(keyLabel('cmd+backspace', 'mac')).toBe('⌘⌫')
    expect(keyLabel('cmd+up', 'mac')).toBe('⌘↑')
    expect(keyLabel('ctrl+t', 'mac')).toBe('⌃T')
  })

  it('uses words elsewhere', () => {
    expect(keyLabel('ctrl+alt+shift+s', 'windows')).toBe('Ctrl+Alt+Shift+S')
    expect(keyLabel('delete', 'linux')).toBe('Delete')
  })
})

describe('keyParts', () => {
  it('gives one keycap per key', () => {
    expect(keyParts('cmd+shift+w', 'mac')).toEqual(['⌘', '⇧', 'W'])
    expect(keyParts('ctrl+alt+shift+s', 'windows')).toEqual(['Ctrl', 'Alt', 'Shift', 'S'])
    expect(keyParts('cmd+plus', 'mac')).toEqual(['⌘', '+'])
    expect(keyParts('f5', 'linux')).toEqual(['F5'])
  })

  it('keeps a key string it cannot read whole', () => {
    expect(keyParts('cmd+nope', 'mac')).toEqual(['cmd+nope'])
  })
})
