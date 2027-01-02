import { describe, expect, it, vi } from 'vitest'

import type { Server } from '../stores/servers.svelte'
import { folderKey, intoFolder, reordered } from './serverDrag'

const srv = (id: string, group = ''): Server =>
  ({
    id,
    name: id,
    host: 'h',
    port: 22,
    user: 'u',
    auth: 'agent',
    group,
    state: 'disconnected',
  }) as Server

describe('folderKey', () => {
  it('reads folders folded and without stray spaces', () => {
    expect(folderKey(' Prod ')).toBe(folderKey('prod'))
    expect(folderKey(undefined)).toBe('')
  })
})

describe('reordered', () => {
  it('moves a row to the place it was dropped on, whatever folder it was in', () => {
    const list = [srv('a', 'one'), srv('b', 'one'), srv('c', 'two')]
    expect(reordered(list, 'c', 'a').map((s) => s.id)).toEqual(['c', 'a', 'b'])
  })

  it('leaves the list alone when either row is gone', () => {
    const list = [srv('a'), srv('b')]
    expect(reordered(list, 'x', 'a').map((s) => s.id)).toEqual(['a', 'b'])
  })
})

describe('intoFolder', () => {
  it('puts the row at the end of the folder it was dropped on', () => {
    const list = [srv('a', 'one'), srv('b', 'two'), srv('c', 'two')]
    expect(intoFolder(list, 'a', 'two').map((s) => s.id)).toEqual(['b', 'c', 'a'])
  })

  it('does not invent a folder that has no rows to land after', () => {
    const list = [srv('a', 'one')]
    expect(intoFolder(list, 'a', 'empty').map((s) => s.id)).toEqual(['a'])
  })
})

describe('dropServer', () => {
  it('saves the new folder before the order, then the order', async () => {
    const calls: string[] = []
    const save = vi.fn(async () => {
      calls.push('save')
      return {} as Server
    })
    const reorder = vi.fn(async () => {
      calls.push('reorder')
    })
    vi.doMock('../stores/servers.svelte', () => ({
      servers: { list: [srv('a', 'one'), srv('b', 'two')], save, reorder },
    }))
    vi.resetModules()
    const mod = await import('./serverDrag')
    await mod.dropServer('a', ['a', 'b'], 'two')
    expect(calls).toEqual(['save', 'reorder'])
    expect(save).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a', group: 'two', password: '' }),
    )
    vi.doUnmock('../stores/servers.svelte')
  })

  it('saves only the order when the folder did not change', async () => {
    const save = vi.fn(async () => ({}) as Server)
    const reorder = vi.fn(async () => {})
    vi.doMock('../stores/servers.svelte', () => ({
      servers: { list: [srv('a', 'PROD'), srv('b', 'prod')], save, reorder },
    }))
    vi.resetModules()
    const mod = await import('./serverDrag')
    // Folders compare folded, so "prod" is the folder it is already in.
    await mod.dropServer('a', ['b', 'a'], 'prod')
    expect(save).not.toHaveBeenCalled()
    expect(reorder).toHaveBeenCalledWith(['b', 'a'])
    vi.doUnmock('../stores/servers.svelte')
  })
})
