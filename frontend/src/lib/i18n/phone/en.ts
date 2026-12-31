import type { MobileMessages, Swaps } from '.'

// English: the device a person holds is a phone; other devices of theirs
// may be computers or phones, so those are devices.
export default [
  // A finger taps: a right click is a touch and hold (the webview's
  // context menu), a double click a double tap. The longer ones first.
  ['Right-click', 'Touch and hold'],
  ['right-click', 'touch and hold'],
  ['Right click', 'Touch and hold'],
  ['right click', 'touch and hold'],
  ['Double-click', 'Double-tap'],
  ['double-click', 'double-tap'],
  ['Clicking', 'Tapping'],
  ['clicking', 'tapping'],
  ['Click', 'Tap'],
  ['click', 'tap'],
  ['This Computer', 'This Phone'],
  ['this computer', 'this phone'],
  ['This computer', 'This phone'],
  ['your computer', 'your phone'],
  ['Your computer', 'Your phone'],
  ['another computer', 'another device'],
  ['other computers', 'other devices'],
  ['a new computer', 'a new device'],
  ['a computer', 'a device'],
  ['between computers', 'between devices'],
  ['Other computers', 'Other devices'],
  ['Another computer', 'Another device'],
  ['A new computer', 'A new device'],
  // Last: any other computer is one of the person's devices.
  ['computers', 'devices'],
  ['computer', 'device'],
] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: 'Home screen',
  servers: 'Servers',
  openServers: 'Open the server list',
  terminalKeys: 'Terminal keys',
  switchServer: (name: string) => `Switch server, now on ${name}`,
  fingerprint: 'Use fingerprint',
  lockOnFingerprint: 'Unlock with your fingerprint or the lock password.',
  importKey: 'Import a key file',
  tmux: 'Keep tabs in tmux',
  tmuxHint:
    'Each tab opens in a tmux session on the server (davish-1, davish-2…) when it has tmux, so a dropped connection leaves the work running; opening the tab again joins it.',
  keys: 'Extra keys',
  keysHint:
    'The row above the keyboard, in order: esc, tab, ctrl, alt, ← ↑ ↓ →, home, end, pgup, pgdn, paste, a+ and a- (font size), or any text to type. Tap ctrl or alt for the next key; tap twice to keep it on.',
  shareStatus: 'Share status',
  alertLocked: 'A server needs a look. Open Davish to see it.',
  guard: 'Ask for the fingerprint or face before a destructive action',
  guardHint:
    'Stopping, removing or overwriting something on a server asks for it first, so a phone left unlocked cannot do it with one tap. A phone without one set up is not asked.',
  scanTitle: 'Scan from computer',
  keyxReceive: 'Receive from computer',
  keyxReceiveTitle: 'Receive a key from a computer',
  keyxShowDigits: (computer: string) => `Type these digits on “${computer}”:`,
  keyxWaiting: 'Waiting for the computer…',
  keyxRelay:
    'The key comes sealed for this phone only; davish.app passes it on but cannot read it.',
  keyxReceived: (name: string) => `Received “${name}”. Open it to use it for a server.`,
  keyxScanHint:
    'On the computer, open SSH keys, pick a key and choose Send to phone, then point the camera at the code.',
  keyxNotKeyCode:
    'This is not a key code. On the computer, open SSH keys, pick a key and choose Send to phone.',
  keyxExpired: 'The code expired before the key came. Make a new one on the computer.',
  keyxEnded: 'The computer ended the transfer; no key came.',
  keyxSend: 'Send to computer',
  keyxSendTitle: (name: string) => `Send “${name}” to a computer`,
  keyxSendScanHint:
    'On the computer, open SSH keys, choose On this computer and then Receive from phone, then point the camera at the code.',
  keyxNotSendCode:
    'This is not a code to send a key to. On the computer, open SSH keys and choose Receive from phone.',
  keyxTypeDigits: (computer: string) => `Type the six digits “${computer}” shows:`,
  keyxDigitsLabel: 'Digits on the computer',
  keyxWrongDigits: 'The digits do not match. Check them and type them again.',
  keyxSendKey: 'Send the key',
  keyxSendRelay:
    'Nothing leaves this phone until the digits match. The key goes sealed for that computer only; davish.app passes it on but cannot read it.',
  keyxSent: (computer: string) => `The key is on its way to “${computer}”.`,
  keyxSendExpired: 'The code expired before the key was sent. Make a new one on the computer.',
  keyxSendTooMany: 'Too many wrong digits, so the transfer ended. Nothing was sent.',
  keyxSendEnded: 'The computer ended the transfer. The key was not sent.',
  guide: 'How to connect from the phone',
  scanHint:
    'On the computer, open All servers and choose Send to phone, then point the camera at the code.',
  scanNoCamera: 'Davish cannot use the camera. Allow it in the phone’s settings and try again.',
  scanAdded: (n: number) =>
    `${n} ${n === 1 ? 'server' : 'servers'} added. Log in with a key made or imported in SSH keys, or with the password.`,
  scanNothing: 'Nothing new: these servers are already here.',
  watch: 'Watch in the background',
  watchHint:
    'Davish keeps its connections and reads the servers every 30 seconds while it is behind other apps, so alerts reach you as notifications. Android shows that it runs; it uses more battery and data.',
  sharedFiles: (n: number) =>
    `${n} ${n === 1 ? 'file' : 'files'} from another app. Go to the folder, then:`,
  uploadHere: 'Upload here',
  noNetwork: 'No network',
  notConnected: 'Not connected',
  lastReadings: (when: string) => `Last readings, ${when}`,
  dock: 'Dock',
  dockHint:
    'The four apps at the bottom of the home screen. An app taken out of the Dock goes to the grid above.',
  dockSlot: (n: number) => `Place ${n}`,
  allApps: 'All apps',
  done: 'Done',
  removeFromHome: (app: string) => `Remove ${app} from the home screen`,
  running: 'Open',
  widgetsIntro: 'Choose the widgets on the home screen, up to four.',
  widgetOn: 'Add to home screen',
  widgetOff: 'Remove from home screen',
  widgetsFull: 'The home screen has four widgets: remove one to add another.',
  page: (n: number, total: number) => `Page ${n} of ${total}`,
  keyOnPhone: 'Key on this phone',
  noKeyOnPhone: 'No key on this phone yet: import a key file or paste one.',
  pasteKey: 'Paste a key',
  pasteKeyHint:
    'The private key’s text, such as from a password manager. It is saved on this phone only.',
  saveKey: 'Save the key',
  noAgent:
    'A phone has no SSH agent or ~/.ssh, so “automatic” cannot work here. Choose a key on this phone or a password.',
  tabs: 'Tabs',
  showTabs: (n: number) => (n === 1 ? 'Tabs: 1 tab' : `Tabs: ${n} tabs`),
} satisfies MobileMessages
