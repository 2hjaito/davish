import { allMascots } from '../mascot/mood'
import { STAT_IDS } from '../shell/statIds'
import { describe, expect, it, vi } from 'vitest'

import {
  clampDim,
  clampDetailsWidth,
  DETAILS_WIDTH,
  WALLPAPER_DIM,
  clampFontSize,
  cleanFontName,
  clampCursor,
  clampDrag,
  WINDOW_DRAGS,
  clampEditorFontSize,
  clampIndent,
  clampScheme,
  clampScrollback,
  defaultStartup,
  resolveTheme,
  settings,
  EDITOR_FONT,
  EDITOR_INDENTS,
  TERMINAL_CURSORS,
  TERMINAL_FONT,
  TERMINAL_SCHEMES,
  TERMINAL_SCROLLBACK,
  MONO_FAMILIES,
  WALLPAPER_ACCENTS,
} from './settings.svelte'

describe('clampFontSize', () => {
  it.each([
    [12.5, 12.5],
    [14, 14],
    [13.2, 13],
    [13.3, 13.5],
    [4, TERMINAL_FONT.min],
    [99, TERMINAL_FONT.max],
    [Number.NaN, TERMINAL_FONT.default],
  ])('clampFontSize(%d) = %d', (size, want) => {
    expect(clampFontSize(size)).toBe(want)
  })

  it('falls back to the default for a non-number from storage', () => {
    expect(clampFontSize('big' as unknown as number)).toBe(TERMINAL_FONT.default)
  })
})

describe('resolveTheme', () => {
  it.each([
    ['system', false, 'light'],
    ['system', true, 'dark'],
    ['light', true, 'light'],
    ['dark', false, 'dark'],
  ] as const)('resolveTheme(%s, systemDark=%s) = %s', (theme, systemDark, want) => {
    expect(resolveTheme(theme, systemDark)).toBe(want)
  })
})

describe('wallpaperAccent', () => {
  it('keeps any #rrggbb color, lowercased', () => {
    settings.set('wallpaperAccent', '#12AB9F')
    expect(settings.wallpaperAccent).toBe('#12ab9f')
  })

  it('falls back to the first swatch for anything else', () => {
    for (const bad of ['red', '#fff', 'url(x)', '']) {
      settings.set('wallpaperAccent', bad)
      expect(settings.wallpaperAccent).toBe(WALLPAPER_ACCENTS[0])
    }
  })
})

describe('clampScrollback', () => {
  it.each([...TERMINAL_SCROLLBACK])('keeps the choice %d', (n) => {
    expect(clampScrollback(n)).toBe(n)
  })

  it.each([0, 12, 999999, -1, Number.NaN, '5000', null, undefined])(
    'falls back to 5000 for %s',
    (junk) => {
      expect(clampScrollback(junk)).toBe(5000)
    },
  )
})

describe('terminalOpaque', () => {
  it('is off by default, and on with the setting', () => {
    settings.usePreset('beautiful')
    settings.set('terminalGpu', false)
    settings.set('terminalSolid', false)
    expect(settings.terminalOpaque).toBe(false)
    settings.set('terminalSolid', true)
    expect(settings.terminalOpaque).toBe(true)
  })

  it('follows GPU drawing and the solid fills of the performance setting', () => {
    settings.usePreset('beautiful')
    settings.set('terminalSolid', false)
    settings.set('terminalGpu', true)
    expect(settings.terminalOpaque).toBe(true)
    settings.set('terminalGpu', false)
    settings.usePreset('light')
    expect(settings.terminalOpaque).toBe(true)
    settings.usePreset('beautiful')
    expect(settings.terminalOpaque).toBe(false)
  })
})

describe('terminalOptionMeta', () => {
  // ⌥ types |, ~, { and more on many layouts (French ⌥⇧L is |): as Meta it
  // sends Escape sequences instead, and none of them can be typed (#570).
  it('leaves ⌥ to the keyboard layout until turned on', () => {
    expect(settings.terminalOptionMeta).toBe(false)
    settings.set('terminalOptionMeta', true)
    expect(settings.terminalOptionMeta).toBe(true)
    settings.set('terminalOptionMeta', false)
    expect(settings.terminalOptionMeta).toBe(false)
  })
})

describe('clampScheme', () => {
  it.each([...TERMINAL_SCHEMES])('keeps %s', (id) => {
    expect(clampScheme(id)).toBe(id)
  })

  it.each(['neon', '', 3, null, undefined])('falls back to davish for %s', (junk) => {
    expect(clampScheme(junk)).toBe('davish')
  })

  it('makes the terminal solid for a scheme with its own background', () => {
    settings.usePreset('beautiful')
    settings.set('terminalGpu', false)
    settings.set('terminalSolid', false)
    settings.set('terminalScheme', 'davish')
    expect(settings.terminalOpaque).toBe(false)
    settings.set('terminalScheme', 'dracula')
    expect(settings.terminalOpaque).toBe(true)
    settings.set('terminalScheme', 'davish')
  })
})

describe('clampCursor', () => {
  it.each([...TERMINAL_CURSORS])('keeps %s', (shape) => {
    expect(clampCursor(shape)).toBe(shape)
  })

  it.each(['line', '', 1, null, undefined])('falls back to bar for %s', (junk) => {
    expect(clampCursor(junk)).toBe('bar')
  })
})

describe('cleanFontName', () => {
  it.each([
    ['Fira Code', 'Fira Code'],
    ['  MesloLGS   NF ', 'MesloLGS NF'],
    ['Hack Nerd Font Mono', 'Hack Nerd Font Mono'],
    ['Iosevka-Term_1.0', 'Iosevka-Term_1.0'],
    ['Cascadia Código', 'Cascadia Código'],
    ["Fira'; color: red; --x: '", 'Fira color red --x'],
    ['"a", b, monospace', 'a b monospace'],
    ['a{}()<>\\/', 'a'],
    ['', ''],
    ['   ', ''],
  ])('cleanFontName(%j) = %j', (typed, want) => {
    expect(cleanFontName(typed)).toBe(want)
  })

  it('keeps at most 60 characters, and ignores what is not text', () => {
    expect(cleanFontName('x'.repeat(100))).toHaveLength(60)
    expect(cleanFontName(42)).toBe('')
    expect(cleanFontName(undefined)).toBe('')
  })
})

describe('monospace font families', () => {
  it('keeps the Terminal font as a Terminal-only override', () => {
    settings.set('terminalFont', '')
    settings.set('systemMonoFont', '')
    const fallback = settings.monoFamily
    expect(settings.terminalFontFamily).toBe(fallback)
    settings.set('terminalFont', 'Fira Code')
    expect(settings.monoFamily).toBe(fallback)
    expect(settings.terminalFontFamily).toBe(`'Fira Code', ${fallback}`)
    settings.set('terminalFont', '')
  })

  it('uses the selected system font globally only with the System choice', () => {
    settings.set('systemMonoFont', 'Hack Nerd Font Mono')
    settings.set('monoFont', 'jetbrains')
    const bundled = settings.monoFamily
    expect(settings.monoFamily).toBe(bundled)
    settings.set('monoFont', 'system')
    expect(settings.monoFamily).toBe(`'Hack Nerd Font Mono', ${MONO_FAMILIES.system}`)
    settings.set('monoFont', 'jetbrains')
    settings.set('systemMonoFont', '')
  })
})

describe('editor settings', () => {
  it.each([
    [12.5, 12.5],
    [13.2, 13],
    [3, EDITOR_FONT.min],
    [99, EDITOR_FONT.max],
    [Number.NaN, EDITOR_FONT.default],
    ['big', EDITOR_FONT.default],
    [undefined, EDITOR_FONT.default],
  ])('clampEditorFontSize(%j) = %d', (size, want) => {
    expect(clampEditorFontSize(size)).toBe(want)
  })

  it.each([...EDITOR_INDENTS])('keeps the indent %s', (i) => {
    expect(clampIndent(i)).toBe(i)
  })

  it.each(['8', 'spaces', 2, null, undefined])('falls back to 2 spaces for %j', (junk) => {
    expect(clampIndent(junk)).toBe('2')
  })

  it('starts as the editor always was', () => {
    expect(settings.editorWrap).toBe(false)
    expect(settings.editorLineNumbers).toBe(true)
    expect(settings.editorWhitespace).toBe(false)
    expect(settings.editorIndent).toBe('2')
    expect(settings.editorFontSize).toBe(12.5)
  })

  it('shows hidden files in Files until told not to', () => {
    expect(settings.filesShowHidden).toBe(true)
    settings.set('filesShowHidden', false)
    expect(settings.filesShowHidden).toBe(false)
    settings.set('filesShowHidden', true)
  })

  it('measures folders in Files only once told to', () => {
    expect(settings.filesFolderSizes).toBe(false)
    settings.set('filesFolderSizes', true)
    expect(settings.filesFolderSizes).toBe(true)
    settings.set('filesFolderSizes', false)
  })
})

describe('the widgets knob in settings', () => {
  it('follows the preset and can be set on its own', () => {
    settings.usePreset('beautiful')
    expect(settings.knobs.widgets).toBe(true)
    settings.usePreset('light')
    expect(settings.knobs.widgets).toBe(false)
    settings.setKnob('widgets', true)
    expect(settings.knobs.widgets).toBe(true)
    expect(settings.perfPreset).toBe('custom')
    settings.usePreset('beautiful')
  })
})

describe('the wallpaper picture in settings', () => {
  it('follows the preset: shown in Beautiful, hidden in Light, and can be set on its own', () => {
    settings.usePreset('beautiful')
    expect(settings.knobs.wallpaperImage).toBe(true)
    settings.usePreset('light')
    expect(settings.knobs.wallpaperImage).toBe(false)
    settings.setKnob('wallpaperImage', true)
    expect(settings.knobs.wallpaperImage).toBe(true)
    expect(settings.perfPreset).toBe('custom')
    settings.usePreset('beautiful')
  })

  it('keeps the dim level in range and treats junk as none', () => {
    settings.set('wallpaperDim', 40)
    expect(settings.wallpaperDim).toBe(40)
    settings.set('wallpaperDim', 500)
    expect(settings.wallpaperDim).toBe(WALLPAPER_DIM.max)
    settings.set('wallpaperDim', -5)
    expect(settings.wallpaperDim).toBe(0)
    expect(clampDim('x')).toBe(0)
    expect(clampDim(Number.NaN)).toBe(0)
    settings.set('wallpaperDim', 0)
  })
})

describe('clampDrag', () => {
  it.each([...WINDOW_DRAGS])('keeps %s', (mode) => {
    expect(clampDrag(mode)).toBe(mode)
  })

  it.each(['fast', '', 0, null, undefined])('falls back to live for %s', (junk) => {
    expect(clampDrag(junk)).toBe('live')
  })

  it('is live by default, so nothing changes until someone picks another', () => {
    expect(settings.windowDrag).toBe('live')
  })

  it('fills the outline by default; only an explicit false draws the border alone', () => {
    expect(settings.outlineFill).toBe(true)
  })
})

describe('startup view', () => {
  it('opens All servers on a new install and keeps the last server for people who have some', () => {
    expect(defaultStartup(false)).toBe('all')
    expect(defaultStartup(true)).toBe('last')
  })

  it('settles once: the first launch decides, later launches keep it', () => {
    expect(settings.startup).toBeNull()
    expect(settings.settleStartup(true)).toBe('last')
    expect(settings.settleStartup(false)).toBe('last')
    settings.set('startup', 'none')
    expect(settings.settleStartup(false)).toBe('none')
    expect(settings.startup).toBe('none')
  })
})

describe('sudoPrompt', () => {
  it('asks for sudo passwords unless turned off, as before the switch (#284)', () => {
    expect(settings.sudoPrompt).toBe(true)
    // Settings saved before the switch have no such field.
    settings.set('sudoPrompt', undefined as unknown as boolean)
    expect(settings.sudoPrompt).toBe(true)
    settings.set('sudoPrompt', false)
    expect(settings.sudoPrompt).toBe(false)
    settings.set('sudoPrompt', true)
    expect(settings.sudoPrompt).toBe(true)
  })
})

describe('menubarMascots', () => {
  const reset = () => settings.setAllMascots('cat')

  it('is the cat for every reading until another is chosen', () => {
    try {
      expect(settings.menubarMascots).toEqual(allMascots('cat'))
    } finally {
      reset()
    }
  })

  it('sets one reading without touching the others, and off keeps its ring', () => {
    try {
      settings.setMascot('mem', 'owl')
      settings.setMascot('gpu', 'off')
      expect(settings.menubarMascots).toEqual({ ...allMascots('cat'), mem: 'owl', gpu: 'off' })
    } finally {
      reset()
    }
  })

  it('restores a mix of new, existing and disabled mascots from storage', async () => {
    const storage = new Map<string, string>()
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => storage.set(key, value),
    })
    try {
      settings.setMascot('cpu', 'chick')
      settings.setMascot('mem', 'gecko')
      settings.setMascot('disk', 'sdog')
      settings.setMascot('net', 'tldragon')
      settings.setMascot('load', 'owl')
      settings.setMascot('io', 'fox')
      settings.setMascot('gpu', 'off')
      settings.set('menubarOrder', ['uptime', ...STAT_IDS.filter((id) => id !== 'uptime')])
      await settings.reload()
      expect(settings.menubarOrder).toEqual(['uptime', ...STAT_IDS.slice(0, -1)])
      expect(settings.menubarMascots).toEqual({
        ...allMascots('cat'),
        cpu: 'chick',
        mem: 'gecko',
        disk: 'sdog',
        net: 'tldragon',
        load: 'owl',
        io: 'fox',
        gpu: 'off',
      })
    } finally {
      settings.set('menubarOrder', [...STAT_IDS])
      reset()
      vi.unstubAllGlobals()
    }
  })

  it.each(['gecko2', 'caine'])('resets only the reading with saved ID %s', async (id) => {
    const saved = { ...allMascots('fox'), cpu: id, mem: 'gecko', gpu: 'off' }
    vi.stubGlobal('localStorage', {
      getItem: (key: string) =>
        key === 'davish:settings' ? JSON.stringify({ menubarMascots: saved }) : null,
    })
    try {
      await settings.reload()
      expect(settings.menubarMascots).toEqual({ ...saved, cpu: 'cat' })
    } finally {
      vi.unstubAllGlobals()
      await settings.reload()
    }
  })

  it('sets them all at once', () => {
    try {
      settings.setAllMascots('frog')
      expect(settings.menubarMascots).toEqual(allMascots('frog'))
    } finally {
      reset()
    }
  })

  it('falls back to the cat for a name from another version or a missing reading', () => {
    try {
      settings.set('menubarMascots', { cpu: 'dragon', mem: 'owl' } as never)
      expect(settings.menubarMascots).toEqual({ ...allMascots('cat'), mem: 'owl' })
    } finally {
      reset()
    }
  })
})

describe('menubarOrder', () => {
  const reset = () => settings.set('menubarOrder', [...STAT_IDS])

  it('is the bar order until the user moves a reading', () => {
    expect(settings.menubarOrder).toEqual([...STAT_IDS])
  })

  it('keeps a saved order and puts readings it lacks at the end', () => {
    try {
      settings.set('menubarOrder', ['net', 'cpu'] as never)
      expect(settings.menubarOrder).toEqual([
        'net',
        'cpu',
        ...STAT_IDS.filter((id) => id !== 'net' && id !== 'cpu'),
      ])
    } finally {
      reset()
    }
  })

  it('drops ids from other versions and repeats', () => {
    try {
      settings.set('menubarOrder', ['mem', 'dragon', 'mem', 'cpu'] as never)
      expect(settings.menubarOrder.slice(0, 2)).toEqual(['mem', 'cpu'])
      expect(settings.menubarOrder).toHaveLength(STAT_IDS.length)
    } finally {
      reset()
    }
  })
})

describe('filesDetailsWidth', () => {
  it('stays within what the pane can be dragged to', () => {
    expect(clampDetailsWidth(undefined)).toBe(DETAILS_WIDTH.default)
    expect(clampDetailsWidth('300')).toBe(DETAILS_WIDTH.default)
    expect(clampDetailsWidth(50)).toBe(DETAILS_WIDTH.min)
    expect(clampDetailsWidth(9999)).toBe(DETAILS_WIDTH.max)
    expect(clampDetailsWidth(300.4)).toBe(300)
  })
})
