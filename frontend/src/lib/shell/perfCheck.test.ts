import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const app = vi.hoisted(() => ({ gpu: '' }))
vi.mock('../api/perf', () => ({ webviewGPU: () => Promise.resolve(app.gpu) }))

import { settings } from '../stores/settings.svelte'
import { perfCheck } from './perfCheck.svelte'

/** Smooth 60 Hz frames on a clock of their own, so a check takes no real time. */
function smoothFrames() {
  let now = 0
  vi.spyOn(performance, 'now').mockReturnValue(0)
  vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
    now += 16.7
    queueMicrotask(() => cb(now))
    return 0
  })
}

describe('perfCheck', () => {
  beforeEach(() => {
    smoothFrames()
    settings.usePreset('auto')
    perfCheck.hide()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  // On the NVIDIA driver Linux paints on the CPU, and idle frames still
  // come at the refresh rate (#360).
  it('offers Light on the first launch when the GPU is off, even with smooth frames', async () => {
    app.gpu = 'never'
    await perfCheck.start(false)
    expect(perfCheck.last).toBe('slow')
    expect(perfCheck.suggestion).toBe(true)
  })

  it('stays quiet with smooth frames when the GPU is on', async () => {
    app.gpu = 'always'
    await perfCheck.start(false)
    expect(perfCheck.last).toBe('fine')
    expect(perfCheck.suggestion).toBe(false)
  })

  it('picks Light on Check again when the GPU is off', async () => {
    app.gpu = 'never'
    await perfCheck.start(true)
    expect(perfCheck.pick).toBe('light')
  })
})
