import { describe, expect, it } from 'vitest'

import { matchSuggestions, SuggestList, type Suggestion } from './suggest.svelte'

const UNITS = ['cron.service', 'nginx.service', 'ssh.service', 'sshd-keygen.service']
const values = (list: readonly Suggestion[]) => list.map((s) => s.value)

describe('matchSuggestions', () => {
  it('offers every suggestion for an empty query', () => {
    expect(values(matchSuggestions(UNITS, ''))).toEqual(UNITS)
    expect(values(matchSuggestions(UNITS, '  '))).toEqual(UNITS)
  })

  it('lists values that start with the query first, then those that contain it, any case', () => {
    expect(
      values(matchSuggestions(['openssh.service', 'ssh.service', 'cron.service'], 'SSH')),
    ).toEqual(['ssh.service', 'openssh.service'])
  })

  it('also finds a suggestion by its label', () => {
    const ports = [
      { value: '127.0.0.1:3000', label: 'shop-api-1' },
      { value: '127.0.0.1:5432', label: 'postgres' },
    ]
    expect(matchSuggestions(ports, 'shop')).toEqual([ports[0]])
  })

  it('drops repeated values, which a keyed list cannot show, keeping the first', () => {
    expect(
      matchSuggestions([{ value: 'uptime', label: 'Up' }, 'df -h', { value: 'uptime' }], ''),
    ).toEqual([{ value: 'uptime', label: 'Up' }, { value: 'df -h' }])
  })
})

/** A list for a field that holds value; key is what load answers for. */
function setup(value = '', key = 'journal') {
  const field = $state({ value, key })
  const list = new SuggestList({ value: () => field.value, key: () => field.key })
  return { field, list }
}

describe('SuggestList with suggestions it loads', () => {
  // The bug: the Logs field keeps the last source followed, and a <datalist>
  // offered only what matched it, so one entry or none.
  it('lists every suggestion when opened on a field that already holds one', async () => {
    const { list } = setup('ssh.service')
    await list.show(async () => UNITS)
    expect(list.open).toBe(true)
    expect(values(list.items)).toEqual(UNITS)
  })

  it('filters by the field once the user types', async () => {
    const { field, list } = setup('ssh.service')
    await list.show(async () => UNITS)
    field.value = 'ssh'
    list.edit(async () => UNITS)
    expect(values(list.items)).toEqual(['ssh.service', 'sshd-keygen.service'])
  })

  it('lists every suggestion again when reopened after typing', async () => {
    const { field, list } = setup()
    await list.show(async () => UNITS)
    field.value = 'nginx'
    list.edit(async () => UNITS)
    list.close()
    await list.show(async () => UNITS)
    expect(values(list.items)).toEqual(UNITS)
  })

  it('opens when the user types into a closed list', async () => {
    const { field, list } = setup()
    field.value = 'cr'
    list.edit(async () => UNITS)
    expect(list.open).toBe(true)
    await Promise.resolve()
    await Promise.resolve()
    expect(values(list.items)).toEqual(['cron.service'])
  })

  it('says it is loading while it has nothing to show yet', async () => {
    const { list } = setup()
    let answer: (v: string[]) => void = () => {}
    const pending = list.show(() => new Promise((r) => (answer = r)))
    expect(list.items).toEqual([])
    expect(list.loading).toBe(true)
    answer(UNITS)
    await pending
    expect(list.loading).toBe(false)
    expect(values(list.items)).toEqual(UNITS)
  })

  it('does not show an answer for another key, such as the kind it was opened for', async () => {
    const { field, list } = setup()
    let answer: (v: string[]) => void = () => {}
    const pending = list.show(() => new Promise((r) => (answer = r)))
    field.key = 'docker'
    answer(UNITS)
    await pending
    expect(list.items).toEqual([])
  })

  it('keeps only the latest answer', async () => {
    const { list } = setup()
    let first: (v: string[]) => void = () => {}
    const slow = list.show(() => new Promise((r) => (first = r)))
    await list.show(async () => ['ssh.service'])
    first(UNITS)
    await slow
    expect(values(list.items)).toEqual(['ssh.service'])
  })

  it('shows nothing when loading fails', async () => {
    const { list } = setup()
    await list.show(() => Promise.reject(new Error('gone')))
    expect(list.loading).toBe(false)
    expect(list.items).toEqual([])
  })
})

describe('SuggestList with suggestions given up front', () => {
  it('lists all of them whatever the field holds, and filters once the user types', () => {
    const field = $state({ value: 'Office' })
    const list = new SuggestList({ value: () => field.value, options: () => ['Home', 'Office'] })
    void list.show()
    expect(values(list.items)).toEqual(['Home', 'Office'])
    field.value = 'h'
    list.edit()
    expect(values(list.items)).toEqual(['Home'])
  })

  it('shows suggestions that arrive while it is open', () => {
    const field = $state({ value: '127.0.0.1:3000', options: [] as Suggestion[] })
    const list = new SuggestList({ value: () => field.value, options: () => field.options })
    void list.show()
    expect(list.items).toEqual([])
    expect(list.loading).toBe(false)
    field.options = [{ value: '127.0.0.1:8080', label: 'web' }]
    expect(values(list.items)).toEqual(['127.0.0.1:8080'])
  })
})

describe('SuggestList choice', () => {
  it('chooses nothing until the arrow keys move, and stays within the list', async () => {
    const { list } = setup()
    await list.show(async () => UNITS)
    expect(list.chosen).toBeUndefined()
    list.move(1)
    expect(list.chosen).toBe('cron.service')
    list.move(-1)
    expect(list.chosen).toBeUndefined()
    for (let i = 0; i < 10; i++) list.move(1)
    expect(list.chosen).toBe('sshd-keygen.service')
  })

  it('forgets the choice when the user types or the list closes', async () => {
    const { field, list } = setup()
    await list.show(async () => UNITS)
    list.move(1)
    field.value = 's'
    list.edit(async () => UNITS)
    expect(list.chosen).toBeUndefined()
    list.move(1)
    list.close()
    expect(list.open).toBe(false)
    expect(list.chosen).toBeUndefined()
  })
})
