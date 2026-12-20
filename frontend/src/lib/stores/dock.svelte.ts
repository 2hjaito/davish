import { DEFAULT_PINS } from '../shell/dockItems'
import {
  applyChoice,
  defaultPins,
  dropServer,
  hasOwn,
  idsOn,
  isDefault,
  movePin,
  pinChoices,
  pinsFrom,
  scope,
  type Pin,
  type PinChoice,
  type PinScope,
} from '../shell/dockPins'
import { load, save } from './persist'

const KEY = 'dock:pins'
// Before pins had servers: a list of ids. Read once to carry it over, and
// left alone so an older Davish still finds its Dock.
const LEGACY = 'dock:pinned'

/**
 * The apps pinned to the Dock, in one order for every server; each pin shows
 * on all servers or on some. The Dock and Launchpad pin and unpin, the Dock
 * reorders.
 */
class DockPins {
  // An object, not a bare list: load hands back its fallback for a stored
  // list when the fallback is null, so a missing key and an emptied Dock
  // would look the same.
  pins = $state<Pin[]>(
    pinsFrom(load<{ pins: unknown }>(KEY, { pins: null }).pins, load(LEGACY, [...DEFAULT_PINS])),
  )

  has(id: string, serverID: string): boolean {
    return this.scope(id, serverID) !== 'off'
  }

  scope(id: string, serverID: string): PinScope {
    return scope(this.pins, id, serverID)
  }

  idsOn(serverID: string): string[] {
    return idsOn(this.pins, serverID)
  }

  choices(id: string, serverID: string): PinChoice[] {
    return pinChoices(this.pins, id, serverID)
  }

  apply(choice: PinChoice, id: string, serverID: string) {
    this.#set(applyChoice(this.pins, choice, id, serverID))
  }

  /** Moves a pin to just before another, or to the end when before is null. */
  move(id: string, before: string | null) {
    const pins = movePin(this.pins, id, before)
    if (pins.map((p) => p.id).join() === this.pins.map((p) => p.id).join()) return
    this.#set(pins)
  }

  /** A deleted server takes its own pins and removals with it. */
  forgetServer(serverID: string) {
    if (hasOwn(this.pins, serverID)) this.#set(dropServer(this.pins, serverID))
  }

  /** True when serverID has pins of its own or pins removed from it alone. */
  hasOwn(serverID: string): boolean {
    return hasOwn(this.pins, serverID)
  }

  /** True while the Dock holds the first-run pins, in their order, on every server. */
  get isDefault(): boolean {
    return isDefault(this.pins)
  }

  resetAll() {
    this.#set(defaultPins())
  }

  /** Drops serverID's own pins and removals; it shows the shared Dock again. */
  resetOn(serverID: string) {
    this.#set(dropServer(this.pins, serverID))
  }

  #set(pins: Pin[]) {
    this.pins = pins
    save(KEY, { pins })
  }
}

export const dockPins = new DockPins()
