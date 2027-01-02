import { describe, expect, it } from 'vitest'

import en from '../../lib/i18n/en'
import { cpuTempLine, deg, degShort, tempHint, tempTone } from './cpuTemp'

const m = en.monitor

describe('cpuTempLine', () => {
  it('draws the reading with the threshold the sensor reports', () => {
    const line = cpuTempLine(
      { temp: 58, max: 80, crit: 86, source: 'coretemp', label: 'Package id 0' },
      m,
    )
    expect(line.value).toBe('58 °C')
    expect(line.limit).toBe('max 80 °C')
    expect(line.tone).toBe('')
    expect(line.hint).toBe('Reported by coretemp · Package id 0 · max 80 °C · critical 86 °C')
  })

  it('falls back to the critical threshold when there is no max', () => {
    // A thermal zone has no high threshold at all: only its crit, if any.
    expect(cpuTempLine({ temp: 56, crit: 90, source: 'x86_pkg_temp' }, m).limit).toBe(
      'critical 90 °C',
    )
    expect(cpuTempLine({ temp: 56, source: 'x86_pkg_temp' }, m).limit).toBe('')
  })

  it('keeps the tenth of a degree a sensor gives', () => {
    // In the language's decimal mark, as every other figure: the tests run in Vietnamese.
    expect(deg(61.4)).toBe('61,4 °C')
    expect(deg(58)).toBe('58 °C')
    // k10temp answers in thousandths, so the reading carries a tenth.
    expect(cpuTempLine({ temp: 47.35, source: 'k10temp' }, m).value).toBe('47,4 °C')
  })

  it('drops the tenth where there is no room for it', () => {
    expect(degShort(61.4)).toBe('61 °C')
  })

  it('warns at the sensor high threshold and turns red at its critical one', () => {
    const at = (temp: number) => tempTone({ temp, max: 80, crit: 86 })
    expect(at(79.9)).toBe('')
    expect(at(80)).toBe('warn')
    expect(at(85.9)).toBe('warn')
    expect(at(86)).toBe('danger')
  })

  it('has no threshold to compare against when the sensor reports none', () => {
    // 105 °C is alarming, and still not a warning: nothing said it should be.
    expect(tempTone({ temp: 105 })).toBe('')
  })

  it('names what reported the reading, and nothing when nothing did', () => {
    expect(tempHint({ temp: 47, source: 'ACPI' }, m)).toBe('Reported by ACPI')
    expect(tempHint({ temp: 47 }, m)).toBe('')
    // A channel the script named after its driver is reported once.
    expect(tempHint({ temp: 47, source: 'cpu_thermal', label: 'cpu_thermal' }, m)).toBe(
      'Reported by cpu_thermal',
    )
  })
})
