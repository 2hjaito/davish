import { describe, expect, it } from 'vitest'
import { isPicture } from './media'

describe('isPicture', () => {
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
      expect(isPicture(p), p).toBe(true)
  })
  it('leaves out video, audio, HEIC and files without an extension', () => {
    for (const p of ['/x.mp4', '/x.mp3', '/x.heic', '/x.txt', '/noext', '/dir.png/file', '/.png'])
      expect(isPicture(p), p).toBe(false)
  })
})
