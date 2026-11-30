import { describe, expect, it } from 'vitest'

import { savesAsRoot, sudoOpen } from './root'

const access = (writable: boolean) => ({ writable, sudoEdit: 'sudoedit -- /etc/x' })

describe('savesAsRoot', () => {
  it('saves through sudo a file read with sudo that the SSH user may not write', () => {
    expect(savesAsRoot(access(false))).toBe(true)
  })

  it('saves as usual a file the SSH user may write, without asking at every save', () => {
    expect(savesAsRoot(access(true))).toBe(false)
  })
})

describe('sudoOpen', () => {
  it('reads through sudo a file whose tab shows the plain read failing', () => {
    expect(sudoOpen({ state: 'error' })).toBe('read')
  })

  it('turns an open tab of a file the SSH user may not write into editing with sudo', () => {
    expect(sudoOpen({ state: 'ready', access: access(false) })).toBe('edit')
  })

  it('leaves alone an open tab of a file the SSH user may write', () => {
    expect(sudoOpen({ state: 'ready', access: access(true) })).toBe('none')
  })

  it('leaves alone a tab still loading', () => {
    expect(sudoOpen({ state: 'loading' })).toBe('none')
  })
})
