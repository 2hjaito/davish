import type { Swaps } from '.'

// English: the device a person holds is a phone; other devices of theirs
// may be computers or phones, so those are devices.
export default [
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
