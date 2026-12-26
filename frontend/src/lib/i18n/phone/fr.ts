import type { Swaps } from '.'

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
