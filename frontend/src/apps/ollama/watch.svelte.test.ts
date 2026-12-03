import { flushSync } from 'svelte'
import { describe, expect, it } from 'vitest'

import type { ShownInstance } from './ollama'
import { onInstanceChange, onShown } from './watch.svelte'

const inst = (id: string, port = 11435): ShownInstance => ({
  id,
  name: id,
  source: 'container',
  host: '127.0.0.1',
  port,
})

describe('onInstanceChange', () => {
  it('runs for another instance, not for the same one found again', () => {
    let current = $state(inst('container:ollama'))
    let runs = 0
    const stop = $effect.root(() =>
      onInstanceChange(
        () => current,
        () => runs++,
      ),
    )
    try {
      flushSync()
      expect(runs).toBe(1)

      // Find again hands out a new object for the same instance.
      current = { ...inst('container:ollama'), version: '0.12.3' }
      flushSync()
      expect(runs).toBe(1)

      current = inst('host', 11434)
      flushSync()
      expect(runs).toBe(2)
    } finally {
      stop()
    }
  })
})

describe('onShown', () => {
  it('runs each time it is shown again, not while it stays shown', () => {
    let shown = $state(false)
    let other = $state(0)
    let runs = 0
    const stop = $effect.root(() =>
      onShown(
        () => shown,
        () => {
          void other
          runs++
        },
      ),
    )
    try {
      flushSync()
      expect(runs).toBe(0)

      shown = true
      flushSync()
      expect(runs).toBe(1)

      other = 1
      flushSync()
      expect(runs).toBe(1)

      shown = false
      flushSync()
      shown = true
      flushSync()
      expect(runs).toBe(2)
    } finally {
      stop()
    }
  })
})
