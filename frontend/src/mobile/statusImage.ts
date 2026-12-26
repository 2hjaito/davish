// A server's status as a picture to share (ADR 0050): its name, its dot and
// its readings, as Davish sees them now. No host or address goes in, so a
// shared picture does not tell where the server is.
import type { DotTone } from '../lib/servers/rail'

export interface StatusCard {
  name: string
  tone: DotTone
  rows: { label: string; value: string }[]
  /** When, in the UI's language: "26 Dec 2026, 11:25". */
  time: string
}

/** The card for a server from its readings (statView), the first six. */
export function statusCard(
  name: string,
  tone: DotTone,
  readings: readonly { label: string; hero: string; text: string }[],
  at: Date,
  locale: string,
): StatusCard {
  return {
    name,
    tone,
    rows: readings.slice(0, 6).map((r) => ({ label: r.label, value: r.hero || r.text })),
    time: at.toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' }),
  }
}

const TONES: Record<DotTone, string> = {
  ok: '#34c759',
  bad: '#ff453a',
  busy: '#ff9f0a',
  idle: '#8e8e93',
}

/** Draws card as a PNG and gives its bytes in base64. */
export function drawStatus(card: StatusCard): string {
  const scale = 2
  const w = 720
  const rowH = 74
  const h = 150 + Math.ceil(card.rows.length / 2) * rowH + 70
  const canvas = document.createElement('canvas')
  canvas.width = w * scale
  canvas.height = h * scale
  const g = canvas.getContext('2d')
  if (!g) throw new Error('no canvas')
  g.scale(scale, scale)
  const font = getComputedStyle(document.documentElement).fontFamily || 'system-ui'

  const bg = g.createLinearGradient(0, 0, w, h)
  bg.addColorStop(0, '#1e2230')
  bg.addColorStop(1, '#2a2340')
  g.fillStyle = bg
  g.beginPath()
  g.roundRect(0, 0, w, h, 36)
  g.fill()

  g.fillStyle = TONES[card.tone]
  g.beginPath()
  g.arc(52, 70, 10, 0, Math.PI * 2)
  g.fill()
  g.fillStyle = '#ffffff'
  g.font = `600 34px ${font}`
  g.fillText(card.name, 76, 82, w - 110)

  card.rows.forEach((r, i) => {
    const x = 40 + (i % 2) * ((w - 80) / 2)
    const y = 150 + Math.floor(i / 2) * rowH
    g.fillStyle = 'rgba(255,255,255,0.55)'
    g.font = `500 18px ${font}`
    g.fillText(r.label, x, y, (w - 100) / 2)
    g.fillStyle = '#ffffff'
    g.font = `700 32px ${font}`
    g.fillText(r.value, x, y + 38, (w - 100) / 2)
  })

  g.fillStyle = 'rgba(255,255,255,0.45)'
  g.font = `500 17px ${font}`
  g.fillText(`Davish · ${card.time}`, 40, h - 34)
  return canvas.toDataURL('image/png').slice('data:image/png;base64,'.length)
}
