import type { Swaps } from '.'

export default [
  ['neste computador', 'neste telefone'],
  ['Neste computador', 'Neste telefone'],
  ['deste computador', 'deste telefone'],
  ['Deste computador', 'Deste telefone'],
  ['este computador', 'este telefone'],
  ['Este computador', 'Este telefone'],
  ['seu computador', 'seu telefone'],
  ['outros computadores', 'outros dispositivos'],
  ['outro computador', 'outro dispositivo'],
  ['um computador', 'um dispositivo'],
  ['o computador', 'o telefone'],
  // Last: any other computador (dispositivo is masculine too).
  ['computadores', 'dispositivos'],
  ['computador', 'dispositivo'],
] satisfies Swaps
