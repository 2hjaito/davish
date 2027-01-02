// The CPU temperature line of the Monitor, kept apart from the component so
// the wording and the colour rule can be tested without a browser.
import type { CpuTemp } from '../../lib/api/events'
import { locale, type Messages } from '../../lib/i18n'
import { level, type Level } from '../../lib/ui/charts/scale'

const tenth = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 })

/** "58 °C", with the tenth the sensor gave when it gave one, in the language's decimal mark. */
export const deg = (v: number) => `${tenth.format(v)} °C`

/** "58 °C" with no tenth, for the spots too narrow for one: a widget, a server's card. */
export const degShort = (v: number) => `${Math.round(v)} °C`

/**
 * Severity against the thresholds the sensor itself reports. A sensor that
 * reports none has nothing to compare against, so the reading stays plain
 * instead of being measured against a number nobody said.
 */
export const tempTone = (ct: CpuTemp): Level => level(ct.temp, ct.max || 200, ct.crit || 200)

/** Where the reading comes from: the driver and channel, then its thresholds. */
export function tempHint(ct: CpuTemp, m: Messages['monitor']): string {
  const who =
    ct.label && ct.label !== ct.source ? `${ct.source ?? ''} · ${ct.label}` : (ct.source ?? '')
  const parts = [who ? m.tempSource(who) : '']
  if (ct.max) parts.push(m.tempMax(deg(ct.max)))
  if (ct.crit) parts.push(m.tempCrit(deg(ct.crit)))
  return parts.filter(Boolean).join(' · ')
}

export interface CpuTempLine {
  /** "58 °C" */
  value: string
  /** "max 80 °C", or the critical threshold when that is all the sensor gives. */
  limit: string
  tone: Level
  hint: string
}

/** The line the CPU card draws for a sensor reading. */
export function cpuTempLine(ct: CpuTemp, m: Messages['monitor']): CpuTempLine {
  return {
    value: deg(ct.temp),
    limit: ct.max ? m.tempMax(deg(ct.max)) : ct.crit ? m.tempCrit(deg(ct.crit)) : '',
    tone: tempTone(ct),
    hint: tempHint(ct, m),
  }
}
