/** A server's name with only its start left: "web-prod" → "web••••". The dots
 * are always four, so the length does not show either. */
export function maskName(name: string): string {
  const c = [...name]
  return c.slice(0, c.length > 4 ? 3 : 1).join('') + '••••'
}
