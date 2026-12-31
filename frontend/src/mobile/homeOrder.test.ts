import { describe, expect, it } from 'vitest'

import type { AppId } from '../apps/types'
import { GRID_APPS } from './home'
import {
  addApp,
  FIRST_PAGE_MAX,
  moveApp,
  moveToPage,
  pagesFrom,
  removeApp,
  swapWithDock,
} from './homeOrder'

const ids = (...a: string[]) => a as AppId[]

describe('the home screen pages', () => {
  it('starts as one page of the default grid', () => {
    expect(pagesFrom(null)).toEqual([GRID_APPS])
  })

  it('takes the single page of earlier versions as the first page', () => {
    expect(pagesFrom(['files', 'git'])).toEqual([['files', 'git']])
  })

  it('keeps known apps once, pages within their size, drops empty pages', () => {
    expect(pagesFrom([['files', 'nope'], [], ['files', 'git']])).toEqual([['files'], ['git']])
    const many = Array(30)
      .fill('x')
      .map((_, i) => GRID_APPS[i % GRID_APPS.length])
    expect(pagesFrom([many])[0]!.length).toBeLessThanOrEqual(FIRST_PAGE_MAX)
  })

  it('adds an app to a page, or a new page past the last', () => {
    expect(addApp([ids('files')], 'git', 0)).toEqual([['files', 'git']])
    expect(addApp([ids('files')], 'git', 1)).toEqual([['files'], ['git']])
    expect(addApp([ids('files')], 'files', 1)).toEqual([['files']])
  })

  it('removes an app, dropping a page it leaves empty', () => {
    expect(removeApp([ids('files'), ids('git')], 'git')).toEqual([['files']])
  })

  it('moves an app onto another, as an iPhone does', () => {
    expect(moveApp([ids('a', 'b', 'c', 'd')], 'a' as AppId, 'c' as AppId)).toEqual([
      ['b', 'c', 'a', 'd'],
    ])
    expect(moveApp([ids('a', 'b', 'c')], 'c' as AppId, 'a' as AppId)).toEqual([['c', 'a', 'b']])
    expect(moveApp([ids('a', 'b'), ids('c')], 'c' as AppId, 'b' as AppId)).toEqual([
      ['a', 'c', 'b'],
    ])
  })

  it('moves an app to the end of a page, or to a new one', () => {
    expect(moveToPage([ids('a', 'b')], 'a' as AppId, 1)).toEqual([['b'], ['a']])
    expect(moveToPage([ids('a'), ids('b')], 'b' as AppId, 0)).toEqual([['a', 'b']])
  })

  it('swaps an app with one from the Dock', () => {
    expect(swapWithDock([ids('a', 'b')], 'b' as AppId, 'logs')).toEqual([['a', 'logs']])
  })
})

describe('pages that hold widgets', () => {
  const keep = new Set([1])

  it('stay when their last app leaves', () => {
    const pages = [ids('files'), ids('cron'), ids('ports')]
    expect(removeApp(pages, 'cron' as AppId, keep)).toEqual([['files'], [], ['ports']])
    expect(moveToPage(pages, 'cron' as AppId, 0, keep)).toEqual([['files', 'cron'], [], ['ports']])
    expect(moveApp(pages, 'cron' as AppId, 'files' as AppId, keep)).toEqual([
      ['cron', 'files'],
      [],
      ['ports'],
    ])
  })

  it('are kept when read back empty', () => {
    expect(pagesFrom([['files'], [], ['ports']], keep)).toEqual([['files'], [], ['ports']])
    expect(pagesFrom([['files'], [], ['ports']])).toEqual([['files'], ['ports']])
  })
})
