// The Dock's pins: one list, in Dock order, where each pin says on which
// servers it shows. One order for every server; a server skips the pins it
// does not show, and they keep their places.

import { DEFAULT_PINS } from './dockItems'

/**
 * A pinned app. Without only it shows on every server not in except; with
 * only, on those servers alone. Plain all-servers pins are just { id }.
 */
export interface Pin {
  id: string
  only?: string[]
  except?: string[]
}

/** How a pin reaches a server: not at all, as an all-servers pin, or as a pin of some servers. */
export type PinScope = 'off' | 'all' | 'some'

/** What the Dock's menu and Launchpad offer; "here" is the open server. */
export type PinChoice = 'pinAll' | 'pinOnlyHere' | 'pinHere' | 'unpinAll' | 'unpinHere' | 'unpin'

export function shownOn(pin: Pin, serverID: string): boolean {
  if (pin.only) return pin.only.includes(serverID)
  return !pin.except?.includes(serverID)
}

export function scope(pins: readonly Pin[], id: string, serverID: string): PinScope {
  const pin = pins.find((p) => p.id === id)
  if (!pin || !shownOn(pin, serverID)) return 'off'
  return pin.only ? 'some' : 'all'
}

/** The ids the Dock shows on serverID, in Dock order. */
export function idsOn(pins: readonly Pin[], serverID: string): string[] {
  return pins.filter((p) => shownOn(p, serverID)).map((p) => p.id)
}

/**
 * What to offer for an app on serverID. Removing asks where unless the pin
 * is on this server alone; with no server open, only all servers is offered.
 */
export function pinChoices(pins: readonly Pin[], id: string, serverID: string): PinChoice[] {
  const e = pins.find((p) => p.id === id)
  if (!serverID) return e && !e.only ? ['unpinAll'] : ['pinAll']
  if (!e || !shownOn(e, serverID)) return ['pinAll', e ? 'pinHere' : 'pinOnlyHere']
  if (!e.only) return ['unpinAll', 'unpinHere']
  return e.only.length > 1 ? ['pinAll', 'unpinAll', 'unpinHere'] : ['pinAll', 'unpin']
}

export function isUnpin(choice: PinChoice): boolean {
  return choice.startsWith('unpin')
}

/** A pin in normal form: no empty except, no repeats; null when only is left empty. */
function normal(
  id: string,
  only: readonly string[] | undefined,
  except: readonly string[] | undefined,
): Pin | null {
  if (only) {
    const servers = [...new Set(only)]
    return servers.length ? { id, only: servers } : null
  }
  const out = except ? [...new Set(except)] : []
  return out.length ? { id, except: out } : { id }
}

/** pins with id's pin replaced in place, appended when new, or removed for null. */
function put(pins: readonly Pin[], id: string, pin: Pin | null): Pin[] {
  const at = pins.findIndex((p) => p.id === id)
  if (at < 0) return pin ? [...pins, pin] : [...pins]
  return pin ? pins.map((p, i) => (i === at ? pin : p)) : pins.filter((_, i) => i !== at)
}

export function applyChoice(
  pins: readonly Pin[],
  choice: PinChoice,
  id: string,
  serverID: string,
): Pin[] {
  const e = pins.find((p) => p.id === id)
  switch (choice) {
    case 'pinAll':
      return put(pins, id, { id })
    case 'unpinAll':
      return put(pins, id, null)
    case 'pinOnlyHere':
    case 'pinHere':
      if (!serverID) return [...pins]
      if (!e) return put(pins, id, { id, only: [serverID] })
      return put(
        pins,
        id,
        e.only
          ? normal(id, [...e.only, serverID], undefined)
          : normal(
              id,
              undefined,
              e.except?.filter((s) => s !== serverID),
            ),
      )
    case 'unpinHere':
    case 'unpin':
      if (!serverID || !e) return [...pins]
      return put(
        pins,
        id,
        e.only
          ? normal(
              id,
              e.only.filter((s) => s !== serverID),
              undefined,
            )
          : normal(id, undefined, [...(e.except ?? []), serverID]),
      )
  }
}

/**
 * pins with id moved to just before `before`, or to the end when before is
 * null or not pinned. Pins this server does not show keep their places; an
 * app that is not pinned leaves the pins as they were.
 */
export function movePin(pins: readonly Pin[], id: string, before: string | null): Pin[] {
  const pin = pins.find((p) => p.id === id)
  if (!pin) return [...pins]
  const rest = pins.filter((p) => p.id !== id)
  const at = before === null ? -1 : rest.findIndex((p) => p.id === before)
  return at < 0 ? [...rest, pin] : [...rest.slice(0, at), pin, ...rest.slice(at)]
}

/** pins without serverID in any only or except: a deleted server, or one reset to the shared Dock. */
export function dropServer(pins: readonly Pin[], serverID: string): Pin[] {
  return pins.flatMap((p) => {
    const pin = normal(
      p.id,
      p.only?.filter((s) => s !== serverID),
      p.except?.filter((s) => s !== serverID),
    )
    return pin ? [pin] : []
  })
}

/** True when serverID has pins of its own or pins removed from it alone. */
export function hasOwn(pins: readonly Pin[], serverID: string): boolean {
  return pins.some((p) => p.only?.includes(serverID) || p.except?.includes(serverID))
}

export function defaultPins(): Pin[] {
  return DEFAULT_PINS.map((id) => ({ id }))
}

/** True while the Dock holds the first-run pins, in their order, on every server. */
export function isDefault(pins: readonly Pin[]): boolean {
  return (
    pins.length === DEFAULT_PINS.length &&
    pins.every((p, i) => p.id === DEFAULT_PINS[i] && !p.only && !p.except)
  )
}

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((s): s is string => typeof s === 'string' && s !== '') : []

/**
 * The pins from settings: stored when it is a list, else the ids of the old
 * dock:pinned list as pins on all servers. A damaged entry is dropped, and a
 * damaged only never turns a pin into one on every server.
 */
export function pinsFrom(stored: unknown, legacy: readonly string[]): Pin[] {
  if (!Array.isArray(stored)) return [...new Set(strings(legacy))].map((id) => ({ id }))
  const seen = new Set<string>()
  const out: Pin[] = []
  for (const item of stored as unknown[]) {
    if (typeof item !== 'object' || item === null) continue
    const { id, only, except } = item as Record<string, unknown>
    if (typeof id !== 'string' || id === '' || seen.has(id)) continue
    const pin =
      only === undefined
        ? normal(id, undefined, strings(except))
        : normal(id, strings(only), undefined)
    if (!pin) continue
    seen.add(id)
    out.push(pin)
  }
  return out
}
