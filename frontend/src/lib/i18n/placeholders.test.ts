// No string on screen may show a placeholder that was never filled, such
// as "{name}" (it happened in #707 and #710). Two rules:
// - a function's text has no {word} left: each is called with sample
//   values, numbers first, then words;
// - a plain string may be a template that the app fills (Access's fill()),
//   but its {words} must be the same as English's, or a translation would
//   leave one on screen.
import { describe, expect, it } from 'vitest'

import ar from './ar'
import de from './de'
import en from './en'
import es from './es'
import fr from './fr'
import ko from './ko'
import pt from './pt'
import ru from './ru'
import vi from './vi'
import zh from './zh'

const catalogs = { ar, de, en, es, fr, ko, pt, ru, vi, zh }

/**
 * A {word} left as is. "{}", shell's "${…}" and Snippets' "{{name}}" (whose
 * example word is translated on purpose) are meant to be there.
 */
const LEFT = /(?<![$\\{])\{[A-Za-z_][A-Za-z0-9_]*\}(?!\})/

/** [path, text, whether a function made it] for every string in value. */
function* strings(
  value: unknown,
  path: string,
  made = false,
): Generator<[string, string, boolean]> {
  if (typeof value === 'string') {
    yield [path, value, made]
  } else if (typeof value === 'function') {
    const fn = value as (...args: unknown[]) => unknown
    for (const sample of [2, 'x']) {
      let out: unknown
      try {
        out = fn(...Array.from({ length: Math.max(fn.length, 3) }, () => sample))
      } catch {
        continue
      }
      yield* strings(out, `${path}()`, true)
    }
  } else if (Array.isArray(value)) {
    for (const [i, v] of value.entries()) yield* strings(v, `${path}[${i}]`, made)
  } else if (value && typeof value === 'object') {
    for (const [k, v] of Object.entries(value)) yield* strings(v, path ? `${path}.${k}` : k, made)
  }
}

const words = (s: string) =>
  [...s.matchAll(new RegExp(LEFT.source, 'g'))]
    .map((m) => m[0])
    .sort()
    .join(' ')

const english = new Map(
  [...strings(en, '')].filter(([, , made]) => !made).map(([p, s]) => [p, words(s)]),
)

describe('catalogs', () => {
  for (const [lang, catalog] of Object.entries(catalogs)) {
    it(`${lang} leaves no placeholder unfilled`, () => {
      const all = [...strings(catalog, '')]
      const left = all.filter(([, s, made]) => made && LEFT.test(s))
      expect(left.map(([p, s]) => `${p}: ${s}`)).toEqual([])
      const differ = all.filter(
        ([p, s, made]) => !made && english.has(p) && words(s) !== english.get(p),
      )
      expect(differ.map(([p, s]) => `${p}: ${s} (English: ${english.get(p)})`)).toEqual([])
    })
  }
})

describe('the check itself', () => {
  it('catches a word a function forgot, and lets the meant braces be', () => {
    const sample = {
      bad: (n: number) => `Remove {name} (${n})`,
      good: (n: number) => `Remove ${n}`,
      shell: () => 'echo ${HOME} {} {{name}}',
    }
    const left = [...strings(sample, '')].filter(([, s, made]) => made && LEFT.test(s))
    expect(left.map(([p]) => p)).toEqual(['bad()', 'bad()'])
  })
})
