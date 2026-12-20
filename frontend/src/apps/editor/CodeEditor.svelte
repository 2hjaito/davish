<script lang="ts">
  import { closeBrackets } from '@codemirror/autocomplete'
  import { history } from '@codemirror/commands'
  import { bracketMatching, indentOnInput } from '@codemirror/language'
  import { highlightSelectionMatches, openSearchPanel } from '@codemirror/search'
  import { Compartment, EditorState, Prec } from '@codemirror/state'
  import {
    drawSelection,
    EditorView,
    highlightActiveLine,
    highlightSpecialChars,
    keymap,
  } from '@codemirror/view'
  import { onMount, untrack } from 'svelte'

  import { t } from '../../lib/i18n'
  import { resolveCommand } from '../../lib/keys/handlers.svelte'
  import { settings } from '../../lib/stores/settings.svelte'
  import { editorKeymap } from './keymap'
  import type { LanguageId } from './languages'
  import { gutterExtension, indentExtension, whitespaceExtension, wrapExtension } from './options'
  import { highlighting, languageSupport } from './syntax'

  interface Props {
    /** The text it starts with; later edits stay inside the editor. */
    doc: string
    language: LanguageId
    readOnly?: boolean
    /** Line to put the cursor on when opening, 1-based. */
    line?: number
    /** Called on every edit and cursor move. */
    onchange?: (info: { text: () => string; line: number; col: number; edited: boolean }) => void
  }

  let { doc, language, readOnly = false, line, onchange }: Props = $props()

  let host: HTMLDivElement
  let view: EditorView | undefined
  const lang = new Compartment()
  const ro = new Compartment()
  const wrap = new Compartment()
  const gutter = new Compartment()
  const marks = new Compartment()
  const indent = new Compartment()

  // Colors and sizes from tokens.css; CodeMirror injects this as a scoped style.
  const theme = EditorView.theme({
    '&': {
      height: '100%',
      fontSize: 'var(--editor-font-size, var(--text-sm))',
      color: 'var(--fg)',
      backgroundColor: 'transparent',
    },
    '.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: '1.55' },
    '.cm-content': { caretColor: 'var(--accent)', padding: '6px 0' },
    '&.cm-focused': { outline: 'none' },
    // The gutter stays put while long lines scroll sideways under it. Its
    // own background hides them; --content-bg is 90% opaque, so an inset
    // shadow lays it a second time, as Docker's sticky header does.
    '.cm-gutters': {
      background: 'var(--content-bg)',
      boxShadow: 'inset 0 0 0 99em var(--content-bg)',
      color: 'var(--editor-gutter-fg)',
      border: 'none',
      paddingLeft: '6px',
    },
    '.cm-activeLine': { backgroundColor: 'var(--editor-active-line)' },
    '.cm-activeLineGutter': { backgroundColor: 'transparent', color: 'var(--fg-muted)' },
    '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection': {
      backgroundColor: 'var(--editor-selection)',
    },
    '.cm-selectionMatch, .cm-searchMatch': { backgroundColor: 'var(--editor-match)' },
    '.cm-cursor': { borderLeftColor: 'var(--accent)' },
    '.cm-panels': {
      backgroundColor: 'var(--content-bg)',
      color: 'var(--fg)',
      borderBottom: '1px solid var(--divider-soft)',
    },
    '.cm-panel.cm-search': { fontFamily: 'var(--font-ui)', fontSize: 'var(--text-sm)' },
    // CodeMirror sizes these at 70-80% of the panel, which left the search
    // field around 9px (#202); they take the UI size instead.
    '.cm-panel.cm-search label, .cm-panel.cm-search .cm-textfield, .cm-panel.cm-search .cm-button':
      { fontSize: 'var(--text-sm)' },
    '.cm-panel.cm-search .cm-textfield': { padding: '3px 7px', minWidth: '180px' },
    '.cm-panel.cm-search .cm-button': { padding: '3px 10px' },
    '.cm-panel.cm-search input[type=checkbox]': { margin: '0 5px 0 8px', verticalAlign: '-2px' },
    '.cm-panel.cm-search [name=close]': { fontSize: '18px', padding: '2px 6px' },
    '.cm-textfield, .cm-button': {
      borderRadius: 'var(--control-radius)',
      border: '1px solid var(--divider)',
      backgroundImage: 'none',
      backgroundColor: 'var(--content-bg)',
    },
  })

  function report(v: EditorView, edited: boolean) {
    const head = v.state.selection.main.head
    const l = v.state.doc.lineAt(head)
    onchange?.({
      text: () => v.state.doc.toString(),
      line: l.number,
      col: head - l.from + 1,
      edited,
    })
  }

  onMount(() => {
    const v = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: untrack(() => doc),
        extensions: [
          EditorState.phrases.of(t.editor.phrases),
          gutter.of(untrack(() => gutterExtension(settings.editorLineNumbers))),
          wrap.of(untrack(() => wrapExtension(settings.editorWrap))),
          marks.of(untrack(() => whitespaceExtension(settings.editorWhitespace))),
          indent.of(untrack(() => indentExtension(settings.editorIndent))),
          highlightSpecialChars(),
          history(),
          drawSelection(),
          indentOnInput(),
          bracketMatching(),
          closeBrackets(),
          highlightActiveLine(),
          highlightSelectionMatches(),
          // The Editor's commands (Save, Find) run here, before CodeMirror's
          // keys and the browser's. Any other key goes to CodeMirror's keymap;
          // what it handles is prevented, so Desktop's dispatcher leaves it
          // alone, and what it does not reaches Global commands there.
          Prec.highest(
            EditorView.domEventHandlers({
              keydown: (e) => {
                const r = resolveCommand(e)
                if (r?.command.group !== 'editor') return false
                e.preventDefault()
                r.run()
                return true
              },
            }),
          ),
          keymap.of(editorKeymap),
          highlighting,
          theme,
          lang.of(languageSupport(untrack(() => language))),
          ro.of(EditorState.readOnly.of(untrack(() => readOnly))),
          EditorView.updateListener.of((u) => {
            if (u.docChanged || u.selectionSet) report(u.view, u.docChanged)
          }),
        ],
      }),
    })
    view = v
    const start = untrack(() => line)
    if (start && start <= v.state.doc.lines) {
      const at = v.state.doc.line(start).from
      v.dispatch({ selection: { anchor: at }, scrollIntoView: true })
    }
    report(v, false)
    v.focus()
    return () => v.destroy()
  })

  $effect(() => {
    const ext = languageSupport(language)
    view?.dispatch({ effects: lang.reconfigure(ext) })
  })

  $effect(() => {
    const value = readOnly
    view?.dispatch({ effects: ro.reconfigure(EditorState.readOnly.of(value)) })
  })

  $effect(() => {
    const on = settings.editorLineNumbers
    view?.dispatch({ effects: gutter.reconfigure(gutterExtension(on)) })
  })

  $effect(() => {
    const on = settings.editorWrap
    view?.dispatch({ effects: wrap.reconfigure(wrapExtension(on)) })
  })

  $effect(() => {
    const on = settings.editorWhitespace
    view?.dispatch({ effects: marks.reconfigure(whitespaceExtension(on)) })
  })

  $effect(() => {
    const i = settings.editorIndent
    view?.dispatch({ effects: indent.reconfigure(indentExtension(i)) })
  })

  // The size comes through a CSS variable, which CodeMirror does not see
  // change: measure again so the cursor and the lines stay where the text is.
  $effect(() => {
    void settings.editorFontSize
    view?.requestMeasure()
  })

  /** Moves the cursor to a 1-based line and shows it. */
  export function goToLine(n: number) {
    if (!view || n < 1 || n > view.state.doc.lines) return
    view.dispatch({ selection: { anchor: view.state.doc.line(n).from }, scrollIntoView: true })
    view.focus()
  }

  /** The current text, edits included. */
  export function getText(): string {
    return view?.state.doc.toString() ?? ''
  }

  export function focus() {
    view?.focus()
  }

  /** Opens the search panel, or selects its field when it is open. */
  export function find() {
    if (view) openSearchPanel(view)
  }
</script>

<div
  dir="ltr"
  class="code"
  bind:this={host}
  style:--editor-font-size="{settings.editorFontSize}px"
></div>

<style>
  .code {
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }

  .code :global(.cm-editor) {
    height: 100%;
  }
</style>
