import { describe, expect, it } from 'vitest'

import {
  blankMenu,
  folderMenu,
  menuFor,
  needsShell,
  petalsFor,
  renameProblem,
  runLine,
  runnable,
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
    expect(folderMenu(true)).toEqual(['open', 'openTab', 'terminal', null, 'desktop', 'copyPath'])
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

describe('needsShell', () => {
  it('marks the actions that have no SFTP equivalent', () => {
    for (const id of ['terminal', 'compress', 'sudoOpen', 'database'] as const) {
      expect(needsShell(id), id).toBe(true)
    }
    for (const id of [
      'open',
      'rename',
      'delete',
      'download',
      'copyPath',
      'editor',
      'desktop',
    ] as const) {
      expect(needsShell(id), id).toBe(false)
    }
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

describe('menuFor permissions', () => {
  it('offers them for files and folders, not for links', () => {
    expect(menuFor({ dir: false, name: 'a', kind: 'file' })).toContain('permissions')
    expect(menuFor({ dir: true, name: 'a', kind: 'dir' })).toContain('permissions')
    expect(menuFor({ dir: false, name: 'a', kind: 'link' })).not.toContain('permissions')
  })

  it('needs a shell', () => {
    expect(needsShell('permissions')).toBe(true)
  })
})

describe('menuFor move', () => {
  it('offers moving to every item, links included, without a shell', () => {
    expect(menuFor({ dir: false, name: 'a', kind: 'link' })).toContain('move')
    expect(needsShell('move')).toBe(false)
  })
})

describe('open in a new tab', () => {
  it('is offered for folders of this server, not for files', () => {
    expect(menuFor({ dir: true, name: 'a', kind: 'dir' })).toContain('openTab')
    expect(menuFor({ dir: false, name: 'a', kind: 'file' })).not.toContain('openTab')
    expect(folderMenu(false)).not.toContain('openTab')
  })
})

describe('Run in Terminal', () => {
  it('is offered for a file that can be executed or is named as a shell script', () => {
    expect(runnable({ dir: false, name: 'deploy', perm: 0o755 })).toBe(true)
    expect(runnable({ dir: false, name: 'setup.SH', perm: 0o644 })).toBe(true)
    expect(runnable({ dir: false, name: 'notes.txt', perm: 0o644 })).toBe(false)
    expect(runnable({ dir: true, name: 'bin', perm: 0o755 })).toBe(false)
    expect(menuFor({ dir: false, name: 'deploy', perm: 0o700 })).toContain('run')
    expect(menuFor({ dir: false, name: 'notes.txt', perm: 0o644 })).not.toContain('run')
    expect(needsShell('run')).toBe(true)
  })

  it('types ./name, or sh ./name without the execute bit', () => {
    expect(runLine({ name: 'deploy.sh', perm: 0o755 })).toBe('./deploy.sh')
    expect(runLine({ name: 'deploy.sh', perm: 0o644 })).toBe('sh ./deploy.sh')
  })

  // A name is typed, not run: it must not turn into more than one word or
  // into a command of its own.
  it('quotes a name a shell would read differently', () => {
    expect(runLine({ name: 'my script.sh', perm: 0o755 })).toBe("./'my script.sh'")
    expect(runLine({ name: "it's.sh", perm: 0o755 })).toBe("./'it'\\''s.sh'")
    expect(runLine({ name: 'a;rm -rf ~.sh', perm: 0o644 })).toBe("sh ./'a;rm -rf ~.sh'")
    expect(runLine({ name: '$(id).sh', perm: 0o755 })).toBe("./'$(id).sh'")
  })
})
