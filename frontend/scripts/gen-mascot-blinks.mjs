// Writes, for each mascot, the picture with its eyes shut: the normal one with
// its two dark eyes squashed to lines and the glints on them dropped. The bar
// swaps to it for a moment to make the mascot blink. The pictures it reads are
// not changed. Run with `npm run mascots`.
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'

const dir = new URL('../public/mascots/', import.meta.url)
const EYE = /<(ellipse|circle)\b([^>]*\bfill="#3d2c25"[^>]*\bstroke="none"[^>]*)\/>/g
const GLINT = /<circle\b([^>]*)\/>/g
const num = (attrs, name) => Number(new RegExp(`\\b${name}="(-?[0-9.]+)"`).exec(attrs)?.[1])

for (const mascot of readdirSync(dir, { withFileTypes: true }).filter((d) => d.isDirectory())) {
  const name = mascot.name
  const src = new URL(`${name}/${name}-2-normal.svg`, dir)
  const svg = readFileSync(src, 'utf8')

  const eyes = []
  let shut = svg.replace(EYE, (_, tag, attrs) => {
    const cx = num(attrs, 'cx')
    const cy = num(attrs, 'cy')
    const rx = tag === 'circle' ? num(attrs, 'r') : num(attrs, 'rx')
    eyes.push({ cx, cy })
    return `<ellipse cx="${cx}" cy="${cy}" rx="${rx}" ry="0.9" fill="#3d2c25" stroke="none"/>`
  })
  if (eyes.length !== 2) throw new Error(`${name}: found ${eyes.length} eyes, expected 2`)

  // The white glints sitting on the eyes go with them.
  shut = shut.replace(GLINT, (all, attrs) => {
    if (!/\bfill="#fff"/.test(attrs) || num(attrs, 'r') > 2) return all
    const near = eyes.some((e) => Math.hypot(num(attrs, 'cx') - e.cx, num(attrs, 'cy') - e.cy) < 9)
    return near ? '' : all
  })

  writeFileSync(new URL(`${name}/${name}-2-normal-blink.svg`, dir), shut)
  console.log(name, 'ok')
}
