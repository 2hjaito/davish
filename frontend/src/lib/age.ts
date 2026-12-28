const AGE_UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 31_536_000],
  ['month', 2_592_000],
  ['week', 604_800],
  ['day', 86_400],
  ['hour', 3_600],
  ['minute', 60],
]

/** "2 days ago" in the UI's language; the text itself when unreadable. */
export function age(rfc3339: string, now: number, locale: string): string {
  // Ollama writes nanoseconds; Date reads milliseconds.
  const t = Date.parse(rfc3339.replace(/(\.\d{3})\d+/, '$1'))
  if (Number.isNaN(t)) return rfc3339
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
  const s = Math.max(0, (now - t) / 1000)
  for (const [unit, len] of AGE_UNITS) {
    if (s >= len) return rtf.format(-Math.floor(s / len), unit)
  }
  return rtf.format(0, 'second')
}
