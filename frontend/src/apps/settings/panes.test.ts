import { afterAll, beforeAll, describe, expect, it } from 'vitest'

import { loadLang } from '../../lib/i18n'
import { fold, PANES, searchPanes } from './panes'

describe('searchPanes', () => {
  it('lists every pane for an empty query', () => {
    expect(searchPanes('  ')).toEqual([...PANES])
  })

  it('finds a pane by the name of one of its rows', () => {
    // "Prompt Davish" is a Terminal row; "Cỡ chữ" is one of Terminal and of Editor.
    expect(searchPanes('prompt')).toEqual(['terminal'])
    expect(searchPanes('cỡ chữ')).toEqual(['terminal', 'editor'])
  })

  it('finds the terminal rows added for solid background and scrollback', () => {
    expect(searchPanes('cuộn lại')).toEqual(['terminal'])
  })

  it('finds the terminal row for Option as the Meta key', () => {
    expect(searchPanes('phím meta')).toEqual(['terminal'])
  })

  it('has a Files pane, found by its rows', () => {
    expect(searchPanes('file ẩn')).toEqual(['files'])
    expect(searchPanes('dung lượng thư mục')).toEqual(['files'])
  })

  it('ignores case and Vietnamese accents', () => {
    expect(searchPanes('BAO MAT')).toContain('security')
    expect(searchPanes('dock')).toContain('dock')
    expect(fold('Đóng đi')).toBe('dong di')
  })

  it('puts the account first and Davish last, with the lock under the account', () => {
    expect(PANES[0]).toBe('account')
    expect(PANES[PANES.length - 1]).toBe('about')
    expect(searchPanes('khóa app')).toContain('account')
    expect(searchPanes('kiểm tra ngay')).toEqual(['about'])
  })

  it('has a Keyboard pane after General, found by its name', () => {
    expect(PANES.indexOf('keyboard')).toBe(PANES.indexOf('general') + 1)
    expect(searchPanes('bàn phím')).toEqual(['keyboard'])
    expect(searchPanes('keybindings.json')).toEqual(['keyboard'])
  })

  it('finds nothing for unknown words', () => {
    expect(searchPanes('zzzz')).toEqual([])
  })
})

describe('searchPanes in English', () => {
  beforeAll(() => loadLang('en'))
  afterAll(() => loadLang('vi'))

  it('finds the Keyboard pane by its name', () => {
    expect(searchPanes('keyboard')).toEqual(['keyboard'])
  })
})
