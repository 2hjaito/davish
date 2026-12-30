// A cron job that reports its failure through Notify (ADR 0056): the
// command, in a subshell, then `|| davish-notify -c <channel> "…"`. The
// suffix is recognized again when the job is edited, so the form shows the
// command and the channel apart.

const SCRIPT = '"$HOME/.local/bin/davish-notify"'
const CHANNEL = /^[a-z0-9_-]{1,32}$/

/** A short name for the message: the program the command starts. */
export function jobLabel(command: string): string {
  const first = command.trim().split(/\s+/)[0] ?? ''
  const base = first.replace(/^.*\//, '').replace(/[^A-Za-z0-9._-]/g, '')
  return base.slice(0, 40) || 'job'
}

/**
 * command run so that a failure (an exit code other than 0) sends a
 * message through channel. Nothing in the suffix is a % (which cron would
 * cut at) or a character the double quotes would expand, other than the
 * host name.
 */
export function withNotify(command: string, channel: string): string {
  if (!CHANNEL.test(channel)) throw new Error('not a channel name')
  const label = jobLabel(command)
  return `( ${command.trim()} ) || ${SCRIPT} -c ${channel} "cron failed on $(hostname): ${label}"`
}

const SUFFIX =
  /^\( (.*) \) \|\| "\$HOME\/\.local\/bin\/davish-notify" -c ([a-z0-9_-]{1,32}) "cron failed on \$\(hostname\): [A-Za-z0-9._-]*"$/s

/** The command and channel of a line withNotify made, or null. */
export function splitNotify(line: string): { command: string; channel: string } | null {
  const m = SUFFIX.exec(line.trim())
  return m ? { command: m[1] ?? '', channel: m[2] ?? '' } : null
}
