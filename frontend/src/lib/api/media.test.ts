import { describe, expect, it } from 'vitest'
import { NO_DEMO_MEDIA, isMedia, mediaKind, mediaURL } from './media'

describe('mediaKind', () => {
  it('knows the picture types every webview shows, in any case', () => {
    for (const p of [
      '/a/B.JPG',
      '/x.jpeg',
      '/x.png',
      '/x.gif',
      '/x.webp',
      '/x.avif',
      '/x.bmp',
      '/x.ico',
      '/x.svg',
    ])
      expect(mediaKind(p), p).toBe('picture')
  })
  it('knows MP4 video, as internal/media does', () => {
    for (const p of ['/v.mp4', '/V.MP4']) expect(mediaKind(p), p).toBe('video')
  })
  it('leaves out HEIC, other video, audio, other files and files without an extension', () => {
    for (const p of [
      '/x.heic',
      '/x.avi',
      '/v.m4v',
      '/v.mov',
      '/v.webm',
      '/v.mkv',
      '/a.mp3',
      '/a.flac',
      '/x.txt',
      '/noext',
      '/dir.png/file',
      '/.png',
      '/.mp4',
    ])
      expect(mediaKind(p), p).toBeNull()
  })
})

describe('isMedia', () => {
  it('is true for anything the Viewer opens', () => {
    expect(isMedia('/x.png')).toBe(true)
    expect(isMedia('/x.mp4')).toBe(true)
    expect(isMedia('/x.flac')).toBe(false)
    expect(isMedia('/x.txt')).toBe(false)
  })
})

describe('mediaURL in the preview', () => {
  it('draws a picture, and marks a video as having nothing to play', async () => {
    expect(await mediaURL('demo', '/x.png')).toMatch(/^data:image\/svg\+xml,/)
    expect(await mediaURL('demo', '/x.mp4')).toBe(NO_DEMO_MEDIA)
  })
})
