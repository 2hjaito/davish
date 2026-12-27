import { describe, expect, it } from 'vitest'
import { guideURL } from './guide'

describe('guideURL', () => {
  it('opens the guide in a language it is written in, English otherwise', () => {
    expect(guideURL('vi')).toBe('https://davish.app/vi/docs/start/phone/')
    expect(guideURL('en')).toBe('https://davish.app/docs/start/phone/')
    expect(guideURL('ko')).toBe('https://davish.app/docs/start/phone/')
  })
})
