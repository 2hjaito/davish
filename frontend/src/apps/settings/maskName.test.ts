import { expect, test } from 'vitest'
import { maskName } from './maskName'

test('leaves only the start of a name, and hides its length', () => {
  expect(maskName('web-prod-1')).toBe('web••••')
  expect(maskName('db')).toBe('d••••')
  expect(maskName('máy chủ')).toBe('máy••••')
  expect(maskName('🚀🚀🚀🚀🚀')).toBe('🚀🚀🚀••••')
})
