import { describe, expect, it } from 'vitest'

import { DEFAULT_PINS } from './dockItems'
import {
  applyChoice,
  defaultPins,
  dropServer,
  hasOwn,
  idsOn,
  isDefault,
  isUnpin,
  movePin,
  pinChoices,
  pinsFrom,
  scope,
  type Pin,
  type PinChoice,
} from './dockPins'

const A = 'srv-a'
const B = 'srv-b'
const all = (id: string): Pin => ({ id })

describe('where a pin shows', () => {
  const pins: Pin[] = [all('terminal'), { id: 'docker', except: [B] }, { id: 'git', only: [A] }]

  it('shows all-servers pins except where removed, and only-pins where named', () => {
    expect(idsOn(pins, A)).toEqual(['terminal', 'docker', 'git'])
    expect(idsOn(pins, B)).toEqual(['terminal'])
    expect(idsOn(pins, '')).toEqual(['terminal', 'docker'])
  })

  it('names how a pin reaches a server', () => {
    expect(scope(pins, 'terminal', A)).toBe('all')
    expect(scope(pins, 'git', A)).toBe('some')
    expect(scope(pins, 'git', B)).toBe('off')
    expect(scope(pins, 'docker', B)).toBe('off')
    expect(scope(pins, 'nope', A)).toBe('off')
  })
})

describe('pinChoices', () => {
  it('offers both scopes for an app pinned nowhere', () => {
    expect(pinChoices([], 'git', A)).toEqual(['pinAll', 'pinOnlyHere'])
  })

  it('says "on", not "only on", when the app is pinned elsewhere', () => {
    expect(pinChoices([{ id: 'git', only: [B] }], 'git', A)).toEqual(['pinAll', 'pinHere'])
    expect(pinChoices([{ id: 'git', except: [A] }], 'git', A)).toEqual(['pinAll', 'pinHere'])
  })

  it('asks where to remove an all-servers pin', () => {
    expect(pinChoices([all('git')], 'git', A)).toEqual(['unpinAll', 'unpinHere'])
  })

  it('removes a pin of this server alone without asking where', () => {
    expect(pinChoices([{ id: 'git', only: [A] }], 'git', A)).toEqual(['pinAll', 'unpin'])
  })

  it('asks where to remove a pin of several servers', () => {
    expect(pinChoices([{ id: 'git', only: [A, B] }], 'git', A)).toEqual([
      'pinAll',
      'unpinAll',
      'unpinHere',
    ])
  })

  it('offers all servers only, with no server open', () => {
    expect(pinChoices([], 'git', '')).toEqual(['pinAll'])
    expect(pinChoices([all('git')], 'git', '')).toEqual(['unpinAll'])
    expect(pinChoices([{ id: 'git', only: [A] }], 'git', '')).toEqual(['pinAll'])
  })

  it('tells removals from pins', () => {
    const removals: PinChoice[] = ['unpin', 'unpinAll', 'unpinHere']
    const pinnings: PinChoice[] = ['pinAll', 'pinHere', 'pinOnlyHere']
    expect(removals.every(isUnpin)).toBe(true)
    expect(pinnings.some(isUnpin)).toBe(false)
  })
})

describe('applyChoice', () => {
  const base: Pin[] = [all('terminal'), all('files')]

  it('pinAll appends a new pin and makes a scoped one plain, in place', () => {
    expect(applyChoice(base, 'pinAll', 'git', A)).toEqual([...base, all('git')])
    expect(applyChoice([{ id: 'git', only: [A] }, all('files')], 'pinAll', 'git', B)).toEqual([
      all('git'),
      all('files'),
    ])
    expect(applyChoice([{ id: 'git', except: [A] }], 'pinAll', 'git', B)).toEqual([all('git')])
  })

  it('pinOnlyHere appends a pin of this server', () => {
    expect(applyChoice(base, 'pinOnlyHere', 'git', A)).toEqual([...base, { id: 'git', only: [A] }])
  })

  it('pinHere adds this server in place, once', () => {
    expect(applyChoice([{ id: 'git', only: [B] }, all('files')], 'pinHere', 'git', A)).toEqual([
      { id: 'git', only: [B, A] },
      all('files'),
    ])
    expect(applyChoice([{ id: 'git', only: [A] }], 'pinHere', 'git', A)).toEqual([
      { id: 'git', only: [A] },
    ])
    expect(applyChoice([{ id: 'git', except: [A, B] }], 'pinHere', 'git', A)).toEqual([
      { id: 'git', except: [B] },
    ])
    expect(applyChoice([{ id: 'git', except: [A] }], 'pinHere', 'git', A)).toEqual([all('git')])
  })

  it('unpinAll removes the pin wherever it showed', () => {
    expect(applyChoice([{ id: 'git', only: [A, B] }, all('files')], 'unpinAll', 'git', A)).toEqual([
      all('files'),
    ])
  })

  it('unpinHere hides an all-servers pin on this server only', () => {
    expect(applyChoice([all('git')], 'unpinHere', 'git', A)).toEqual([{ id: 'git', except: [A] }])
  })

  it('unpinHere and unpin drop this server, and the pin when no server is left', () => {
    expect(applyChoice([{ id: 'git', only: [A, B] }], 'unpinHere', 'git', A)).toEqual([
      { id: 'git', only: [B] },
    ])
    expect(applyChoice([{ id: 'git', only: [A] }, all('files')], 'unpin', 'git', A)).toEqual([
      all('files'),
    ])
  })

  it('never scopes a pin to no server', () => {
    expect(applyChoice(base, 'pinOnlyHere', 'git', '')).toEqual(base)
    expect(applyChoice([all('git')], 'unpinHere', 'git', '')).toEqual([all('git')])
  })
})

describe('movePin', () => {
  const abc = [all('a'), all('b'), all('c')]

  it('moves a pin to just before another, or to the end', () => {
    expect(movePin(abc, 'c', 'a')).toEqual([all('c'), all('a'), all('b')])
    expect(movePin(abc, 'a', null)).toEqual([all('b'), all('c'), all('a')])
    expect(movePin(abc, 'a', 'running')).toEqual([all('b'), all('c'), all('a')])
  })

  it('keeps pins of other servers in their places, and the moved pin its scope', () => {
    const pins: Pin[] = [all('a'), { id: 'w', only: [B] }, all('b'), { id: 'c', only: [A] }]
    expect(movePin(pins, 'c', 'b')).toEqual([
      all('a'),
      { id: 'w', only: [B] },
      { id: 'c', only: [A] },
      all('b'),
    ])
  })

  it('leaves the pins as they were for an app that is not pinned', () => {
    expect(movePin(abc, 'x', 'b')).toEqual(abc)
  })
})

describe('dropServer and hasOwn', () => {
  it('drops the server from every pin, and pins left with no server', () => {
    const pins: Pin[] = [
      { id: 'git', only: [A] },
      { id: 'db', only: [A, B] },
      { id: 'docker', except: [A] },
      all('files'),
    ]
    expect(hasOwn(pins, A)).toBe(true)
    expect(hasOwn(pins, 'other')).toBe(false)
    expect(dropServer(pins, A)).toEqual([{ id: 'db', only: [B] }, all('docker'), all('files')])
  })
})

describe('defaults', () => {
  it('are the first-run apps on all servers', () => {
    expect(defaultPins()).toEqual(DEFAULT_PINS.map(all))
    expect(isDefault(defaultPins())).toBe(true)
    expect(isDefault(movePin(defaultPins(), DEFAULT_PINS[1]!, DEFAULT_PINS[0]!))).toBe(false)
    expect(isDefault(applyChoice(defaultPins(), 'unpinHere', DEFAULT_PINS[0]!, A))).toBe(false)
  })
})

describe('pinsFrom', () => {
  it('turns the old list of ids into pins on all servers', () => {
    expect(pinsFrom(undefined, ['files', 'terminal'])).toEqual([all('files'), all('terminal')])
    expect(pinsFrom('junk', ['files'])).toEqual([all('files')])
  })

  it('keeps a stored list, even an empty one', () => {
    expect(pinsFrom([], ['files'])).toEqual([])
    expect(pinsFrom([{ id: 'git', only: [A] }], ['files'])).toEqual([{ id: 'git', only: [A] }])
  })

  it('drops damaged entries, and never widens a damaged scope to all servers', () => {
    const stored = [
      all('a'),
      null,
      'b',
      { id: '' },
      { id: 3 },
      { id: 'a', only: [B] },
      { id: 'c', only: 'x' },
      { id: 'd', only: [] },
      { id: 'g', only: [7] },
      { id: 'e', except: [A, 7, A] },
      { id: 'f', only: [A], except: [B] },
    ]
    expect(pinsFrom(stored, [])).toEqual([
      all('a'),
      { id: 'e', except: [A] },
      { id: 'f', only: [A] },
    ])
  })
})
