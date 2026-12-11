// Helpers for the Tabby, Voltius and FinalShell tabs of the import dialog (#355).
import type { AppListing, AppNote, AppSession, AppSkipped } from '../api/servers'
import { t } from '../i18n'

/** What was left out of a session, in the user's language; app names where its key stays. */
export function noteText(note: AppNote, app: string): string {
  const m = t.importDialog.appNotes
  return note === 'keyInApp' ? m.keyInApp(app) : m[note]
}

/** Why a session is skipped, in the user's language. */
export function skipText(s: AppSkipped): string {
  const m = t.importDialog.appSkips
  switch (s.reason) {
    case 'badHost':
      return m.badHost(s.detail ?? '')
    case 'badUser':
      return m.badUser(s.detail ?? '')
    default:
      return m[s.reason]
  }
}

function session(id: string, name: string, extra: Partial<AppSession> = {}): AppSession {
  return { id, name, address: name, user: 'deploy', port: 22, exists: false, ...extra }
}

/** A sample Tabby config for the browser preview, which cannot read files. */
export function mockTabby(): AppListing {
  return {
    path: '~/Library/Application Support/tabby/config.yaml',
    sessions: [
      session('ssh:custom:bastion', 'bastion', {
        group: 'Prod',
        address: '203.0.113.10',
        user: 'jump',
      }),
      session('ssh:custom:web1', 'web1', {
        group: 'Prod / Web',
        address: 'web1.internal',
        via: 'bastion',
      }),
      session('ssh:custom:web2', 'web2', {
        group: 'Prod / Web',
        address: 'web2.internal',
        via: 'bastion',
        exists: true,
      }),
      session('ssh:custom:db', 'db', {
        group: 'Prod',
        address: '10.0.1.5',
        user: 'ops',
        port: 2222,
        password: true,
        via: 'bastion',
        notes: ['password', 'tunnel'],
      }),
      session('ssh:custom:nas', 'nas', {
        address: 'nas.local',
        user: 'admin',
        notes: ['keyInApp'],
      }),
      session('ssh:custom:lab', 'lab', {
        address: 'lab.example.com',
        proxyCommand: 'cloudflared access ssh --hostname %h',
      }),
    ],
    skipped: [
      { name: 'Serial console', reason: 'protocol' },
      { name: 'web_01', reason: 'badHost', detail: 'web_01.lan' },
    ],
  }
}

/**
 * A sample Voltius export for the browser preview, which cannot read files;
 * withPasswords as when the user asks to import passwords too.
 */
export function mockVoltius(withPasswords = false): AppListing {
  return {
    path: '~/Downloads/voltius-export.json',
    sessions: [
      session('c1', 'gateway', { group: 'Office', address: '198.51.100.7', user: 'admin' }),
      session('c2', 'printer-box', {
        group: 'Office',
        address: '192.168.1.40',
        via: 'gateway',
        notes: ['keyInApp'],
      }),
      session('c3', 'staging', {
        group: 'Clients / Acme',
        address: 'staging.acme.test',
        password: true,
        ...(withPasswords
          ? { passwordImported: true, notes: ['knock'] }
          : { notes: ['password', 'knock'] }),
      }),
      session('c4', 'prod', {
        group: 'Clients / Acme',
        address: 'prod.acme.test',
        via: 'staging',
        exists: true,
      }),
      session('c5', 'vpn-only', {
        address: '100.64.0.12',
        notes: ['netbird', 'jumpMissing'],
      }),
    ],
    skipped: [
      { name: 'Router (Telnet)', reason: 'protocol' },
      { name: 'old laptop', reason: 'badUser', detail: 'john doe' },
    ],
  }
}

/** A sample FinalShell folder for the browser preview, which cannot read files. */
export function mockFinalShell(): AppListing {
  return {
    path: '~/Library/FinalShell',
    sessions: [
      session('f1', 'web-hk', {
        group: 'Production',
        address: '203.0.113.21',
        user: 'root',
        password: true,
        notes: ['password'],
      }),
      session('f2', 'db-hk', {
        group: 'Production / DB',
        address: '203.0.113.22',
        user: 'root',
        notes: ['keyInApp'],
      }),
      session('f3', 'test-box', { address: '192.168.1.50', exists: true }),
    ],
    skipped: [{ name: 'Office desktop', reason: 'protocol' }],
  }
}
