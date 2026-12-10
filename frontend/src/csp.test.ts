import { describe, expect, it } from 'vitest'

import html from '../index.html?raw'

// The app page's Content-Security-Policy (frontend/index.html). It limits
// what the page can frame or embed and where relative URLs resolve; scripts
// and styles are left to the Wails runtime and Vite, so there is no
// default-src, script-src or style-src.
function policy(): Map<string, string[]> {
  const m = /<meta\s+http-equiv="Content-Security-Policy"\s+content="([^"]*)"/i.exec(html)
  const out = new Map<string, string[]>()
  for (const part of (m?.[1] ?? '').split(';')) {
    const [name, ...values] = part.trim().split(/\s+/)
    if (name) out.set(name, values)
  }
  return out
}

describe('index.html Content-Security-Policy', () => {
  it('frames only the Browser proxy on 127.0.0.1', () => {
    expect(policy().get('frame-src')).toEqual(['http://127.0.0.1:*'])
  })

  it('embeds no plugins and allows no <base>', () => {
    expect(policy().get('object-src')).toEqual(["'none'"])
    expect(policy().get('base-uri')).toEqual(["'none'"])
  })

  it('leaves scripts and styles to the runtime', () => {
    const p = policy()
    for (const d of ['default-src', 'script-src', 'style-src']) expect(p.has(d)).toBe(false)
  })
})
