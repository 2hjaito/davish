// The mood of a load mascot in the menu bar: how a reading's load, averaged
// over a few seconds, maps to one of four faces. Pure, so it can be tested
// without the bar.
import { STAT_IDS } from '../shell/statIds'
import type { Sample } from '../stores/metrics.svelte'

export const MOODS = ['idle', 'normal', 'high', 'overload'] as const

export type Mood = (typeof MOODS)[number]

/** Where each mood above idle starts, in percent; all the numbers to tune are here. */
export const MOOD_FROM: Record<Exclude<Mood, 'idle'>, number> = {
  normal: 30,
  high: 60,
  overload: 85,
}

/** A mood is only left downwards once the load is this far below where it started. */
export const MOOD_HYSTERESIS = 5

/** How far back the average reaches, so a one second spike does not change the face. */
export const MOOD_WINDOW_MS = 5000

export const MASCOTS = [
  'cat',
  'chick',
  'frog',
  'dracula',
  'owl',
  'penguin',
  'caine',
  'gecko',
  'tldragon',
  'fox',
  'sdog',
] as const

export type MascotId = (typeof MASCOTS)[number]

export const DEFAULT_MASCOT: MascotId = 'cat'

/** The file of a mascot's picture for a mood; they are served from public/mascots. */
export const mascotSrc = (id: MascotId, mood: Mood) =>
  `${import.meta.env.BASE_URL}mascots/${id}/${id}-${MOODS.indexOf(mood) + 1}-${mood}.svg`

/** The same, normal mood with its eyes shut; the bar swaps to it to blink. */
export const blinkSrc = (id: MascotId) =>
  `${import.meta.env.BASE_URL}mascots/${id}/${id}-2-normal-blink.svg`

export const isMascot = (v: unknown): v is MascotId => MASCOTS.includes(v as MascotId)

/** The readings a mascot can stand for, in bar order: a share of something, or a rate put on a scale. */
export const MASCOT_STATS = STAT_IDS.filter((id) => id !== 'uptime')

export type MascotStat = (typeof MASCOT_STATS)[number]

export const isMascotStat = (id: string): id is MascotStat =>
  MASCOT_STATS.includes(id as MascotStat)

/** A mascot, or 'off' for the reading's ring. */
export type MascotChoice = MascotId | 'off'

/** Every reading showing the same choice. */
export function allMascots(choice: MascotChoice): MascotChoices {
  return Object.fromEntries(MASCOT_STATS.map((s) => [s, choice])) as MascotChoices
}

/** What each of those readings shows. */
export type MascotChoices = Record<MascotStat, MascotChoice>

export const isMascotChoice = (v: unknown): v is MascotChoice => v === 'off' || isMascot(v)

export const DEFAULT_MASCOTS = allMascots(DEFAULT_MASCOT)

/** The mascot for a reading, or null where it keeps its ring (off, or not a share). */
export function mascotFor(choices: MascotChoices, id: string): MascotId | null {
  return isMascotStat(id) && choices[id] !== 'off' ? choices[id] : null
}

/** The mood a load has on its own, with no memory of the one before. */
export function moodAt(pct: number): Mood {
  if (pct >= MOOD_FROM.overload) return 'overload'
  if (pct >= MOOD_FROM.high) return 'high'
  if (pct >= MOOD_FROM.normal) return 'normal'
  return 'idle'
}

const rank = (m: Mood) => MOODS.indexOf(m)

/**
 * The mood after a new average. Up is at once, at the threshold; down waits
 * until the load is MOOD_HYSTERESIS points under it, so a load hovering at
 * a threshold does not flicker. With no mood yet, it is the plain one.
 */
export function nextMood(prev: Mood | null, pct: number): Mood {
  const natural = moodAt(pct)
  if (prev === null || rank(natural) > rank(prev)) return natural
  let mood = prev
  while (mood !== 'idle' && pct < MOOD_FROM[mood] - MOOD_HYSTERESIS) {
    mood = MOODS[rank(mood) - 1] ?? 'idle'
  }
  return mood
}

/**
 * The mean of pick over the samples in the last windowMs up to the newest;
 * null when none of them has a value. Reads from the end, so it touches only
 * the few samples inside the window, not the whole history.
 */
export function windowAverage(
  history: readonly Sample[],
  pick: (s: Sample) => number | null,
  windowMs = MOOD_WINDOW_MS,
): number | null {
  const last = history[history.length - 1]
  if (!last) return null
  let sum = 0
  let n = 0
  for (let i = history.length - 1; i >= 0; i--) {
    const s = history[i]
    if (!s || s.at < last.at - windowMs) break
    const v = pick(s)
    if (v === null || !Number.isFinite(v)) continue
    sum += v
    n++
  }
  return n === 0 ? null : sum / n
}
