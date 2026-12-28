// What a widget shows before its first reading (#668): "waiting" only while
// a reading may still come. A server that failed to connect says so, with
// its error code, and one not connected says that, instead of waiting for
// a reading that will never come.
import type { ConnState } from '../api/servers'
import { t } from '../i18n'

export function waitingText(s: { state?: ConnState; error?: string } | undefined): string {
  switch (s?.state) {
    case 'failed':
      return t.widgets.failedConn(s.error ?? '')
    case 'connecting':
    case 'reconnecting':
      return t.widgets.connecting
    case 'disconnected':
      return t.widgets.notConnected
    default:
      return t.widgets.waiting
  }
}
