// Which commands a key press may run, by where it was pressed: the spec's
// "Who gets a key". Pure; handlers.svelte.ts reads the event and runs one.
import type { CommandDef } from './commands'
import { parseKey, type OS } from './keys'
import { editsText } from './rules'

/** Where a key was pressed, as far as precedence cares. */
export interface KeyContext {
  os: OS
  /** The focused window's app, or null without one. */
  app: string | null
  /** In a terminal view (.xterm), in any app. */
  inTerminal: boolean
  /** In an input, a textarea or contenteditable. */
  inTextField: boolean
  /**
   * Something on the way already handled the key (defaultPrevented):
   * CodeMirror's keymap, Spotlight's list.
   */
  handled: boolean
  /** In an open native dialog or a popup menu: only Global commands run. */
  inModal: boolean
  /** In the focused window's own element, not on the desktop or the Dock. */
  inFocusedWindow: boolean
  /** Pressed with AltGr, which types characters on many layouts. */
  altGraph: boolean
}

/**
 * The commands key may run in ctx, the focused app's and the focused
 * terminal view's before Global. holders gives the commands bound to a key.
 */
export function candidates(
  key: string,
  ctx: KeyContext,
  holders: (key: string) => CommandDef[],
): CommandDef[] {
  // AltGr reaches the page as Ctrl+Alt on Windows; the character is the point.
  if (ctx.altGraph) return []
  // CodeMirror's own keys win over Davish's, as Spotlight's ⌘↑ does.
  if (ctx.handled) return []
  const c = parseKey(key)
  if (!c) return []
  const bare = !c.cmd && !c.ctrl && !c.alt
  // Typing and deleting text in a field keeps working.
  if (ctx.inTextField && (bare || editsText(key, ctx.os))) return []

  const mine: CommandDef[] = []
  const global: CommandDef[] = []
  for (const cmd of holders(key)) {
    // A dialog or menu is modal: the app behind it is not what the key is for.
    if (ctx.inModal && cmd.group !== 'global') continue
    // Delete or F2 on a desktop icon is not for the focused window's files.
    if (bare && !ctx.inFocusedWindow && cmd.group !== 'global') continue
    if (ctx.inTextField && cmd.whileTyping === false) continue
    // Inside a terminal, the rest goes to the shell; ⌘ never does.
    if (ctx.inTerminal && !c.cmd && cmd.group !== 'terminal' && !cmd.overTerminal) continue
    // Copy and paste act on the terminal view; elsewhere the key is the field's.
    if (cmd.scope === 'terminal' && !ctx.inTerminal) continue
    if ((ctx.app !== null && cmd.group === ctx.app) || cmd.scope === 'terminal') mine.push(cmd)
    else if (cmd.group === 'global') global.push(cmd)
  }
  return [...mine, ...global]
}
