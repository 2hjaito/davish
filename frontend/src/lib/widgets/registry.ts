// The widgets Davish can show (ADR 0026). A kind is listed here and in
// kinds.ts; its component loads on first use, as an app's does, so none of
// them weighs on the first screen.
import type { Component } from 'svelte'

import { getApp, isAvailable } from '../../apps/registry'
import type { AppId } from '../../apps/types'
import type { Platform, ServerKind, ServerProtocol } from '../api/servers'
import { t } from '../i18n'
import type { WidgetKind } from './kinds'
import type { WidgetSize } from './layout'

export interface WidgetProps {
  serverID: string
  size: WidgetSize
  /**
   * The height actually drawn, in rows (1.5 is one and a half): what the
   * content fits itself to, instead of guessing from the size (#677).
   */
  rows?: number
}

export interface WidgetDef {
  /**
   * Whether the widget's content grows with the height it is drawn at. Only
   * these offer the −/+ buttons: a widget that cannot fill a taller card would
   * just grow empty space (#677).
   */
  fillsHeight?: boolean
  label: () => string
  sizes: readonly WidgetSize[]
  /** The app a click on the widget opens. */
  opens?: AppId
  load: () => Promise<{ default: Component<WidgetProps> }>
}

export const widgetDefs: Record<WidgetKind, WidgetDef> = {
  monitor: {
    label: () => t.apps.monitor,
    sizes: ['S', 'M'],
    opens: 'monitor',
    load: () => import('./MonitorWidget.svelte'),
  },
  docker: {
    label: () => t.apps.docker,
    sizes: ['S', 'M', 'L'],
    fillsHeight: true,
    opens: 'docker',
    load: () => import('./DockerWidget.svelte'),
  },
  services: {
    label: () => t.apps.services,
    sizes: ['S', 'M'],
    opens: 'services',
    load: () => import('./ServicesWidget.svelte'),
  },
  disk: {
    label: () => t.apps.disk,
    sizes: ['S', 'M', 'L'],
    fillsHeight: true,
    opens: 'disk',
    load: () => import('./DiskWidget.svelte'),
  },
  memory: {
    label: () => t.menubar.ram,
    sizes: ['S', 'M'],
    opens: 'monitor',
    load: () => import('./MemoryWidget.svelte'),
  },
  // Every server, not only this one: a click switches to it, so it opens no app.
  servers: {
    label: () => t.dock.servers,
    sizes: ['S', 'M'],
    load: () => import('./ServersWidget.svelte'),
  },
}

/** Does this kind of widget work on a server running os: the app it opens does. */
export function widgetAvailable(
  kind: WidgetKind,
  os: Platform | undefined,
  protocol?: ServerProtocol,
  serverKind: ServerKind = 'ssh',
): boolean {
  const opens = widgetDefs[kind].opens
  return opens ? isAvailable(getApp(opens), os, protocol, serverKind) : true
}
