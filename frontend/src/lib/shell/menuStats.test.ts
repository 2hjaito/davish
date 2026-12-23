import { describe, expect, it } from 'vitest'

import { t } from '../i18n'
import type { Sample } from '../stores/metrics.svelte'
import { firstMockTick } from '../stores/mockMetrics'
import {
  DEFAULT_STATS,
  ringLoad,
  netShare,
  ringPct,
  STAT_IDS,
  statPct,
  statView,
  statViews,
} from './menuStats'

const sample = (over: Partial<Sample> = {}): Sample => ({ ...firstMockTick(), at: 0, ...over })

describe('statViews', () => {
  it('follows the order it is given, and only shows the readings asked for', () => {
    const ids = statViews(['cpu', 'net', 'disk'], sample(), ['net', 'mem', 'disk', 'cpu']).map(
      (v) => v.id,
    )
    expect(ids).toEqual(['net', 'disk', 'cpu'])
  })

  it('keeps the bar order whatever order they were picked in', () => {
    const ids = statViews(['net', 'cpu', 'disk'], sample(), STAT_IDS).map((v) => v.id)
    expect(ids).toEqual(['cpu', 'disk', 'net'])
  })

  it('skips GPU on a server without one, and swap without swap', () => {
    const ids = statViews(STAT_IDS, sample({ gpus: [], swapTotal: 0 }), STAT_IDS).map((v) => v.id)
    expect(ids).not.toContain('gpu')
    expect(ids).not.toContain('swap')
    expect(ids).toContain('uptime')
  })

  it('skips disk I/O when no disk is counted', () => {
    expect(statViews(['io'], sample({ disks: [] }), STAT_IDS)).toEqual([])
    expect(statViews(['io'], sample(), STAT_IDS).map((v) => v.id)).toEqual(['io'])
  })

  it('says unknown for a GPU whose counters cannot be read, not -1', () => {
    // An Intel iGPU reports -1 for load, memory and temperature.
    const gpu = {
      index: 0,
      name: 'Intel 2nd Generation Core Processor Family Integrated Graphics',
      util: -1,
      memUsed: -1,
      memTotal: -1,
      temp: -1,
      power: -1,
    }
    const view = statView('gpu', sample({ gpus: [gpu] }))
    expect(view?.text).toBe(t.monitor.unknown)
    expect(view?.hero).toBe(t.monitor.unknown)
    expect(view?.ring).toBe(0)
    expect(view?.inner).toBe('')
    // The name stays, the numbers that do not exist do not.
    expect(view?.sub).toBe(gpu.name)
    expect(view?.chart?.series[0]?.value({ gpus: [gpu] } as never)).toBe(0)
  })

  it('shows GPU by default once the server has one', () => {
    const gpu = { index: 0, name: 'L4', util: 40, memUsed: 1, memTotal: 2, temp: 50, power: 30 }
    const ids = statViews(DEFAULT_STATS, sample({ gpus: [gpu] }), STAT_IDS).map((v) => v.id)
    expect(ids).toContain('gpu')
  })
})

describe('statView', () => {
  it('fills the ring by share and keeps it within a full turn', () => {
    expect(statView('cpu', sample({ cpu: 25 }))?.ring).toBe(0.25)
    expect(statView('cpu', sample({ cpu: 140 }))?.ring).toBe(1)
    expect(statView('cpu', sample({ cpu: Number.NaN }))?.ring).toBe(0)
  })

  it('draws rates and uptime with an icon instead of a ring', () => {
    for (const id of ['net', 'io', 'uptime'] as const) {
      expect(statView(id, sample())?.ring).toBeNull()
    }
  })

  it('puts a number of at most three characters in the ring', () => {
    expect(ringPct(19.4)).toBe('19')
    expect(ringPct(140)).toBe('100')
    expect(ringPct(Number.NaN)).toBe('0')
    expect(ringLoad(0.52)).toBe('0.5')
    expect(ringLoad(9.96)).toBe('10')
    expect(ringLoad(123.4)).toBe('123')
    expect(statView('mem', sample({ memUsed: 1, memTotal: 4 }))?.inner).toBe('25')
    for (const id of ['net', 'io', 'uptime'] as const) {
      expect(statView(id, sample())?.inner).toBe('')
    }
  })

  it('warns when load passes the core count', () => {
    const cores = [10, 10, 10, 10]
    expect(statView('load', sample({ cores, load1: 3 }))?.level).toBe('')
    expect(statView('load', sample({ cores, load1: 4.5 }))?.level).toBe('warn')
    expect(statView('load', sample({ cores, load1: 7 }))?.level).toBe('danger')
  })

  it('gives every reading with history a chart, and uptime none', () => {
    for (const id of STAT_IDS) {
      const v = statView(id, sample({ gpus: [] }))
      if (!v) continue
      expect(Boolean(v.chart)).toBe(id !== 'uptime')
    }
  })
})

describe('statPct', () => {
  it('gives the share the ring fills for readings that are one', () => {
    expect(statPct('cpu', sample({ cpu: 72 }))).toBe(72)
    expect(statPct('disk', sample({ diskPct: 41 }))).toBe(41)
    expect(statPct('mem', sample({ memUsed: 1, memTotal: 4 }))).toBe(25)
    expect(statPct('swap', sample({ swapUsed: 1, swapTotal: 2 }))).toBe(50)
  })

  it('agrees with the ring', () => {
    const s = sample({ cpu: 66 })
    expect((statPct('cpu', s) ?? 0) / 100).toBe(statView('cpu', s)?.ring)
  })

  it('is null where there is nothing to measure or no share', () => {
    const gpu = { index: 0, name: 'L4', util: 40, memUsed: 1, memTotal: 2, temp: 50, power: 30 }
    expect(statPct('gpu', sample({ gpus: [] }))).toBeNull()
    expect(statPct('gpu', sample({ gpus: [gpu] }))).toBe(40)
    expect(statPct('swap', sample({ swapTotal: 0 }))).toBeNull()
    expect(statPct('mem', sample({ memTotal: 0 }))).toBe(0)
    expect(statPct('uptime', sample())).toBeNull()
    expect(statPct('io', sample({ disks: [] }))).toBeNull()
  })

  it('gives load as load per core, and network on the log scale', () => {
    const cores = sample().cores.length
    expect(statPct('load', sample({ load1: cores / 2 }))).toBe(50)
    expect(statPct('load', sample({ load1: cores * 2 }))).toBe(200)
    expect(statPct('net', sample({ rxBps: 0, txBps: 0 }))).toBe(0)
    expect(statPct('net', sample({ rxBps: 60 * 1024 * 1024, txBps: 60 * 1024 * 1024 }))).toBe(100)
  })
})

describe('disk I/O share', () => {
  it('is 0 for a trickle, 100 for a disk kept busy', () => {
    expect(statPct('io', sample({ readBps: 0, writeBps: 0 }))).toBe(0)
    expect(statPct('io', sample({ readBps: 1024 * 1024, writeBps: 0 }))).toBe(0)
    expect(statPct('io', sample({ readBps: 150 * 1024 * 1024, writeBps: 150 * 1024 * 1024 }))).toBe(
      100,
    )
  })
})

describe('netShare', () => {
  it('is 0 for a trickle and for nothing, 100 for a full link and above', () => {
    expect(netShare(0)).toBe(0)
    expect(netShare(Number.NaN)).toBe(0)
    expect(netShare(10 * 1024)).toBe(0)
    expect(netShare(100 * 1024 * 1024)).toBeCloseTo(100, 6)
    expect(netShare(10 * 1024 * 1024 * 1024)).toBe(100)
  })

  it('puts 1 MB/s in the middle and rises with the speed', () => {
    expect(netShare(1024 * 1024)).toBeGreaterThan(49)
    expect(netShare(1024 * 1024)).toBeLessThan(51)
    expect(netShare(2e6)).toBeGreaterThan(netShare(1e6))
  })
})
