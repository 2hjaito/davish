// Every command a key can be bound to: its fixed id, its name and the keys it
// has until keybindings.json says otherwise. What a command does is handed
// in at run time by whoever can do it.
import type { AppId } from '../../apps/types'
import { t, type Messages } from '../i18n'
import { WIDGET_KINDS, type WidgetKind } from '../widgets/kinds'
import type { OS } from './keys'

/** Global, or the app whose window must be focused. */
export type Group = 'global' | AppId

export interface CommandDef {
  /** What keybindings.json calls it; never changes once shipped. */
  id: string
  group: Group
  label: () => string
  /** Key strings on macOS, and on Windows and Linux. */
  defaults: { mac: string[]; other: string[] }
  /** False: never runs from a text field. Default true. */
  whileTyping?: boolean
  /** 'terminal': acts on the focused terminal view, in any window. Default 'window'. */
  scope?: 'window' | 'terminal'
  /** The OSes that have it; every one when left out. */
  platforms?: OS[]
  /** True: a key without ⌘ runs it inside a terminal too, instead of going to the shell. */
  overTerminal?: boolean
}

type Defaults = CommandDef['defaults']

const none = (): Defaults => ({ mac: [], other: [] })

/** key with ⌘ on macOS and Ctrl elsewhere, as most shortcuts take it. */
const mod = (key: string): Defaults => ({ mac: [`cmd+${key}`], other: [`ctrl+${key}`] })

const cmd = (
  id: string,
  group: Group,
  label: () => string,
  defaults = none(),
  more: Pick<CommandDef, 'whileTyping' | 'scope' | 'platforms' | 'overTerminal'> = {},
): CommandDef => ({ id, group, label, defaults, ...more })

const global = (name: string, label: () => string, defaults?: Defaults) =>
  cmd(`global.${name}`, 'global', label, defaults)

/** A Files command on the selected item: not from a text field, as Files' keys never were. */
const onFile = (name: string, label: () => string, defaults: Defaults) =>
  cmd(`files.${name}`, 'files', label, defaults, { whileTyping: false })

// The dock's apps but Settings, as the Go menu lists them (apps/registry.ts;
// the tests keep the two alike). Not read from there: the registry loads
// every app's definition.
const GO_APPS: readonly AppId[] = [
  'terminal',
  'files',
  'monitor',
  'services',
  'docker',
  'logs',
  'cron',
  'nginx',
  'keys',
  'packages',
  'git',
  'ports',
  'browser',
  'disk',
  'security',
  'editor',
  'servers',
  'snippets',
  'widgets',
]

/** Go menu keys, with Shift. */
const GO_KEYS: Partial<Record<AppId, string>> = {
  terminal: 't',
  files: 'f',
  monitor: 'm',
  services: 's',
  docker: 'd',
  logs: 'l',
  editor: 'e',
  git: 'g',
}

/** As lib/widgets/registry.ts names them, which loads the apps. */
const WIDGET_LABELS: Record<WidgetKind, () => string> = {
  monitor: () => t.apps.monitor,
  docker: () => t.apps.docker,
  services: () => t.apps.services,
  disk: () => t.apps.disk,
  memory: () => t.menubar.ram,
  servers: () => t.dock.servers,
}

// What the container inspector's and the unit inspector's menus offer.
// Removing a container is a row action of the table, not a menu item.
const DOCKER_ACTIONS = [
  'start',
  'stop',
  'restart',
] as const satisfies readonly (keyof Messages['docker']['actions'])[]
const SERVICE_ACTIONS = [
  'start',
  'stop',
  'restart',
] as const satisfies readonly (keyof Messages['services']['actions'])[]

const SERVER_SLOTS = [1, 2, 3, 4, 5, 6, 7, 8, 9]

const OFF_MAC: OS[] = ['windows', 'linux']

export const COMMANDS: readonly CommandDef[] = [
  // File
  global('addServer', () => t.menu.addServer),
  global('importServers', () => t.menu.importServers),
  global('exportSetup', () => t.menu.exportSetup),
  global('importSetup', () => t.menu.importSetup),
  // Not ⌘0: the Windows webview keeps Ctrl+0 for its zoom (#209).
  global('allServers', () => t.servers.overview.open, mod('o')),
  global('toggleConnection', () => t.keyboard.labels.toggleConnection),
  global('forgetSudo', () => t.sudo.forget),
  global('newWindow', () => t.menu.newWindow, mod('n')),
  global('newTerminal', () => t.menu.newTerminal),
  global('openPath', () => t.menu.openPath),
  global('closeWindow', () => t.menu.closeWindow, mod('w')),
  global('lock', () => t.menu.lock, mod('l')),
  // View
  global('spotlight', () => t.menu.spotlight, mod('k')),
  global('launchpad', () => t.menu.launchpad, mod('shift+a')),
  // Next to ⌘O, which opens the whole list, and the way past the nine-server
  // limit of ⌘1…⌘9.
  global('serverSwitch', () => t.servers.switch.label, mod('shift+o')),
  global('refresh', () => t.menu.refresh, mod('r')),
  global('audit', () => t.menu.audit),
  global('transfers', () => t.menu.transfers),
  global('editWidgets', () => t.widgets.edit),
  ...WIDGET_KINDS.map((kind) =>
    global(`addWidget.${kind}`, () => t.widgets.add(WIDGET_LABELS[kind]())),
  ),
  // Go
  ...GO_APPS.map((app) => {
    const key = GO_KEYS[app]
    return cmd(
      `go.${app}`,
      'global',
      () => t.keyboard.labels.go(t.apps[app]),
      key ? mod(`shift+${key}`) : none(),
    )
  }),
  global('settings', () => t.apps.settings, mod(',')),
  // Window
  global('minimize', () => t.menu.minimize, mod('m')),
  global('zoom', () => t.menu.zoom),
  global('snapLeft', () => t.menu.snapLeft),
  global('snapRight', () => t.menu.snapRight),
  global('bringAllToFront', () => t.menu.bringAll),
  // Ctrl, not ⌘, on macOS too: ⌘Tab is the system's. Inside a terminal the
  // shell would only read Ctrl+Tab as Tab, so the switcher takes it there.
  cmd(
    'global.nextWindow',
    'global',
    () => t.menu.nextWindow,
    { mac: ['ctrl+tab'], other: ['ctrl+tab'] },
    { overTerminal: true },
  ),
  cmd(
    'global.previousWindow',
    'global',
    () => t.menu.previousWindow,
    { mac: ['ctrl+shift+tab'], other: ['ctrl+shift+tab'] },
    { overTerminal: true },
  ),
  global('closeAllWindows', () => t.menu.closeAll),
  // Help
  global('tour', () => t.menu.tour),
  global('shortcuts', () => t.menu.shortcuts, mod('/')),
  global('checkUpdates', () => t.update.check),
  global('copySupport', () => t.diag.help),
  global('about', () => t.menu.about),
  global('changelog', () => t.menu.changelog),
  // The app menu's last item, for the focused app.
  global('appHelp', () => t.help.button),
  ...SERVER_SLOTS.map((n) =>
    cmd(`servers.select${n}`, 'global', () => t.keyboard.labels.selectServer(n), mod(`${n}`)),
  ),

  // Off macOS, Ctrl+T stays the shell's inside the terminal.
  cmd('terminal.newTab', 'terminal', () => t.keyboard.labels.newServerTab, {
    mac: ['cmd+t'],
    other: ['ctrl+shift+t'],
  }),
  cmd('terminal.newLocalTab', 'terminal', () => t.terminal.newLocalTab),
  cmd('terminal.closeTab', 'terminal', () => t.terminal.closeTab, mod('shift+w')),
  cmd('terminal.insertSnippet', 'terminal', () => t.snippets.pickMenu, mod('shift+p')),
  cmd('terminal.saveSnippet', 'terminal', () => t.snippets.keepMenu, mod('shift+k')),
  // On macOS the native Edit menu copies and pastes with ⌘C and ⌘V, so
  // there are no such commands there.
  cmd(
    'terminal.copy',
    'terminal',
    () => t.terminal.copy,
    { mac: [], other: ['ctrl+shift+c'] },
    { scope: 'terminal', platforms: OFF_MAC },
  ),
  cmd(
    'terminal.paste',
    'terminal',
    () => t.terminal.paste,
    { mac: [], other: ['ctrl+shift+v'] },
    { scope: 'terminal', platforms: OFF_MAC },
  ),
  cmd('terminal.openInFiles', 'terminal', () => t.terminal.openInFiles),

  cmd('files.newFile', 'files', () => t.files.newFile),
  cmd('files.newFolder', 'files', () => t.files.newFolder, mod('shift+n')),
  // New and close as the Terminal's tabs (with Shift, so Cmd+T stays "open
  // Terminal here"); moving between them as browsers do, since Shift+] is
  // ] to the key reader and Ctrl+Tab is the window switcher.
  cmd('files.newTab', 'files', () => t.files.tabs.new, mod('shift+t')),
  cmd('files.closeTab', 'files', () => t.files.tabs.close, mod('shift+w')),
  cmd('files.nextTab', 'files', () => t.files.tabs.next, {
    mac: ['cmd+alt+right'],
    other: ['ctrl+pagedown'],
  }),
  cmd('files.prevTab', 'files', () => t.files.tabs.previous, {
    mac: ['cmd+alt+left'],
    other: ['ctrl+pageup'],
  }),
  cmd('files.back', 'files', () => t.files.back, mod('[')),
  cmd('files.forward', 'files', () => t.files.forward, mod(']')),
  cmd('files.up', 'files', () => t.files.up, mod('up')),
  cmd('files.search', 'files', () => t.files.searchLabel, mod('f')),
  cmd('files.upload', 'files', () => t.files.upload, mod('u')),
  cmd('files.uploadFolder', 'files', () => t.files.uploadFolder, mod('shift+u')),
  cmd('files.download', 'files', () => t.files.download, mod('d')),
  cmd('files.transfers', 'files', () => t.transfers.open, mod('alt+l')),
  cmd('files.details', 'files', () => t.files.details.toggle, mod('i')),
  // What acts on the selected file never runs from the search box.
  onFile('copyToServer', () => t.keyboard.labels.copyToServer, mod('alt+s')),
  onFile('rename', () => t.files.actions.rename, { mac: ['f2'], other: ['f2'] }),
  onFile('delete', () => t.files.actions.delete, {
    mac: ['cmd+backspace', 'delete'],
    other: ['ctrl+backspace', 'delete'],
  }),
  onFile('copyPath', () => t.files.actions.copyPath, mod('alt+c')),
  onFile('compress', () => t.files.actions.compress, mod('alt+z')),
  onFile('addToDesktop', () => t.files.actions.desktop, mod('alt+p')),
  onFile('openTerminal', () => t.files.actions.terminal, mod('t')),

  cmd('editor.save', 'editor', () => t.editor.save, mod('s')),
  cmd('editor.find', 'editor', () => t.editor.phrases.Find, mod('f')),

  cmd('docker.back', 'docker', () => t.docker.table.back),
  ...DOCKER_ACTIONS.map((a) => cmd(`docker.${a}`, 'docker', () => t.docker.actions[a])),

  ...SERVICE_ACTIONS.map((a) => cmd(`services.${a}`, 'services', () => t.services.actions[a])),

  cmd('git.addFolder', 'git', () => t.git.addFolder),
  cmd('git.clone', 'git', () => t.git.clone.title.clone),
  cmd('git.init', 'git', () => t.git.clone.title.init),
  cmd('git.setRemote', 'git', () => t.git.clone.title.remote),
  cmd('git.fetch', 'git', () => t.git.fetch),
  cmd('git.pull', 'git', () => t.git.pull),

  cmd('browser.back', 'browser', () => t.browser.back),
  cmd('browser.forward', 'browser', () => t.browser.forward),

  cmd('disk.scan', 'disk', () => t.disk.scan),
]

const BY_ID = new Map(COMMANDS.map((c) => [c.id, c]))

export function commandById(id: string): CommandDef | undefined {
  return BY_ID.get(id)
}

/** True when os has c: Settings lists it and keybindings.json may name it. */
export function availableOn(c: CommandDef, os: OS): boolean {
  return !c.platforms || c.platforms.includes(os)
}

/** c's default keys on os: macOS has its own, Windows and Linux share theirs. */
export function defaultsFor(c: CommandDef, os: OS): string[] {
  return os === 'mac' ? c.defaults.mac : c.defaults.other
}
