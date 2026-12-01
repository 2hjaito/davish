// What the RAM widget makes of the memory figures the collector already reads
// (ADR 0026): no command of its own. The split is Monitor's, so the widget
// and Monitor never show different numbers. Amber starts at the memory alert
// threshold set in Settings and red at 95 %, which with the default threshold
// is where Monitor and the menu bar change color too.
import type { Metrics } from '../stores/metrics.svelte'

export type MemLevel = '' | 'warn' | 'danger'

/** Red from this share, or from the alert threshold if it is set higher. */
export const DANGER_PCT = 95

export function memLevel(pct: number, alertPct: number): MemLevel {
  if (!Number.isFinite(pct)) return ''
  if (pct >= Math.max(DANGER_PCT, alertPct)) return 'danger'
  if (pct >= alertPct) return 'warn'
  return ''
}

/** Bytes, except pct. */
export interface MemSplit {
  total: number
  used: number
  cache: number
  free: number
  /** used / total × 100, 0 to 100 */
  pct: number
  swapUsed: number
  swapTotal: number
  hasSwap: boolean
}

/**
 * A reading split as Monitor splits it: used already leaves out reclaimable
 * cache (as `free` does), cache is cut to what used leaves, and free is what
 * nothing holds. Null until the total is known.
 */
export function splitMemory(
  m: Pick<Metrics, 'memUsed' | 'memTotal' | 'memCache' | 'swapUsed' | 'swapTotal'>,
): MemSplit | null {
  const total = m.memTotal
  if (!Number.isFinite(total) || total <= 0) return null
  const used = Math.min(total, Math.max(0, m.memUsed))
  const cache = Math.min(Math.max(0, m.memCache), total - used)
  return {
    total,
    used,
    cache,
    free: total - used - cache,
    pct: (used / total) * 100,
    swapUsed: m.swapUsed,
    swapTotal: m.swapTotal,
    hasSwap: m.swapTotal > 0,
  }
}
