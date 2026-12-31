// davish:// links (ADR 0054): davish://join#<text> from davish.app/join, or
// davish://access#<text> for any Davish Access text. A link only fills in
// the Access app's box, on the tab the text belongs to; the person reads it
// there and accepts it or not. Nothing is sent or saved by arriving.

const PREFIX = 'DAVISH-ACCESS1:'
/** An Access text is at most 8 KiB (internal/access maxMessage). */
const MAX_TEXT = 8 << 10

/** Where an Access text is read: the member's side or the owner's. */
export type AccessTab = 'mine' | 'approve' | 'account' | 'accountApprove'

export interface AccessLink {
  text: string
  tab: AccessTab
}

// A group or server invitation and a certificate are the member's; a join
// or a request waits for the owner.
const TABS: Record<string, AccessTab> = {
  ginvite: 'mine',
  invite: 'mine',
  reply: 'mine',
  join: 'approve',
  request: 'approve',
  // Account invitations (ADR 0057) open the Users app instead.
  'account-invite': 'account',
  'account-reply': 'account',
  'account-request': 'accountApprove',
}

/** Reads a davish:// link; null for anything else. */
export function parseLink(url: string): AccessLink | null {
  const m = /^davish:\/*(join|access|account)\/?#(.+)$/i.exec(url.trim())
  if (!m) return null
  let text: string
  try {
    text = decodeURIComponent(m[2]!)
  } catch {
    return null
  }
  if (text.length > MAX_TEXT || !text.startsWith(PREFIX) || /[\s\p{Cc}]/u.test(text)) return null
  const kind = text.slice(PREFIX.length).split('.')[0] ?? ''
  const tab = TABS[kind]
  return tab ? { text, tab } : null
}

/** A certificate to revoke, from a login notice, for the Access window of serverID. */
export const pendingRevoke = $state<{ serverID: string; serial: string }>({
  serverID: '',
  serial: '',
})

/** A Davish Access section to show in the Users window of serverID (ADR 0057 step 6). */
export const pendingAccessSection = $state<{
  serverID: string
  section: '' | 'server' | 'approve' | 'log' | 'mine'
}>({
  serverID: '',
  section: '',
})

/** An account text waiting for the Users window (ADR 0057). */
export const pendingAccountLink = $state<{ link: AccessLink | null }>({ link: null })

/** The link waiting for the Access window of serverID to take it. */
export const pendingLink = $state<{ link: AccessLink | null; serverID: string }>({
  link: null,
  serverID: '',
})
