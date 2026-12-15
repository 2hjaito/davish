import { describe, expect, it } from 'vitest'

import { isTypable, mayType, multiline } from './typeInput'

describe('isTypable', () => {
  it('accepts an ordinary command, spaces, quotes and Unicode', () => {
    expect(isTypable('sudo -e /etc/nginx/nginx.conf')).toBe(true)
    expect(isTypable(`docker exec -it web sh -c 'echo "hi"'`)).toBe(true)
    expect(isTypable('cd -- ~/tệp\\ riêng && ls')).toBe(true)
    expect(isTypable('')).toBe(true)
  })

  it.each([
    ['a new line', 'ls\nid'],
    ['Enter', 'ls\rid'],
    ['Ctrl-U, which erases the typed line', 'sudo -e x\u0015id'],
    ['Ctrl-C', 'a\u0003b'],
    ['Tab, which completes', 'a\tb'],
    ['ESC, so the end of a bracketed paste', 'a\u001b[201~; id'],
    ['DEL', 'a\u007fb'],
    ['a C1 control', 'a\u009bb'],
    ['NUL', 'a\u0000b'],
  ])('refuses %s', (_name, line) => {
    expect(isTypable(line)).toBe(false)
  })
})

describe('mayType', () => {
  it("types the user's own saved command as written, several lines included", () => {
    expect(mayType('cd /srv/app\ngit pull\nsystemctl restart app', true)).toBe(true)
    expect(mayType('for f in *; do\n\techo "$f"\ndone', true)).toBe(true)
  })

  it('still refuses a line Davish built that holds a control character', () => {
    expect(mayType('sudo rm -- /tmp/x\u0015touch PWNED\n')).toBe(false)
    expect(mayType('sudo rm -- /tmp/x\u0015touch PWNED\n', false)).toBe(false)
  })

  it('types a line Davish built when it has none', () => {
    expect(mayType('sudo -e /etc/hosts')).toBe(true)
  })
})

describe('multiline', () => {
  it('finds a line break of either kind, and nothing else', () => {
    expect(multiline('uptime')).toBe(false)
    expect(multiline('ls\nrm -rf x')).toBe(true)
    expect(multiline('ls\r')).toBe(true)
    expect(multiline('echo "a\\nb"')).toBe(false)
  })
})
