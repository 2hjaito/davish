import type { Swaps } from '.'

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
