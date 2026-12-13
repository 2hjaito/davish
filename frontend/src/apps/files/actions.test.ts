import { describe, expect, it } from 'vitest'

import {
  blankMenu,
  folderMenu,
  forConnection,
  menuFor,
  petalsFor,
  renameProblem,
  stemLength,
} from './actions'

describe('menuFor', () => {
  it('offers the desktop, and ends with what cannot be undone', () => {
    const menu = menuFor()
    expect(menu).toContain('desktop')
    expect(menu.at(-1)).toBe('delete')
  })
})

describe('menuFor sudo', () => {
  it('offers Open with sudo for files and folders, right after Open', () => {
    expect(menuFor({ dir: false, name: 'a' }).slice(0, 2)).toEqual(['open', 'sudoOpen'])
    expect(menuFor({ dir: true, name: 'a' }).slice(0, 2)).toEqual(['open', 'sudoOpen'])
    expect(blankMenu()).not.toContain('sudoOpen')
  })
})

describe('menuFor a SQLite file', () => {
  it('opens it in Database, and only a file named like one', () => {
    expect(menuFor({ dir: false, name: 'app.sqlite3' })).toContain('database')
    expect(menuFor({ dir: false, name: 'App.DB' })).toContain('database')
    expect(menuFor({ dir: true, name: 'data.db' })).not.toContain('database')
    expect(menuFor({ dir: false, name: 'notes.txt' })).not.toContain('database')
  })
})

describe('blankMenu', () => {
  it('creates, and offers nothing that removes the folder', () => {
    const menu = blankMenu()
    expect(menu.slice(0, 2)).toEqual(['newFile', 'newFolder'])
    for (const id of ['delete', 'rename', 'compress'] as const) expect(menu).not.toContain(id)
  })
})

describe('folderMenu', () => {
  it('opens, opens a terminal and copies the path of a sidebar or path bar folder', () => {
    expect(folderMenu(true)).toEqual(['open', 'terminal', null, 'desktop', 'copyPath'])
  })

  it('does not pin a folder of another server to this desktop', () => {
    expect(folderMenu(false)).toEqual(['open', 'terminal', null, 'copyPath'])
  })

  it('never offers what changes the folder itself', () => {
    for (const same of [true, false]) {
      for (const id of ['delete', 'rename', 'compress'] as const) {
        expect(folderMenu(same)).not.toContain(id)
      }
    }
  })
})

describe('forConnection', () => {
  it('drops shell actions on an SFTP-only server and keeps the file ones', () => {
    expect(forConnection(menuFor({ dir: false, name: 'app.db' }), false)).toEqual([
      'open',
      null,
      'desktop',
      'download',
      'copyPath',
      null,
      'rename',
      null,
      'delete',
    ])
    expect(forConnection(petalsFor({ dir: true }), false)).toEqual(['rename', 'delete', 'desktop'])
    expect(forConnection(blankMenu(), false)).toEqual([
      'newFile',
      'newFolder',
      null,
      'desktop',
      'copyPath',
      null,
      'refresh',
    ])
    expect(forConnection(menuFor({ dir: false, name: 'a.txt' }), true)).toEqual(
      menuFor({ dir: false, name: 'a.txt' }),
    )
  })
})

describe('petalsFor', () => {
  it('fits files and folders', () => {
    expect(petalsFor({ dir: false })).toEqual(['editor', 'rename', 'delete', 'copyPath', 'desktop'])
    expect(petalsFor({ dir: true })).toEqual([
      'terminal',
      'rename',
      'delete',
      'compress',
      'desktop',
    ])
  })
})

describe('renameProblem', () => {
  it('accepts a new plain name', () => {
    expect(renameProblem('a.txt', ' b.txt ')).toBeNull()
  })

  it('names what is wrong', () => {
    expect(renameProblem('a', '  ')).toBe('empty')
    expect(renameProblem('a', '..')).toBe('empty')
    expect(renameProblem('a', 'x/y')).toBe('slash')
    expect(renameProblem('a', 'a')).toBe('same')
  })
})

describe('stemLength', () => {
  it('stops before the extension, keeping dotfiles whole', () => {
    expect(stemLength('nginx.conf')).toBe(5)
    expect(stemLength('.bashrc')).toBe(7)
    expect(stemLength('Makefile')).toBe(8)
  })
})
