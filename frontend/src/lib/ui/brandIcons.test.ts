import { describe, expect, it } from 'vitest'

import { brandIcons } from './brandIcons'
import { icons } from './icons'

describe('brandIcons', () => {
  it('has the Ollama mark', () => {
    expect(brandIcons.ollama.viewBox).toBe('0 0 24 24')
    expect(brandIcons.ollama.nodes.length).toBeGreaterThan(0)
  })

  // Its path is ~2 kB gzip; the icons are part of the first screen (#384).
  it('keeps the Ollama mark out of the icons loaded at start', () => {
    expect(Object.keys(icons)).not.toContain('brandOllama')
  })
})
