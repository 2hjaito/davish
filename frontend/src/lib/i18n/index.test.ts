import { beforeEach, describe, expect, it, vi } from 'vitest'

import { MASCOTS } from '../mascot/mood'

let stored: unknown = null
const saves: [string, unknown][] = []
const relaunch = vi.fn<() => Promise<void>>()

vi.mock('../api/runtime', () => ({ hasRuntime: true }))
vi.mock('../api/update', () => ({ relaunch: () => relaunch() }))
vi.mock('../stores/persist', () => ({
  load: (_key: string, fallback: unknown) => stored ?? fallback,
  save: (key: string, value: unknown) => saves.push([key, value]),
  flushPersist: () => Promise.resolve(),
}))

const reload = vi.fn()
const replace = vi.fn()

function system(language: string, search = '') {
  vi.stubGlobal('navigator', { language, userAgent: '' })
  vi.stubGlobal('location', { search, href: `app://davish/${search}`, reload, replace })
}

async function fresh() {
  vi.resetModules()
  return import('.')
}

describe('i18n', () => {
  beforeEach(() => {
    stored = null
    saves.length = 0
    relaunch.mockReset()
    reload.mockReset()
    replace.mockReset()
    system('vi-VN')
  })

  it('follows the system language until one is chosen', async () => {
    const { savedLang } = await fresh()
    expect(savedLang()).toBe('vi')
    system('en-GB')
    expect(savedLang()).toBe('en')
    system('it-IT')
    expect(savedLang()).toBe('en')
    system('zh-CN')
    expect(savedLang()).toBe('zh')
    system('zh-TW')
    expect(savedLang()).toBe('zh')
    system('es-ES')
    expect(savedLang()).toBe('es')
    system('es-MX')
    expect(savedLang()).toBe('es')
    system('de-DE')
    expect(savedLang()).toBe('de')
    system('de-AT')
    expect(savedLang()).toBe('de')
    system('ko-KR')
    expect(savedLang()).toBe('ko')
    system('fr-FR')
    expect(savedLang()).toBe('fr')
    system('fr-CA')
    expect(savedLang()).toBe('fr')
    system('fr-BE')
    expect(savedLang()).toBe('fr')
    system('ar-SA')
    expect(savedLang()).toBe('ar')
    system('ar-EG')
    expect(savedLang()).toBe('ar')
    system('pt-BR')
    expect(savedLang()).toBe('pt')
    system('pt-PT')
    expect(savedLang()).toBe('pt')
  })

  it('prefers the saved choice, and the URL over both', async () => {
    const { savedLang } = await fresh()
    stored = 'en'
    expect(savedLang()).toBe('en')
    system('en-US', '?demo&lang=ar')
    expect(savedLang()).toBe('ar')
    stored = 'klingon'
    system('vi-VN')
    expect(savedLang()).toBe('vi')
  })

  it('loads the strings and locale of a language', async () => {
    const i18n = await fresh()
    await i18n.loadLang('en')
    expect(i18n.lang).toBe('en')
    expect(i18n.locale).toBe('en-US')
    expect(i18n.t.apps.settings).toBe('Settings')
    await i18n.loadLang('vi')
    expect(i18n.t.apps.settings).toBe('Cài đặt')
    await i18n.loadLang('zh')
    expect(i18n.locale).toBe('zh-CN')
    expect(i18n.t.apps.settings).toBe('设置')
    await i18n.loadLang('es')
    expect(i18n.locale).toBe('es-ES')
    expect(i18n.t.apps.settings).toBe('Ajustes')
    await i18n.loadLang('de')
    expect(i18n.locale).toBe('de-DE')
    expect(i18n.t.apps.settings).toBe('Einstellungen')
    await i18n.loadLang('ko')
    expect(i18n.locale).toBe('ko-KR')
    expect(i18n.t.apps.settings).toBe('설정')
    await i18n.loadLang('fr')
    expect(i18n.locale).toBe('fr-FR')
    expect(i18n.t.apps.settings).toBe('Réglages')
    await i18n.loadLang('ar')
    expect(i18n.lang).toBe('ar')
    expect(i18n.locale).toBe('ar')
    expect(i18n.t.apps.settings).toBe('الإعدادات')
    expect(i18n.t.menu.importServers).toContain('~/.ssh/config')
    expect(i18n.t.serverDialog.confirmDelete('demo-vps')).toContain('demo-vps')
    expect(i18n.t.cron.dayNames).toHaveLength(7)
    expect(i18n.t.docker.ago(2, 'day', false)).toBe('قبل يومين')
    await i18n.loadLang('pt')
    expect(i18n.locale).toBe('pt-BR')
    expect(i18n.t.apps.settings).toBe('Configurações')
  })

  it('uses local mascot names before English in the picker and Settings search', async () => {
    const i18n = await fresh()
    const { mascotName, searchPanes } = await import('../../apps/settings/panes')
    await i18n.loadLang('en')
    const english = i18n.t.settings.mascotNames
    expect(english).toMatchObject({
      caine: 'Caine',
      gecko: 'Gecko',
      tldragon: 'TL Dragon',
      fox: 'Fox',
      sdog: 'Dog',
    })
    await i18n.loadLang('vi')
    expect(i18n.t.settings.mascotNames).toMatchObject({
      caine: 'Caine',
      gecko: 'Tắc kè',
      tldragon: 'Rồng TL',
      fox: 'Cáo',
      sdog: 'Chó',
    })
    for (const lang of i18n.LANGS) {
      await i18n.loadLang(lang)
      const local = i18n.t.settings.mascotNames
      for (const id of MASCOTS) {
        if (lang === 'vi' || lang === 'en') expect(local[id]).toBeTruthy()
        const expected = local[id] ?? english[id]
        expect(mascotName(id)).toBe(expected)
        expect(searchPanes(mascotName(id))).toContain('menubar')
      }
    }
    await i18n.loadLang('zh')
    expect(mascotName('penguin')).toBe('企鹅')
  })

  it('saves the new language and restarts Davish', async () => {
    const i18n = await fresh()
    await i18n.loadLang('vi')
    relaunch.mockResolvedValue()
    await i18n.switchLang('en')
    expect(saves).toEqual([['lang', 'en']])
    expect(relaunch).toHaveBeenCalledOnce()
    expect(reload).not.toHaveBeenCalled()
  })

  it('reloads the page when Davish cannot restart itself', async () => {
    const i18n = await fresh()
    await i18n.loadLang('vi')
    relaunch.mockRejectedValue(new Error('not an app bundle'))
    await i18n.switchLang('en')
    expect(reload).toHaveBeenCalledOnce()
  })

  // App help names a shortcut through its command, so the line follows the
  // keys someone chose. Only macOS's native ⌘C / ⌘V stays written out.
  describe.each([
    ['macOS', 'Macintosh'],
    ['Windows', 'Windows NT 10.0'],
  ])('app help on %s', (_os, userAgent) => {
    it('writes no shortcut by hand and names only known commands', async () => {
      vi.stubGlobal('navigator', { language: 'vi-VN', userAgent })
      const i18n = await fresh()
      const { commandById } = await import('../keys/commands')
      for (const lang of i18n.LANGS) {
        await i18n.loadLang(lang)
        const written: string[] = []
        for (const [app, h] of Object.entries(i18n.t.help.apps)) {
          for (const line of [h.does, ...h.actions, ...h.keys, ...h.runs]) {
            if (typeof line !== 'string') {
              expect(commandById(line.command), `${lang} ${app}: ${line.command}`).toBeDefined()
              continue
            }
            if (/⌘|Ctrl\+/.test(line)) written.push(`${app}: ${line}`)
          }
        }
        expect(written, lang).toEqual(
          userAgent === 'Macintosh' ? [expect.stringMatching(/^terminal: ⌘C \/ ⌘V/)] : [],
        )
      }
    })
  })

  it('does nothing for the current language', async () => {
    const i18n = await fresh()
    await i18n.loadLang('en')
    await i18n.switchLang('en')
    expect(saves).toEqual([])
    expect(relaunch).not.toHaveBeenCalled()
  })
})
