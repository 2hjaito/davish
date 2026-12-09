// Whether the picture behind the menu bar is dark or light, so the bar can
// pick light or dark text for it, as macOS does (#297 follow-up). The theme
// decides everything else; over a picture only the picture can tell.

export type Tone = 'dark' | 'light'

/**
 * Below this relative luminance the bar uses light text. It is where black
 * and white text have the same contrast (about 0.18), a little higher because
 * the bar's own glass tints the picture.
 */
export const TONE_THRESHOLD = 0.2

/** How much of the picture, from the top, the menu bar covers. */
export const BAR_STRIP = 0.08

const channel = (v: number) => {
  const s = v / 255
  return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
}

/** WCAG relative luminance of an sRGB color: 0 is black, 1 is white. */
export function luminance(r: number, g: number, b: number): number {
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}

/** The mean luminance of RGBA pixel data; 0.5 for no pixels. */
export function meanLuminance(data: ArrayLike<number>): number {
  const n = Math.floor(data.length / 4)
  if (n === 0) return 0.5
  let sum = 0
  for (let i = 0; i < n; i++)
    sum += luminance(data[i * 4] ?? 0, data[i * 4 + 1] ?? 0, data[i * 4 + 2] ?? 0)
  return sum / n
}

/**
 * The tone of a picture with this mean luminance under a dim layer of dim
 * percent (a black layer of that opacity): dimming a picture makes it darker.
 */
export function toneOf(luma: number, dim = 0): Tone {
  const shown = luma * (1 - Math.min(100, Math.max(0, dim)) / 100)
  return shown < TONE_THRESHOLD ? 'dark' : 'light'
}

/** How bright a picture is where it shows: behind the menu bar and overall. */
export interface PictureLuma {
  /** The top strip the menu bar covers. */
  bar: number
  /** The whole picture, behind the desktop icons' labels. */
  desk: number
}

/**
 * The mean luminance of the top strip of a picture and of the whole picture,
 * each read from a small copy (64 px wide): nothing is kept and it costs
 * nothing after the one read. Null where the picture cannot be read.
 */
export async function samplePictureLuma(dataURL: string): Promise<PictureLuma | null> {
  try {
    const img = new Image()
    img.src = dataURL
    await img.decode()
    if (!img.naturalWidth || !img.naturalHeight) return null
    const c = document.createElement('canvas')
    const g = c.getContext('2d', { willReadFrequently: true })
    if (!g) return null
    const read = (sh: number, w: number, h: number) => {
      c.width = w
      c.height = h
      g.drawImage(img, 0, 0, img.naturalWidth, sh, 0, 0, w, h)
      return meanLuminance(g.getImageData(0, 0, w, h).data)
    }
    return {
      bar: read(img.naturalHeight * BAR_STRIP, 64, 6),
      desk: read(img.naturalHeight, 64, 36),
    }
  } catch {
    return null
  }
}
