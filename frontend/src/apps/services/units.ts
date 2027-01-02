// Pure helpers of the Services app: filters, states and log highlighting.
import type { ServiceAction, Unit } from '../../lib/api/services'

export type Filter = 'all' | 'running' | 'failed' | 'stopped'

export const FILTERS: readonly Filter[] = ['all', 'running', 'failed', 'stopped']

/** How a unit's state reads at a glance: the dot color and its filter. */
export type Health = 'ok' | 'busy' | 'failed' | 'off' | 'done'

/**
 * A unit that is active but keeps no live process: a oneshot that ran to its
 * end (`active (exited)`) is not working, and calling it "running" reads as a
 * lie beside a green dot. It stays in the active filter — it is not stopped —
 * but it reads as finished and gets the neutral dot.
 */
export function health(active: string, sub?: string): Health {
  switch (active) {
    case 'active':
      return sub === 'exited' ? 'done' : 'ok'
    case 'reloading':
      return 'ok'
    case 'activating':
    case 'deactivating':
      return 'busy'
    case 'failed':
      return 'failed'
  }
  return 'off'
}

export function matches(u: Unit, filter: Filter): boolean {
  const h = health(u.active)
  switch (filter) {
    case 'running':
      return h === 'ok' || h === 'busy' || h === 'done'
    case 'failed':
      return h === 'failed'
    case 'stopped':
      return h === 'off'
  }
  return true
}

export function counts(units: readonly Unit[]): Record<Filter, number> {
  const c: Record<Filter, number> = { all: 0, running: 0, failed: 0, stopped: 0 }
  for (const u of units) for (const f of FILTERS) if (matches(u, f)) c[f]++
  return c
}

/** The word for a unit's state; a finished oneshot is named by its sub-state. */
export function stateText(u: Pick<Unit, 'active' | 'sub'>, states: Record<string, string>): string {
  if (u.active === 'active' && u.sub === 'exited') {
    return states[u.sub] ?? states.active ?? u.active
  }
  return states[u.active] ?? u.active
}

/** The name without ".service", as people say it. */
export function shortName(name: string): string {
  return name.endsWith('.service') ? name.slice(0, -'.service'.length) : name
}

/** Units in filter whose name or description contains query, any case. */
export function visible(units: readonly Unit[], filter: Filter, query: string): Unit[] {
  const q = query.trim().toLowerCase()
  return units.filter(
    (u) =>
      matches(u, filter) &&
      (!q || u.name.toLowerCase().includes(q) || u.description.toLowerCase().includes(q)),
  )
}

/** Which actions make sense in a state; the others are disabled. */
export function canDo(active: string, action: ServiceAction): boolean {
  const h = health(active)
  switch (action) {
    case 'start':
      return h === 'off' || h === 'failed' || h === 'done'
    case 'stop':
      return h === 'ok' || h === 'busy' || h === 'done'
  }
  return true
}
