import type { Swaps } from '.'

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
