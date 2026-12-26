// The name a picked key file gets in ~/.ssh: its own, made into one that
// internal/sshkeys accepts ([A-Za-z0-9][A-Za-z0-9._-]{0,63}, not ssh's own
// files), with _2, _3… when it is taken.

const RESERVED = new Set(['authorized_keys', 'known_hosts', 'config'])

export function importName(fileName: string, taken: readonly string[]): string {
  let base = fileName
    .replace(/\.(pem|key|txt)$/i, '')
    .replace(/[^A-Za-z0-9._-]/g, '_')
    .replace(/^[^A-Za-z0-9]+/, '')
    .replace(/\.pub$/i, '')
    .slice(0, 60)
  if (!base || RESERVED.has(base)) base = 'imported_key'
  let name = base
  for (let n = 2; taken.includes(name); n++) name = `${base}_${n}`
  return name
}
