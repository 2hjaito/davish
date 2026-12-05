// Which key events xterm may turn into input for the shell. A key bound to
// a command is Davish's: xterm leaves it alone, and it bubbles on to
// Desktop, which runs the command. lib/keys/dispatch.ts says which keys a
// terminal leaves to Davish.

/**
 * xterm's custom key event handler for commands: false keeps the event
 * from the shell. xterm asks about each keydown, keypress and keyup; only
 * keydowns are looked up (isCommand), and the keypress and keyup of a key
 * whose keydown was a command's stay away from the shell too. Runs nothing.
 */
export function shellKeys(isCommand: (e: KeyboardEvent) => boolean): (e: KeyboardEvent) => boolean {
  // The physical key whose keydown was a command's, until it is up.
  let held: string | null = null
  return (e) => {
    if (e.type === 'keydown') {
      held = isCommand(e) ? e.code : null
      return held === null
    }
    if (held === null || e.code !== held) return true
    if (e.type === 'keyup') held = null
    return false
  }
}
