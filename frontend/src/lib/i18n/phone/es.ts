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
} satisfies MobileMessages
