import { describe, expect, it } from 'vitest'

import {
  formatBytes,
  formatBytesShort,
  formatClock,
  formatDuration,
  formatElapsed,
  formatGB,
  formatPct,
  formatRate,
  formatRateShort,
} from './format'
import { t } from './i18n'

describe('format', () => {
  it('formats elapsed time as a stopwatch', () => {
    expect(formatElapsed(0)).toBe('0:00')
    expect(formatElapsed(42_900)).toBe('0:42')
    expect(formatElapsed(725_000)).toBe('12:05')
    expect(formatElapsed(3_723_000)).toBe('1:02:03')
  })

  it.each([
    [0, '0 B'],
    [210, '210 B'],
    [2.4 * 1024, '2,4 KB'],
    [1.2 * 1024 ** 2, '1,2 MB'],
  ])('formatBytes(%d) = %s', (n, want) => {
    expect(formatBytes(n)).toBe(want)
  })

  it('formats rates and GB', () => {
    expect(formatRate(1.2 * 1024 ** 2)).toBe('1,2 MB/s')
    expect(formatGB(5.1 * 1024 ** 3)).toBe('5,1')
  })

  it('drops the decimal from rates of 100 and up when space is short', () => {
    expect(formatRateShort(42.4 * 1024)).toBe('42,4 KB/s')
    expect(formatRateShort(542.2 * 1024)).toBe('542 KB/s')
  })

  it('writes a size in at most three digits for the narrow widget cells', () => {
    const MB = 1024 ** 2
    const GB = 1024 ** 3
    expect(formatBytesShort(5.8 * GB)).toBe('5,8 GB')
    expect(formatBytesShort(812.4 * MB)).toBe('812 MB')
    expect(formatBytesShort(125.8 * GB)).toBe('126 GB')
    // 1000 MB and up, or what rounds to it, is written in the next unit.
    expect(formatBytesShort(1000.4 * MB)).toBe('1 GB')
    expect(formatBytesShort(999.6 * MB)).toBe('1 GB')
    for (let b = MB; b < 4 * 1024 * GB; b *= 1.37) {
      const digits = formatBytesShort(b).split(' ')[0]?.replace(/\D/g, '') ?? ''
      expect(digits.length, formatBytesShort(b)).toBeLessThanOrEqual(3)
    }
  })

  it('formats the menu bar clock', () => {
    expect(formatClock(new Date(2026, 9, 26, 21, 54), t.menubar)).toBe('Th 2 26/10  21:54')
  })

  it.each([
    [0, '0%'],
    [2.46, '2,5%'],
    [9.94, '9,9%'],
    [23.4, '23%'],
    [100, '100%'],
  ])('formatPct(%d) = %s', (n, want) => {
    expect(formatPct(n)).toBe(want)
  })

  it.each([
    [42, '0 phút'],
    [5 * 60, '5 phút'],
    [3 * 3600, '3 giờ'],
    [3 * 3600 + 12 * 60 + 9, '3 giờ 12 phút'],
    [4 * 86400 + 13 * 3600 + 60, '4 ngày 13 giờ'],
    [2 * 86400 + 59, '2 ngày'],
  ])('formatDuration(%d) = %s', (s, want) => {
    expect(formatDuration(s, t.units)).toBe(want)
  })
})
