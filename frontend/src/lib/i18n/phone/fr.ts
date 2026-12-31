import type { MobileMessages, Swaps } from '.'

export default [
  ['cet ordinateur', 'ce téléphone'],
  ['Cet ordinateur', 'Ce téléphone'],
  ['votre ordinateur', 'votre téléphone'],
  ['un autre ordinateur', 'un autre appareil'],
  ['autres ordinateurs', 'autres appareils'],
  ['vos ordinateurs', 'vos appareils'],
  ['nouvel ordinateur', 'nouvel appareil'],
  ['un ordinateur', 'un appareil'],
  ['l’ordinateur', 'l’appareil'],
  // Last: any other ordinateur (appareil is masculine too).
  ['ordinateurs', 'appareils'],
  ['ordinateur', 'appareil'],
] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: 'Écran d’accueil',
  servers: 'Serveurs',
  openServers: 'Ouvrir la liste des serveurs',
  terminalKeys: 'Touches du terminal',
  switchServer: (name: string) => `Changer de serveur, actuellement ${name}`,
  fingerprint: 'Utiliser l’empreinte',
  lockOnFingerprint: 'Déverrouillez avec votre empreinte ou le mot de passe de verrouillage.',
  importKey: 'Importer un fichier de clé',
  tmux: 'Garder les onglets dans tmux',
  tmuxHint:
    'Si le serveur a tmux, chaque onglet s’ouvre dans une session tmux (davish-1, davish-2…) : une connexion coupée laisse le travail tourner, et rouvrir l’onglet la rejoint.',
  keys: 'Touches supplémentaires',
  keysHint:
    'La rangée au-dessus du clavier, dans l’ordre : esc, tab, ctrl, alt, ← ↑ ↓ →, home, end, pgup, pgdn, paste (coller), a+ et a- (taille du texte), ou tout texte à taper. Touchez ctrl ou alt pour la touche suivante ; deux fois pour le garder actif.',
  shareStatus: 'Partager l’état',
  alertLocked: 'Un serveur demande votre attention. Ouvrez Davish pour le voir.',
  guard: 'Demander l’empreinte ou le visage avant une action destructrice',
  guardHint:
    'Arrêter, supprimer ou écraser quelque chose sur un serveur le demande d’abord, pour qu’un téléphone laissé déverrouillé ne puisse pas le faire d’un toucher. Un téléphone sans empreinte ni visage configurés ne le demande pas.',
  scanTitle: 'Scanner depuis l’ordinateur',
  keyxReceive: 'Recevoir de l’ordinateur',
  keyxReceiveTitle: 'Recevoir une clé d’un ordinateur',
  keyxShowDigits: (computer: string) => `Tapez ces chiffres sur « ${computer} » :`,
  keyxWaiting: 'En attente de l’ordinateur…',
  keyxRelay:
    'La clé arrive chiffrée pour ce téléphone seulement ; davish.app la transmet sans pouvoir la lire.',
  keyxReceived: (name: string) => `« ${name} » reçue. Ouvrez-la pour l’utiliser avec un serveur.`,
  keyxScanHint:
    'Sur l’ordinateur, ouvrez Clés SSH, choisissez une clé puis Envoyer au téléphone, et visez le code avec l’appareil photo.',
  keyxNotKeyCode:
    'Ce n’est pas un code de clé. Sur l’ordinateur, ouvrez Clés SSH, choisissez une clé puis Envoyer au téléphone.',
  keyxExpired: 'Le code a expiré avant l’arrivée de la clé. Créez-en un nouveau sur l’ordinateur.',
  keyxEnded: 'L’ordinateur a arrêté le transfert ; aucune clé n’est arrivée.',
  keyxSend: 'Envoyer à l’ordinateur',
  keyxSendTitle: (name: string) => `Envoyer « ${name} » à un ordinateur`,
  keyxSendScanHint:
    'Sur l’ordinateur, ouvrez Clés SSH, choisissez Sur cet ordinateur puis Recevoir du téléphone, et visez le code avec l’appareil photo.',
  keyxNotSendCode:
    'Ce n’est pas un code pour envoyer une clé. Sur l’ordinateur, ouvrez Clés SSH et choisissez Recevoir du téléphone.',
  keyxTypeDigits: (computer: string) => `Tapez les six chiffres affichés par « ${computer} » :`,
  keyxDigitsLabel: 'Chiffres sur l’ordinateur',
  keyxWrongDigits: 'Les chiffres ne correspondent pas. Vérifiez-les et tapez-les à nouveau.',
  keyxSendKey: 'Envoyer la clé',
  keyxSendRelay:
    'Rien ne quitte ce téléphone tant que les chiffres ne correspondent pas. La clé part scellée pour cet ordinateur seulement ; davish.app la transmet mais ne peut pas la lire.',
  keyxSent: (computer: string) => `La clé est en route vers « ${computer} ».`,
  keyxSendExpired:
    'Le code a expiré avant l’envoi de la clé. Créez-en un nouveau sur l’ordinateur.',
  keyxSendTooMany: 'Trop de chiffres erronés : le transfert s’est arrêté. Rien n’a été envoyé.',
  keyxSendEnded: 'L’ordinateur a arrêté le transfert. La clé n’a pas été envoyée.',
  guide: 'Se connecter depuis le téléphone',
  scanHint:
    'Sur l’ordinateur, ouvrez Tous les serveurs et choisissez Envoyer au téléphone, puis visez le code avec l’appareil photo.',
  scanNoCamera:
    'Davish ne peut pas utiliser l’appareil photo. Autorisez-le dans les réglages du téléphone et réessayez.',
  scanAdded: (n: number) =>
    `${n} ${n === 1 ? 'serveur ajouté' : 'serveurs ajoutés'}. Connectez-vous avec une clé créée ou importée dans Clés SSH, ou avec le mot de passe.`,
  scanNothing: 'Rien de nouveau : ces serveurs sont déjà là.',
  watch: 'Surveiller en arrière-plan',
  watchHint:
    'Davish garde ses connexions et lit les serveurs toutes les 30 secondes lorsqu’il est derrière d’autres apps, pour que les alertes vous parviennent en notifications. Android indique qu’il tourne ; cela consomme plus de batterie et de données.',
  sharedFiles: (n: number) =>
    `${n} ${n === 1 ? 'fichier' : 'fichiers'} d’une autre app. Allez dans le dossier, puis :`,
  uploadHere: 'Téléverser ici',
  noNetwork: 'Pas de réseau',
  notConnected: 'Non connecté',
  lastReadings: (when: string) => `Dernières mesures, ${when}`,
  dock: 'Dock',
  dockHint:
    'Les quatre apps en bas de l’écran d’accueil. Une app retirée du Dock va dans la grille au-dessus.',
  dockSlot: (n: number) => `Place ${n}`,
  allApps: 'Toutes les apps',
  done: 'OK',
  removeFromHome: (app: string) => `Retirer ${app} de l’écran d’accueil`,
  running: 'Ouvertes',
  widgetsIntro: 'Choisissez les widgets de l’écran d’accueil, quatre au plus.',
  widgetOn: 'Ajouter à l’écran d’accueil',
  widgetOff: 'Retirer de l’écran d’accueil',
  widgetsFull: 'L’écran d’accueil a quatre widgets : retirez-en un pour en ajouter un autre.',
  page: (n: number, total: number) => `Page ${n} sur ${total}`,
  keyOnPhone: 'Clé sur ce téléphone',
  noKeyOnPhone:
    'Aucune clé sur ce téléphone pour l’instant\u00a0: importez un fichier de clé ou collez-en une.',
  pasteKey: 'Coller une clé',
  pasteKeyHint:
    'Le texte de la clé privée, par exemple depuis un gestionnaire de mots de passe. Elle n’est enregistrée que sur ce téléphone.',
  saveKey: 'Enregistrer la clé',
  noAgent:
    'Un téléphone n’a ni agent SSH ni ~/.ssh, donc «\u00a0automatique\u00a0» ne peut pas fonctionner ici. Choisissez une clé de ce téléphone ou un mot de passe.',
  tabs: 'Onglets',
  showTabs: (n: number) => (n === 1 ? 'Onglets\u00a0: 1 onglet' : `Onglets\u00a0: ${n} onglets`),
} satisfies MobileMessages
