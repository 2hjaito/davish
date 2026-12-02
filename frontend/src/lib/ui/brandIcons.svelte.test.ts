import { describe, expect, it, vi } from 'vitest'

import { brandMarks } from './brandIcons.svelte'

describe('brandMarks', () => {
  it('has nothing until asked, then loads the marks', async () => {
    expect(brandMarks.defs).toBeNull()
    brandMarks.load()
    brandMarks.load()
    await vi.waitFor(() => expect(brandMarks.defs?.ollama.nodes.length).toBeGreaterThan(0))
  })
})
