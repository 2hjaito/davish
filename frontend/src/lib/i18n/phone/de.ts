import type { MobileMessages, Swaps } from '.'

// Gerät is neuter where Computer is masculine: the articles follow it.
export default [
  ['dieses Computers', 'dieses Geräts'],
  ['diesem Computer', 'diesem Gerät'],
  ['Diesem Computer', 'Diesem Gerät'],
  ['diesen Computer', 'dieses Gerät'],
  ['dieser Computer', 'dieses Gerät'],
  ['Dieser Computer', 'Dieses Gerät'],
  ['diesem Rechner', 'diesem Gerät'],
  ['deinem Computer', 'deinem Gerät'],
  ['anderen Computern', 'anderen Geräten'],
  ['anderen Computer', 'anderen Gerät'],
  ['anderen Rechners', 'anderen Geräts'],
  ['neuen Computer', 'neues Gerät'],
  ['ein Computer', 'ein Gerät'],
  ['der Computer', 'das Gerät'],
  // Last: any other Computer, whatever its case.
  ['Computern', 'Geräten'],
  ['Computers', 'Geräts'],
  ['Computer', 'Gerät'],
  ['Rechners', 'Geräts'],
  ['Rechner', 'Gerät'],
] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: 'Startbildschirm',
  servers: 'Server',
  openServers: 'Serverliste öffnen',
  terminalKeys: 'Terminal-Tasten',
  switchServer: (name: string) => `Server wechseln, gerade ${name}`,
  fingerprint: 'Fingerabdruck verwenden',
  lockOnFingerprint: 'Mit Fingerabdruck oder Sperrpasswort entsperren.',
  importKey: 'Schlüsseldatei importieren',
  tmux: 'Tabs in tmux behalten',
  tmuxHint:
    'Hat der Server tmux, öffnet jeder Tab in einer tmux-Sitzung dort (davish-1, davish-2…). Bricht die Verbindung ab, läuft die Arbeit weiter; öffnest du den Tab erneut, bist du wieder drin.',
  keys: 'Zusatztasten',
  keysHint:
    'Die Leiste über der Tastatur, in dieser Reihenfolge: esc, tab, ctrl, alt, ← ↑ ↓ →, home, end, pgup, pgdn, paste (einfügen), a+ und a- (Schriftgröße) oder beliebiger Text zum Tippen. Tippe ctrl oder alt für die nächste Taste; zweimal tippen hält sie an.',
  shareStatus: 'Status teilen',
  alertLocked: 'Ein Server braucht Aufmerksamkeit. Öffne Davish, um es zu sehen.',
  guard: 'Vor zerstörerischen Aktionen Fingerabdruck oder Gesicht verlangen',
  guardHint:
    'Stoppen, Entfernen oder Überschreiben auf einem Server fragt zuerst danach, damit ein entsperrtes Telefon es nicht mit einem Tippen tut. Ein Telefon ohne eingerichteten Fingerabdruck oder Gesicht wird nicht gefragt.',
  scanTitle: 'Vom Computer scannen',
  keyxReceive: 'Vom Computer empfangen',
  keyxReceiveTitle: 'Schlüssel von einem Computer empfangen',
  keyxShowDigits: (computer: string) => `Gib diese Ziffern auf „${computer}“ ein:`,
  keyxWaiting: 'Warte auf den Computer…',
  keyxRelay:
    'Der Schlüssel kommt nur für dieses Telefon verschlüsselt; davish.app reicht ihn weiter, kann ihn aber nicht lesen.',
  keyxReceived: (name: string) =>
    `„${name}“ empfangen. Öffne ihn, um ihn für einen Server zu verwenden.`,
  keyxScanHint:
    'Öffne auf dem Computer SSH-Schlüssel, wähle einen Schlüssel und dann An Telefon senden; richte danach die Kamera auf den Code.',
  keyxNotKeyCode:
    'Das ist kein Schlüsselcode. Öffne auf dem Computer SSH-Schlüssel, wähle einen Schlüssel und dann An Telefon senden.',
  keyxExpired:
    'Der Code ist abgelaufen, bevor der Schlüssel kam. Erstelle auf dem Computer einen neuen.',
  keyxEnded: 'Der Computer hat die Übertragung beendet; es kam kein Schlüssel.',
  keyxSend: 'An Computer senden',
  keyxSendTitle: (name: string) => `„${name}“ an einen Computer senden`,
  keyxSendScanHint:
    'Öffne auf dem Computer SSH-Schlüssel, wähle Auf diesem Computer und dann Vom Telefon empfangen; richte danach die Kamera auf den Code.',
  keyxNotSendCode:
    'Das ist kein Code zum Senden eines Schlüssels. Öffne auf dem Computer SSH-Schlüssel und wähle Vom Telefon empfangen.',
  keyxTypeDigits: (computer: string) => `Gib die sechs Ziffern ein, die „${computer}“ zeigt:`,
  keyxDigitsLabel: 'Ziffern auf dem Computer',
  keyxWrongDigits: 'Die Ziffern stimmen nicht überein. Prüfe sie und gib sie erneut ein.',
  keyxSendKey: 'Schlüssel senden',
  keyxSendRelay:
    'Nichts verlässt dieses Telefon, bevor die Ziffern passen. Der Schlüssel geht versiegelt nur für diesen Computer; davish.app leitet ihn weiter, kann ihn aber nicht lesen.',
  keyxSent: (computer: string) => `Der Schlüssel ist unterwegs zu „${computer}“.`,
  keyxSendExpired:
    'Der Code ist abgelaufen, bevor der Schlüssel gesendet wurde. Erstelle auf dem Computer einen neuen.',
  keyxSendTooMany:
    'Zu oft falsche Ziffern, daher wurde die Übertragung beendet. Nichts wurde gesendet.',
  keyxSendEnded: 'Der Computer hat die Übertragung beendet. Der Schlüssel wurde nicht gesendet.',
  guide: 'So verbindest du dich vom Telefon',
  scanHint:
    'Öffne am Computer Alle Server und wähle An Telefon senden, dann richte die Kamera auf den Code.',
  scanNoCamera:
    'Davish kann die Kamera nicht verwenden. Erlaube es in den Telefoneinstellungen und versuche es erneut.',
  scanAdded: (n: number) =>
    `${n} ${n === 1 ? 'Server' : 'Server'} hinzugefügt. Melde dich mit einem in SSH-Schlüssel erstellten oder importierten Schlüssel oder mit dem Passwort an.`,
  scanNothing: 'Nichts Neues: Diese Server sind schon da.',
  watch: 'Im Hintergrund überwachen',
  watchHint:
    'Davish hält seine Verbindungen und liest die Server alle 30 Sekunden, während es hinter anderen Apps liegt, damit Warnungen als Benachrichtigungen ankommen. Android zeigt, dass es läuft; das kostet mehr Akku und Daten.',
  sharedFiles: (n: number) =>
    `${n} ${n === 1 ? 'Datei' : 'Dateien'} aus einer anderen App. Geh zum Ordner, dann:`,
  uploadHere: 'Hier hochladen',
  noNetwork: 'Kein Netz',
  notConnected: 'Nicht verbunden',
  lastReadings: (when: string) => `Letzte Werte, ${when}`,
  dock: 'Dock',
  dockHint:
    'Die vier Apps unten auf dem Home-Bildschirm. Eine App, die aus dem Dock genommen wird, kommt ins Raster darüber.',
  dockSlot: (n: number) => `Platz ${n}`,
  allApps: 'Alle Apps',
  done: 'Fertig',
  removeFromHome: (app: string) => `${app} vom Home-Bildschirm entfernen`,
  running: 'Geöffnet',
  widgetsIntro: 'Wähle die Widgets auf dem Home-Bildschirm, bis zu vier.',
  widgetOn: 'Zum Home-Bildschirm hinzufügen',
  widgetOff: 'Vom Home-Bildschirm entfernen',
  widgetsFull: 'Der Home-Bildschirm hat vier Widgets: entferne eines, um ein anderes hinzuzufügen.',
  page: (n: number, total: number) => `Seite ${n} von ${total}`,
  keyOnPhone: 'Schlüssel auf diesem Telefon',
  noKeyOnPhone: 'Noch kein Schlüssel auf diesem Telefon: Schlüsseldatei importieren oder einfügen.',
  pasteKey: 'Schlüssel einfügen',
  pasteKeyHint:
    'Der Text des privaten Schlüssels, etwa aus einem Passwortmanager. Er wird nur auf diesem Telefon gespeichert.',
  saveKey: 'Schlüssel speichern',
  noAgent:
    'Ein Telefon hat keinen SSH-Agenten und kein ~/.ssh, daher kann „automatisch“ hier nicht funktionieren. Wähle einen Schlüssel auf diesem Telefon oder ein Passwort.',
  tabs: 'Tabs',
  showTabs: (n: number) => (n === 1 ? 'Tabs: 1 Tab' : `Tabs: ${n} Tabs`),
} satisfies MobileMessages
