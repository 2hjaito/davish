import { describe, expect, it } from 'vitest'

import { absoluteCwd, cwdFromTitle, fitPath, lastFolder, parseOsc7, ranIn, tabCwd } from './cwd'

describe('parseOsc7', () => {
  it('reads the path after the host', () => {
    expect(parseOsc7('file://vps/var/www/shop')).toBe('/var/www/shop')
    expect(parseOsc7('file:///srv')).toBe('/srv')
  })

  it('decodes percent escapes', () => {
    expect(parseOsc7('file://vps/srv/100%25%20done')).toBe('/srv/100% done')
  })

  it('keeps a path that is not valid escaping', () => {
    expect(parseOsc7('file://vps/srv/100%')).toBe('/srv/100%')
  })

  it('drops anything else', () => {
    expect(parseOsc7('http://vps/srv')).toBeNull()
    expect(parseOsc7('file://vps')).toBeNull()
    expect(parseOsc7('')).toBeNull()
  })
})

describe('cwdFromTitle', () => {
  it('reads the folder of a shell title', () => {
    expect(cwdFromTitle('dang@vps: ~/projects')).toBe('~/projects')
    expect(cwdFromTitle('root@vps:/etc/nginx')).toBe('/etc/nginx')
    expect(cwdFromTitle('dang@vps: /srv/my app')).toBe('/srv/my app')
  })

  it('ignores the titles of programs', () => {
    expect(cwdFromTitle('vim notes.txt')).toBeNull()
    expect(cwdFromTitle('htop')).toBeNull()
    expect(cwdFromTitle('dang@vps: running tests')).toBeNull()
  })
})

describe('absoluteCwd', () => {
  it('expands home', () => {
    expect(absoluteCwd('~', '/home/d')).toBe('/home/d')
    expect(absoluteCwd('~/a', '/home/d')).toBe('/home/d/a')
    expect(absoluteCwd('/srv', '/home/d')).toBe('/srv')
  })

  it('refuses what is not a path', () => {
    expect(absoluteCwd('~other/a', '/home/d')).toBeNull()
    expect(absoluteCwd('a/b', '/home/d')).toBeNull()
  })
})

describe('lastFolder', () => {
  it('keeps the folder that tells tabs apart', () => {
    expect(lastFolder('~/projects')).toBe('projects')
    expect(lastFolder('/var/log/nginx/')).toBe('nginx')
    expect(lastFolder('~')).toBe('~')
    expect(lastFolder('/')).toBe('/')
  })
})

describe('tabCwd', () => {
  it('takes OSC 7 first, then the title, then where the tab opened', () => {
    expect(tabCwd({ cwd: '/srv/app', title: 'root@web: ~', osc7: true })).toBe('/srv/app')
    expect(tabCwd({ cwd: '~', title: 'root@web: /prod/server/api' })).toBe('/prod/server/api')
    expect(tabCwd({ cwd: '/var/log', title: 'vim app.conf' })).toBe('/var/log')
    expect(tabCwd({ cwd: '~', title: '' })).toBe('~')
  })
})

describe('fitPath', () => {
  const upTo = (n: number) => (s: string) => s.length <= n
  it('shows the whole path when it fits', () => {
    expect(fitPath('/prod/server/api/app', upTo(40))).toBe('/prod/server/api/app')
    expect(fitPath('~/projects/api', upTo(40))).toBe('~/projects/api')
  })
  it('drops folders from the front as room shrinks', () => {
    expect(fitPath('/prod/server/api/app', upTo(16))).toBe('…/server/api/app')
    expect(fitPath('/prod/server/api/app', upTo(10))).toBe('…/api/app')
  })
  it('keeps at least the last folder, even when it does not fit', () => {
    expect(fitPath('/prod/server/api/app', upTo(5))).toBe('app')
    expect(fitPath('/prod/server/a-very-long-folder-name', upTo(5))).toBe('a-very-long-folder-name')
    expect(fitPath('~', upTo(0))).toBe('~')
    expect(fitPath('/', upTo(0))).toBe('/')
  })
})

describe('ranIn', () => {
  it('shows the run folder over the title the shell set at its last prompt', () => {
    const tab: { cwd: string; title?: string; osc7?: boolean } = {
      cwd: '/root',
      title: 'root@vps: /root',
    }
    ranIn(tab, '/root/projects/app')
    expect(tabCwd(tab)).toBe('/root/projects/app')
  })

  it('keeps an OSC 7 shell on OSC 7', () => {
    const tab = { cwd: '/root', title: 'vim', osc7: true }
    ranIn(tab, '/srv/app')
    expect(tabCwd(tab)).toBe('/srv/app')
    expect(tab.title).toBe('vim')
  })
})
