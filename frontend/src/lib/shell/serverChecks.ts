import type { Server } from '../stores/servers.svelte'

/**
 * The connected servers whose TLS-expiry and security-update checks have not
 * run yet, marked as checked now. None while the app is locked: Go refuses
 * those calls then, so they wait for the unlock.
 */
export function takeUnchecked(
  list: readonly Pick<Server, 'id' | 'state' | 'protocol'>[],
  checked: Set<string>,
  locked: boolean,
): string[] {
  if (locked) return []
  const due = list
    .filter(
      (s) =>
        s.state === 'connected' &&
        s.protocol !== 'sftp' &&
        s.protocol !== 'rdp' &&
        !checked.has(s.id),
    )
    .map((s) => s.id)
  for (const id of due) checked.add(id)
  return due
}
