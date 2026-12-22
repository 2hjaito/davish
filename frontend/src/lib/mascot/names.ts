import type { MascotId } from './mood'

// Shared by the English catalog and Settings so a missing name needs no second catalog.
export const englishMascotNames = {
  cat: 'Cat',
  chick: 'Chick',
  frog: 'Frog',
  dracula: 'Dracula',
  owl: 'Owl',
  penguin: 'Penguin',
  caine: 'Caine',
  gecko: 'Gecko',
  tldragon: 'TL Dragon',
  fox: 'Fox',
  sdog: 'Dog',
} satisfies Record<MascotId, string>
