// A command Davish types at the prompt for the user to read and confirm
// with Enter (Run in Terminal, Edit with sudo, a Docker line...). It often
// holds a file or folder name, and a name can hold keystrokes: Ctrl-U erases
// the line already typed, a new line or Ctrl-M presses Enter before the user
// has read it, and ESC [ 2 0 1 ~ ends a bracketed paste early. So a line with
// any control character is not typed at all. The user's own saved commands
// are the exception (mayType): they are typed as the user wrote them.

// C0 (which holds Tab, new line, Enter and ESC), DEL and C1.
// eslint-disable-next-line no-control-regex -- the control characters are the point
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/

/** Whether input can be typed for the user to confirm: no control character in it. */
export const isTypable = (input: string): boolean => !CONTROL.test(input)

/**
 * Whether a tab may type input. The user's own text (own: a saved command,
 * which may hold several lines) is typed as written; anything Davish built
 * must pass isTypable.
 */
export const mayType = (input: string, own = false): boolean => own || isTypable(input)

/**
 * Whether text holds a line break, so typing it may run what follows the
 * break in a shell without bracketed paste: it is shown first.
 */
export const multiline = (text: string): boolean => /[\r\n]/.test(text)
