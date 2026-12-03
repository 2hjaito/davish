// The keys CodeMirror handles in the Editor, apart from the component so
// a test can hold lib/keys/editorKeys.ts to them. Find is a command
// (editor.find): without Mod-f here, a Find moved to other keys does not
// leave ⌘F opening the search panel.
import { closeBracketsKeymap } from '@codemirror/autocomplete'
import { defaultKeymap, historyKeymap, indentWithTab } from '@codemirror/commands'
import { searchKeymap } from '@codemirror/search'
import type { KeyBinding } from '@codemirror/view'

export const editorKeymap: readonly KeyBinding[] = [
  ...closeBracketsKeymap,
  ...defaultKeymap,
  ...searchKeymap.filter((b) => b.key !== 'Mod-f'),
  ...historyKeymap,
  indentWithTab,
]
