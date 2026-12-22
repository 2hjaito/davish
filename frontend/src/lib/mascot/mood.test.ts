import { describe, expect, it } from 'vitest'

import type { Sample } from '../stores/metrics.svelte'
import { firstMockTick } from '../stores/mockMetrics'
import {
  allMascots,
  blinkSrc,
  DEFAULT_MASCOT,
  DEFAULT_MASCOTS,
  isMascot,
  mascotFor,
  mascotSrc,
  MASCOT_STATS,
  MASCOTS,
  type Mood,
  MOOD_FROM,
  MOOD_HYSTERESIS,
  moodAt,
  nextMood,
  windowAverage,
} from './mood'

describe('moodAt', () => {
  it.each([
    [0, 'idle'],
    [29.9, 'idle'],
    [30, 'normal'],
    [59.9, 'normal'],
    [60, 'high'],
    [84.9, 'high'],
    [85, 'overload'],
    [100, 'overload'],
  ] as [number, Mood][])('%s%% is %s', (pct, mood) => {
    expect(moodAt(pct)).toBe(mood)
  })
})

describe('nextMood', () => {
  it('starts from the plain mood', () => {
    expect(nextMood(null, 72)).toBe('high')
  })

  it('goes up at the threshold, even over several moods at once', () => {
    expect(nextMood('idle', 30)).toBe('normal')
    expect(nextMood('normal', 60)).toBe('high')
    expect(nextMood('idle', 90)).toBe('overload')
  })

  it('stays in a mood until the load is below its threshold by the margin', () => {
    expect(nextMood('overload', 84)).toBe('overload')
    expect(nextMood('overload', 80)).toBe('overload')
    expect(nextMood('overload', 79.9)).toBe('high')
    expect(nextMood('high', 55)).toBe('high')
    expect(nextMood('high', 54.9)).toBe('normal')
    expect(nextMood('normal', 25)).toBe('normal')
    expect(nextMood('normal', 24.9)).toBe('idle')
  })

  it('comes down several moods when the load drops that far', () => {
    expect(nextMood('overload', 10)).toBe('idle')
    expect(nextMood('overload', 50)).toBe('normal')
  })

  it('does not flicker while the load wavers around a threshold', () => {
    const edge = MOOD_FROM.high
    let mood: Mood = nextMood(null, edge - 1)
    expect(mood).toBe('normal')
    const seen: Mood[] = []
    // Up and down by a point, 0.5 either side of the threshold.
    for (const pct of [edge + 0.5, edge - 0.5, edge + 0.5, edge - 1, edge + 1, edge - 2]) {
      mood = nextMood(mood, pct)
      seen.push(mood)
    }
    expect(seen).toEqual(['high', 'high', 'high', 'high', 'high', 'high'])
    // Only a real drop brings it back.
    expect(nextMood(mood, edge - MOOD_HYSTERESIS - 0.1)).toBe('normal')
  })
})

const at = (t: number, cpu: number): Sample => ({ ...firstMockTick(), at: t, cpu })

describe('windowAverage', () => {
  const pick = (s: Sample) => s.cpu

  it('is null with no samples', () => {
    expect(windowAverage([], pick)).toBeNull()
  })

  it('averages only the samples in the window up to the newest', () => {
    const history = [at(0, 100), at(1000, 100), at(8000, 10), at(9000, 20), at(10000, 30)]
    // Window 5000: from 5000 to 10000, so the three last.
    expect(windowAverage(history, pick, 5000)).toBe(20)
  })

  it('counts a sample exactly at the edge of the window', () => {
    const history = [at(5000, 40), at(10000, 60)]
    expect(windowAverage(history, pick, 5000)).toBe(50)
  })

  it('skips samples without a value, and is null when none has one', () => {
    const history = [at(9000, 50), at(10000, 70)]
    const only = (s: Sample) => (s.at === 10000 ? s.cpu : null)
    expect(windowAverage(history, only, 5000)).toBe(70)
    expect(windowAverage(history, () => null, 5000)).toBeNull()
  })

  it('lets one spike through only as a share of the window', () => {
    const history = [at(6000, 10), at(7000, 10), at(8000, 10), at(9000, 10), at(10000, 100)]
    const avg = windowAverage(history, pick, 5000)
    expect(avg).toBe(28)
    expect(moodAt(avg ?? 0)).toBe('idle')
  })
})

describe('isMascot', () => {
  it('keeps the picker order with Sdog last and rejects retired IDs', () => {
    expect(MASCOTS.slice(0, 6)).toEqual(['cat', 'chick', 'frog', 'dracula', 'owl', 'penguin'])
    expect(MASCOTS.slice(6, 10)).toEqual(['caine', 'gecko', 'tldragon', 'fox'])
    expect(MASCOTS[10]).toBe('sdog')
    expect(MASCOTS).toHaveLength(11)
    expect(new Set(MASCOTS).size).toBe(MASCOTS.length)
    expect(DEFAULT_MASCOT).toBe('cat')
    for (const m of MASCOTS) expect(isMascot(m)).toBe(true)
    expect(isMascot('off')).toBe(false)
    expect(isMascot('dog')).toBe(false)
    expect(isMascot('gecko2')).toBe(false)
    expect(isMascot(undefined)).toBe(false)
  })
})

describe('mascotSrc', () => {
  const files = import.meta.glob('/public/mascots/*/*.svg', { query: '?url' })

  it('contains exactly 55 pictures across the registered mascot folders', () => {
    const paths = Object.keys(files)
    const official = paths.filter((path) => isMascot(path.split('/').at(-2)))
    expect(official).toHaveLength(55)
    expect(paths.some((path) => path.startsWith('/public/mascots/gecko2/'))).toBe(false)
  })

  it.each(MASCOTS)('resolves every picture for %s to an existing SVG', (id) => {
    const base = `mascots/${id}/${id}-`
    const pictures = [
      [mascotSrc(id, 'idle'), '1-idle'],
      [mascotSrc(id, 'normal'), '2-normal'],
      [blinkSrc(id), '2-normal-blink'],
      [mascotSrc(id, 'high'), '3-high'],
      [mascotSrc(id, 'overload'), '4-overload'],
    ] as const
    for (const [src, suffix] of pictures) {
      const file = `${base}${suffix}.svg`
      expect(src).toBe(import.meta.env.BASE_URL + file)
      expect(files['/public/' + file]).toBeDefined()
    }
  })

  it('numbers the moods 1 to 4, as the files are named', () => {
    expect(mascotSrc('cat', 'idle')).toMatch(/mascots\/cat\/cat-1-idle\.svg$/)
    expect(mascotSrc('owl', 'normal')).toMatch(/mascots\/owl\/owl-2-normal\.svg$/)
    expect(mascotSrc('frog', 'high')).toMatch(/mascots\/frog\/frog-3-high\.svg$/)
    expect(mascotSrc('penguin', 'overload')).toMatch(/mascots\/penguin\/penguin-4-overload\.svg$/)
  })

  it('has a picture with the eyes shut next to the normal one', () => {
    expect(blinkSrc('cat')).toMatch(/mascots\/cat\/cat-2-normal-blink\.svg$/)
    expect(blinkSrc('owl')).toMatch(/mascots\/owl\/owl-2-normal-blink\.svg$/)
  })
})

describe('mascotFor', () => {
  it.each(MASCOTS)('allows %s on every supported reading', (id) => {
    const selected = allMascots(id)
    expect(MASCOT_STATS).toEqual(['cpu', 'mem', 'disk', 'net', 'load', 'io', 'gpu', 'swap'])
    for (const stat of MASCOT_STATS) expect(mascotFor(selected, stat)).toBe(id)
  })

  const choices = { ...DEFAULT_MASCOTS, mem: 'owl', gpu: 'off' } as const

  it('gives the mascot chosen for a reading', () => {
    expect(mascotFor(choices, 'cpu')).toBe('cat')
    expect(mascotFor(choices, 'mem')).toBe('owl')
    expect(mascotFor(choices, 'io')).toBe('cat')
  })

  it('gives null where the ring stays: off, or a reading that is not a share', () => {
    expect(mascotFor(choices, 'gpu')).toBeNull()
    for (const id of ['uptime', 'nope']) {
      expect(mascotFor(choices, id)).toBeNull()
    }
  })
})
