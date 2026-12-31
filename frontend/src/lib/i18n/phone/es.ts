import type { MobileMessages, Swaps } from '.'

export default [
  ['este equipo', 'este teléfono'],
  ['Este equipo', 'Este teléfono'],
  ['este ordenador', 'este teléfono'],
  ['Este ordenador', 'Este teléfono'],
  ['tu ordenador', 'tu teléfono'],
  ['tu equipo', 'tu teléfono'],
  ['otros ordenadores', 'otros dispositivos'],
  ['otros equipos', 'otros dispositivos'],
  ['otro ordenador', 'otro dispositivo'],
  ['otro equipo', 'otro dispositivo'],
  ['tus equipos', 'tus dispositivos'],
  ['un ordenador', 'un dispositivo'],
  ['un equipo', 'un dispositivo'],
  // Last: any other ordenador (dispositivo is masculine too).
  ['ordenadores', 'dispositivos'],
  ['ordenador', 'dispositivo'],
] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: 'Pantalla de inicio',
  servers: 'Servidores',
  openServers: 'Abrir la lista de servidores',
  terminalKeys: 'Teclas del terminal',
  switchServer: (name: string) => `Cambiar de servidor, ahora en ${name}`,
  fingerprint: 'Usar huella digital',
  lockOnFingerprint: 'Desbloquea con tu huella digital o la contraseña de bloqueo.',
  importKey: 'Importar un archivo de clave',
  tmux: 'Mantener las pestañas en tmux',
  tmuxHint:
    'Si el servidor tiene tmux, cada pestaña se abre en una sesión de tmux (davish-1, davish-2…), así una conexión caída deja el trabajo en marcha; al abrir la pestaña de nuevo se vuelve a ella.',
  keys: 'Teclas extra',
  keysHint:
    'La fila sobre el teclado, en este orden: esc, tab, ctrl, alt, ← ↑ ↓ →, home, end, pgup, pgdn, paste (pegar), a+ y a- (tamaño de letra) o cualquier texto para escribir. Toca ctrl o alt para la siguiente tecla; tócala dos veces para dejarla activa.',
  shareStatus: 'Compartir estado',
  alertLocked: 'Un servidor necesita atención. Abre Davish para verlo.',
  guard: 'Pedir huella o rostro antes de una acción destructiva',
  guardHint:
    'Detener, eliminar o sobrescribir algo en un servidor lo pide antes, para que un teléfono desbloqueado no pueda hacerlo con un toque. Un teléfono sin huella ni rostro configurados no lo pide.',
  scanTitle: 'Escanear desde el ordenador',
  keyxReceive: 'Recibir del ordenador',
  keyxReceiveTitle: 'Recibir una clave de un ordenador',
  keyxShowDigits: (computer: string) => `Escribe estos dígitos en “${computer}”:`,
  keyxWaiting: 'Esperando al ordenador…',
  keyxRelay:
    'La clave llega cifrada solo para este teléfono; davish.app la entrega pero no puede leerla.',
  keyxReceived: (name: string) => `Recibida “${name}”. Ábrela para usarla en un servidor.`,
  keyxScanHint:
    'En el ordenador, abre Claves SSH, elige una clave y pulsa Enviar al teléfono; luego apunta la cámara al código.',
  keyxNotKeyCode:
    'Esto no es un código de clave. En el ordenador, abre Claves SSH, elige una clave y pulsa Enviar al teléfono.',
  keyxExpired: 'El código caducó antes de que llegara la clave. Crea uno nuevo en el ordenador.',
  keyxEnded: 'El ordenador terminó la transferencia; no llegó ninguna clave.',
  keyxSend: 'Enviar al ordenador',
  keyxSendTitle: (name: string) => `Enviar “${name}” a un ordenador`,
  keyxSendScanHint:
    'En el ordenador, abre Claves SSH, elige En este ordenador y luego Recibir del teléfono; después apunta la cámara al código.',
  keyxNotSendCode:
    'Este no es un código para enviar una clave. En el ordenador, abre Claves SSH y elige Recibir del teléfono.',
  keyxTypeDigits: (computer: string) => `Escribe los seis dígitos que muestra “${computer}”:`,
  keyxDigitsLabel: 'Dígitos del ordenador',
  keyxWrongDigits: 'Los dígitos no coinciden. Revísalos y escríbelos de nuevo.',
  keyxSendKey: 'Enviar la clave',
  keyxSendRelay:
    'Nada sale de este teléfono hasta que los dígitos coincidan. La clave va sellada solo para ese ordenador; davish.app la transmite pero no puede leerla.',
  keyxSent: (computer: string) => `La clave va de camino a “${computer}”.`,
  keyxSendExpired: 'El código caducó antes de enviar la clave. Crea uno nuevo en el ordenador.',
  keyxSendTooMany:
    'Demasiados dígitos incorrectos, así que la transferencia terminó. No se envió nada.',
  keyxSendEnded: 'El ordenador terminó la transferencia. La clave no se envió.',
  guide: 'Cómo conectarse desde el teléfono',
  scanHint:
    'En el ordenador, abre Todos los servidores y elige Enviar al teléfono; luego apunta la cámara al código.',
  scanNoCamera:
    'Davish no puede usar la cámara. Permítelo en los ajustes del teléfono y vuelve a intentarlo.',
  scanAdded: (n: number) =>
    `${n} ${n === 1 ? 'servidor añadido' : 'servidores añadidos'}. Inicia sesión con una clave creada o importada en Claves SSH, o con la contraseña.`,
  scanNothing: 'Nada nuevo: estos servidores ya están aquí.',
  watch: 'Vigilar en segundo plano',
  watchHint:
    'Davish mantiene sus conexiones y lee los servidores cada 30 segundos mientras está detrás de otras apps, para que las alertas te lleguen como notificaciones. Android muestra que se está ejecutando; usa más batería y datos.',
  sharedFiles: (n: number) =>
    `${n} ${n === 1 ? 'archivo' : 'archivos'} de otra app. Ve a la carpeta y luego:`,
  uploadHere: 'Subir aquí',
  noNetwork: 'Sin red',
  notConnected: 'Sin conexión',
  lastReadings: (when: string) => `Últimas lecturas, ${when}`,
  dock: 'Dock',
  dockHint:
    'Las cuatro apps al pie de la pantalla de inicio. Una app que sale del Dock pasa a la cuadrícula de arriba.',
  dockSlot: (n: number) => `Posición ${n}`,
  allApps: 'Todas las apps',
  done: 'Listo',
  removeFromHome: (app: string) => `Quitar ${app} de la pantalla de inicio`,
  running: 'Abiertas',
  widgetsIntro: 'Elige los widgets de la pantalla de inicio, hasta cuatro.',
  widgetOn: 'Añadir a la pantalla de inicio',
  widgetOff: 'Quitar de la pantalla de inicio',
  widgetsFull: 'La pantalla de inicio ya tiene cuatro widgets: quita uno para añadir otro.',
  page: (n: number, total: number) => `Página ${n} de ${total}`,
  keyOnPhone: 'Clave en este teléfono',
  noKeyOnPhone: 'Aún no hay claves en este teléfono: importa un archivo de clave o pega una.',
  pasteKey: 'Pegar una clave',
  pasteKeyHint:
    'El texto de la clave privada, por ejemplo de un gestor de contraseñas. Se guarda solo en este teléfono.',
  saveKey: 'Guardar la clave',
  noAgent:
    'Un teléfono no tiene agente SSH ni ~/.ssh, así que “automático” no puede funcionar aquí. Elige una clave de este teléfono o una contraseña.',
  tabs: 'Pestañas',
  showTabs: (n: number) => (n === 1 ? 'Pestañas: 1 pestaña' : `Pestañas: ${n} pestañas`),
} satisfies MobileMessages
