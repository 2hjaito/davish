import { describe, expect, it } from 'vitest'
import type { Entry } from '../../lib/api/files'
import { mediaSiblings, stepIn } from './nav'

const entry = (name: string, dir = false): Entry => ({
  name,
  path: `/p/${name}`,
  kind: dir ? 'dir' : 'file',
  dir,
  size: 1,
  mode: '',
  perm: 0,
  modTime: 0,
  uid: 0,
  gid: 0,
})

describe('mediaSiblings', () => {
  it('keeps pictures, video and audio, in the name order Files shows', () => {
    const list = [
      entry('img10.png'),
      entry('notes.txt'),
      entry('Img2.JPG'),
      entry('shots.png', true),
      entry('clip.mp4'),
      entry('song.flac'),
      entry('a.svg'),
    ]
    expect(mediaSiblings(list)).toEqual([
      '/p/a.svg',
      '/p/clip.mp4',
      '/p/Img2.JPG',
      '/p/img10.png',
      '/p/song.flac',
    ])
  })
})

describe('stepIn', () => {
  const list = ['/a.png', '/b.png', '/c.png']
  it('moves forward and back, wrapping at both ends', () => {
    expect(stepIn(list, '/a.png', 1)).toBe('/b.png')
    expect(stepIn(list, '/c.png', 1)).toBe('/a.png')
    expect(stepIn(list, '/a.png', -1)).toBe('/c.png')
  })
  it('has nowhere to go with one picture or a path not in the list', () => {
    expect(stepIn(['/a.png'], '/a.png', 1)).toBeNull()
    expect(stepIn(list, '/z.png', 1)).toBeNull()
  })
})
