// What the menu bar holds, built from the current state each time it is read.
import { availableOn, dockApps, getApp } from '../../apps/registry'
import { copyText } from '../api/clipboard'
import { diagSupportInfo } from '../api/diag'
import { sudoForget } from '../api/sudo'
import { hasRuntime } from '../api/runtime'
import { t } from '../i18n'
import { notifications } from '../stores/notifications.svelte'
import { appLock } from '../stores/lock.svelte'
import { servers } from '../stores/servers.svelte'
import { settings } from '../stores/settings.svelte'
import { ui } from '../stores/ui.svelte'
import { updates } from '../stores/updates.svelte'
import { addWidget } from '../widgets/actions'
import { WIDGET_KINDS } from '../widgets/kinds'
import { widgetAvailable, widgetDefs } from '../widgets/registry'
import {
  openAudit,
  openServers,
  openTerminalAt,
  openTransfers,
  seedNewWindow,
} from '../wm/intents.svelte'
import { wm } from '../wm/windowManager.svelte'
import { appMenus, type Menu, type MenuEntry } from './menus.svelte'

/**
 * Steps the window switcher; Desktop sets it (lib/wm/switchWindow.ts). Not
 * imported here: lazy apps reach this module, and the switcher's icons would
 * move first-screen code into a chunk of its own.
 */
export const windowSwitch = { step: (_step: 1 | -1): void => {} }

/** Copies the version, platform and recent log, for a support message. */
async function copySupport() {
  const info = await diagSupportInfo()
  const ok = await copyText(
    `Davish ${info.version} (${info.os})\n${t.diag.copyLog} (${info.logPath}):\n${info.logTail}`,
  )
  notifications.add({
    id: 'support-copied',
    level: 'info',
    title: ok ? t.diag.supportCopied : t.diag.supportFailed,
    body: ok ? t.diag.supportCopiedBody : '',
    serverID: '',
    at: Date.now(),
  })
}

export function openApp(appId: string) {
  const app = getApp(appId)
  if (app) wm.openOrFocus(app.id, servers.activeId, { title: app.label, size: app.size })
}

/**
 * Opens another window of appId on serverID beside the ones it has (#557),
 * starting where the app's front window is. Does nothing for an app that
 * has one window per server.
 */
export function openNewWindow(appId: string, serverID = servers.activeId) {
  const app = getApp(appId)
  if (!app?.multiWindow) return
  const from = wm.front(app.id, serverID)
  const win = wm.openNew(app.id, serverID, { title: app.label, size: app.size })
  if (win) seedNewWindow(from, win)
}

/**
 * The app menu, for the focused window, then File, View, Go, Window and
 * Help. Each item names the command (lib/keys/commands.ts) whose keys run
 * it, but the windows listed in Window.
 */
export function buildMenus(): Menu[] {
  const m = t.menu
  const server = servers.active
  const id = servers.activeId
  const focused = wm.focused(id)
  const focusedApp = focused && getApp(focused.appId)
  const online = server?.state === 'connected' || server?.state === 'connecting'
  const windows = wm.visible(id)

  const menus: Menu[] = []
  if (focused && focusedApp) {
    const items: MenuEntry[] = [...appMenus.items(focused.id)]
    if (items.length) items.push(null)
    items.push({
      label: m.appHelp(focusedApp.label),
      command: 'global.appHelp',
      run: () => (ui.help = { kind: 'app', appId: focusedApp.id }),
    })
    menus.push({ id: 'app', label: focusedApp.label, bold: true, items })
  }

  menus.push(
    {
      id: 'file',
      label: t.menubar.menus.file,
      items: [
        { label: m.addServer, command: 'global.addServer', run: () => ui.addServer() },
        {
          label: m.importServers,
          command: 'global.importServers',
          run: () => (ui.importDialog = true),
        },
        {
          label: m.exportSetup,
          command: 'global.exportSetup',
          run: () => (ui.portableDialog = 'export'),
        },
        {
          label: m.importSetup,
          command: 'global.importSetup',
          run: () => (ui.portableDialog = 'import'),
        },
        {
          // Asked for in #178: All servers from the keyboard.
          label: t.servers.overview.open,
          command: 'global.allServers',
          disabled: servers.list.length === 0,
          run: () => openServers(servers.activeId || servers.list[0]?.id || ''),
        },
        null,
        server && online
          ? {
              label: m.disconnect(server.name),
              command: 'global.toggleConnection',
              run: () => void servers.disconnect(server.id),
            }
          : {
              label: m.connect(server?.name ?? ''),
              command: 'global.toggleConnection',
              disabled: !server,
              run: () => server && void servers.reconnect(server.id),
            },
        {
          label: t.sudo.forget,
          command: 'global.forgetSudo',
          disabled: !server || !online,
          run: () =>
            server &&
            void sudoForget(server.id).then(() =>
              notifications.add({
                id: `sudo-forgotten-${server.id}`,
                level: 'info',
                title: t.sudo.forgotten,
                body: '',
                serverID: server.id,
                at: Date.now(),
              }),
            ),
        },
        null,
        {
          label: m.newWindow,
          command: 'global.newWindow',
          disabled: !focused || !focusedApp?.multiWindow,
          run: () => focused && openNewWindow(focused.appId, id),
        },
        {
          label: m.newTerminal,
          command: 'global.newTerminal',
          disabled: !server,
          run: () => openTerminalAt(id, undefined),
        },
        {
          label: m.openPath,
          command: 'global.openPath',
          disabled: !server,
          run: () => {
            ui.spotlightSeed = '/'
            ui.spotlight = true
          },
        },
        null,
        {
          label: m.closeWindow,
          command: 'global.closeWindow',
          disabled: !focused,
          run: () => focused && wm.close(focused.id),
        },
        {
          label: m.lock,
          command: 'global.lock',
          disabled: !appLock.state.enabled,
          run: () => appLock.lock(),
        },
      ],
    },
    {
      id: 'view',
      label: t.menubar.menus.view,
      items: [
        {
          label: m.spotlight,
          command: 'global.spotlight',
          run: () => (ui.spotlight = !ui.spotlight),
        },
        {
          label: m.launchpad,
          command: 'global.launchpad',
          run: () => (ui.launchpad = !ui.launchpad),
        },
        {
          label: t.servers.switch.label,
          command: 'global.serverSwitch',
          run: () => (ui.serverSwitch = !ui.serverSwitch),
        },
        null,
        {
          label: m.refresh,
          command: 'global.refresh',
          disabled: !focused || !appMenus.refresh(focused.id),
          run: () => focused && appMenus.refresh(focused.id)?.(),
        },
        null,
        { label: m.audit, command: 'global.audit', run: () => openAudit(id) },
        { label: m.transfers, command: 'global.transfers', run: () => openTransfers(id) },
        null,
        {
          label: ui.widgetEdit ? t.widgets.done : t.widgets.edit,
          command: 'global.editWidgets',
          disabled: !server || !settings.knobs.widgets,
          run: () => (ui.widgetEdit = !ui.widgetEdit),
        },
        ...WIDGET_KINDS.filter((kind) =>
          widgetAvailable(kind, servers.platformOf(id), servers.protocolOf(id), servers.kindOf(id)),
        ).map((kind) => ({
          label: t.widgets.add(widgetDefs[kind].label()),
          command: `global.addWidget.${kind}`,
          disabled: !server || !settings.knobs.widgets,
          run: () => addWidget(id, kind),
        })),
      ],
    },
    {
      id: 'go',
      label: t.menubar.menus.go,
      items: [
        // Settings closes the menu on its own line, with ⌘,.
        ...availableOn(dockApps, servers.platformOf(id), servers.protocolOf(id), servers.kindOf(id))
          .filter((a) => a.id !== 'settings')
          .map((a) => ({
            label: a.label,
            command: `go.${a.id}`,
            disabled: !server,
            checked: focused?.appId === a.id,
            run: () => openApp(a.id),
          })),
        null,
        { label: t.apps.settings, command: 'global.settings', run: () => openApp('settings') },
      ],
    },
    {
      id: 'window',
      label: t.menubar.menus.window,
      items: [
        {
          label: m.minimize,
          command: 'global.minimize',
          disabled: !focused,
          run: () => focused && wm.minimize(focused.id),
        },
        {
          label: m.zoom,
          command: 'global.zoom',
          disabled: !focused,
          run: () => focused && wm.toggleMaximize(focused.id),
        },
        {
          label: m.snapLeft,
          command: 'global.snapLeft',
          disabled: !focused,
          run: () => focused && wm.snap(focused.id, 'left'),
        },
        {
          label: m.snapRight,
          command: 'global.snapRight',
          disabled: !focused,
          run: () => focused && wm.snap(focused.id, 'right'),
        },
        null,
        {
          label: m.nextWindow,
          command: 'global.nextWindow',
          disabled: windows.length < 2,
          run: () => windowSwitch.step(1),
        },
        {
          label: m.previousWindow,
          command: 'global.previousWindow',
          disabled: windows.length < 2,
          run: () => windowSwitch.step(-1),
        },
        null,
        {
          label: m.bringAll,
          command: 'global.bringAllToFront',
          disabled: windows.length === 0,
          run: () => [...windows].sort((a, b) => a.z - b.z).forEach((w) => wm.focus(w.id)),
        },
        {
          label: m.closeAll,
          command: 'global.closeAllWindows',
          disabled: windows.length === 0,
          run: () => windows.forEach((w) => wm.close(w.id)),
        },
        null,
        ...(windows.length
          ? windows.map((w) => ({
              label: w.title,
              checked: w.id === focused?.id,
              run: () => wm.focus(w.id),
            }))
          : [{ label: m.noWindows, disabled: true, run: () => {} }]),
      ],
    },
    {
      id: 'help',
      label: t.menubar.menus.help,
      items: [
        { label: m.tour, command: 'global.tour', run: () => (ui.tour = true) },
        {
          label: m.shortcuts,
          command: 'global.shortcuts',
          run: () => (ui.help = { kind: 'shortcuts' }),
        },
        null,
        ...(__SELF_UPDATE__
          ? [
              {
                label: t.update.check,
                command: 'global.checkUpdates',
                run: () => void updates.check(true),
              },
            ]
          : []),
        {
          label: t.diag.help,
          command: 'global.copySupport',
          disabled: !hasRuntime,
          run: () => void copySupport(),
        },
        { label: m.about, command: 'global.about', run: () => (ui.help = { kind: 'about' }) },
        {
          label: m.changelog,
          command: 'global.changelog',
          run: () => (ui.help = { kind: 'about' }),
        },
      ],
    },
  )
  return menus
}
