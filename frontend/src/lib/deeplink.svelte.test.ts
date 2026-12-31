import { describe, expect, it } from 'vitest'

import { parseLink } from './deeplink.svelte'

describe('parseLink', () => {
  it('reads join and access links to the right tab', () => {
    expect(parseLink('davish://join#DAVISH-ACCESS1:ginvite.eyJ.c2ln')).toEqual({
      text: 'DAVISH-ACCESS1:ginvite.eyJ.c2ln',
      tab: 'mine',
    })
    expect(parseLink('DAVISH://access#DAVISH-ACCESS1:join.a.b')?.tab).toBe('approve')
    expect(parseLink('davish://access/#DAVISH-ACCESS1%3Arequest.a.b')?.text).toBe(
      'DAVISH-ACCESS1:request.a.b',
    )
    expect(parseLink('davish://access#DAVISH-ACCESS1:reply.a.b')?.tab).toBe('mine')
  })

  it('sends account invitations to the Users app (ADR 0057)', () => {
    expect(parseLink('davish://account/#DAVISH-ACCESS1:account-invite.a.b')).toEqual({
      text: 'DAVISH-ACCESS1:account-invite.a.b',
      tab: 'account',
    })
    expect(parseLink('davish://account/#DAVISH-ACCESS1:account-reply.a.b')?.tab).toBe('account')
    expect(parseLink('davish://access#DAVISH-ACCESS1:account-request.a.b')?.tab).toBe(
      'accountApprove',
    )
  })

  it('refuses anything else', () => {
    for (const u of [
      '',
      'https://davish.app/join#DAVISH-ACCESS1:ginvite.a.b',
      'davish://other#DAVISH-ACCESS1:ginvite.a.b',
      'davish://join#hello',
      'davish://join#DAVISH-ACCESS1:list.a.b',
      'davish://join#DAVISH-ACCESS1:ginvite.a b',
      'davish://join#%E0%A4%A',
      'davish://join#DAVISH-ACCESS1:ginvite.' + 'a'.repeat(9000),
    ])
      expect(parseLink(u)).toBeNull()
  })
})
