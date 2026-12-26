<script lang="ts">
  import { readClipboard } from '../lib/api/clipboard'
  import { t } from '../lib/i18n'
  import { settings } from '../lib/stores/settings.svelte'
  import Icon from '../lib/ui/Icon.svelte'
  import {
    activeInput,
    ctrlKeyOf,
    type ExtraKey,
    keydown,
    KEYS_CHANGED,
    keysSpec,
    type Modifier,
    type ModState,
    nextFontSize,
    parseKeys,
    pasteText,
    tapModifier,
    typeText,
  } from './keys'

  let row = $state<HTMLElement>()
  // The row as set in Settings → Terminal (mobile/keys.ts), again when it
  // changes there: a Terminal stays open behind Settings.
  let keys = $state(parseKeys(keysSpec()))
  $effect(() => {
    const reload = () => (keys = parseKeys(keysSpec()))
    window.addEventListener(KEYS_CHANGED, reload)
    return () => window.removeEventListener(KEYS_CHANGED, reload)
  })
  /** Ctrl and Alt: off, for the next key, or locked on by a double tap. */
  let mods = $state<Record<Modifier, ModState>>({ ctrl: 'off', alt: 'off' })
  const lastTap: Record<Modifier, number> = { ctrl: 0, alt: 0 }
  const DOUBLE_TAP_MS = 350

  const screen = () => row?.closest<HTMLElement>('.screen') ?? null

  /**
   * Opens the Terminal's list of saved commands, the one ⌘ menu and ; open
   * on the desktop: a command is typed at the prompt, never run, and its
   * {{placeholders}} are asked first. The event goes to the terminal on screen.
   */
  function snippets() {
    const root = screen()
    const input = root && activeInput(root)
    input?.dispatchEvent(new CustomEvent('mobilesnippets', { bubbles: true }))
  }
  const anyMod = $derived(mods.ctrl !== 'off' || mods.alt !== 'off')

  /** A key was sent: a modifier on for one key goes off; a locked one stays. */
  function used() {
    for (const m of ['ctrl', 'alt'] as const) if (mods[m] === 'once') mods[m] = 'off'
  }

  function press(k: ExtraKey) {
    if (k.kind === 'mod') {
      const now = Date.now()
      mods[k.mod] = tapModifier(mods[k.mod], now - lastTap[k.mod] < DOUBLE_TAP_MS)
      lastTap[k.mod] = now
      return
    }
    const root = screen()
    const input = root && activeInput(root)
    if (!input) return
    input.focus()
    if (k.kind === 'action') {
      if (k.action === 'paste') void readClipboard().then((text) => pasteText(input, text))
      else settings.set('terminalFontSize', nextFontSize(settings.terminalFontSize, k.action))
      return
    }
    const ctrl = mods.ctrl !== 'off'
    const alt = mods.alt !== 'off'
    if (k.kind === 'key') input.dispatchEvent(keydown(k.key, k.keyCode, ctrl, alt))
    else if (k.text.length === 1 && (ctrl || alt)) sendChar(input, k.text)
    else typeText(input, k.text)
    used()
  }

  /** One character with the modifiers on: Ctrl and c is ^C, Alt and b is Esc b. */
  function sendChar(target: HTMLTextAreaElement, ch: string): boolean {
    const ctrl = mods.ctrl !== 'off'
    if (ctrl) {
      const k = ctrlKeyOf(ch)
      if (!k) return false
      target.dispatchEvent(keydown(k.key, k.keyCode, true, mods.alt !== 'off'))
    } else {
      typeText(target, '\x1b' + ch)
    }
    return true
  }

  // With a modifier on, the next character typed on the phone's keyboard
  // takes it. A phone keyboard types through beforeinput, a hardware one
  // through keydown; whichever comes first is taken.
  $effect(() => {
    const root = screen()
    if (!anyMod || !root) return
    const isTerm = (t: EventTarget | null): t is HTMLTextAreaElement =>
      t instanceof HTMLTextAreaElement && t.matches('.xterm-helper-textarea')
    const send = (target: HTMLTextAreaElement, ch: string, e: Event) => {
      if (ch.length !== 1) return
      e.preventDefault()
      e.stopImmediatePropagation()
      if (sendChar(target, ch)) used()
    }
    const onInput = (e: Event) => {
      const data = (e as InputEvent).data
      if (isTerm(e.target) && data) send(e.target, data, e)
    }
    const onKey = (e: KeyboardEvent) => {
      if (isTerm(e.target) && e.isTrusted && !e.ctrlKey && !e.altKey && e.key.length === 1)
        send(e.target, e.key, e)
    }
    root.addEventListener('beforeinput', onInput, true)
    root.addEventListener('keydown', onKey, true)
    return () => {
      root.removeEventListener('beforeinput', onInput, true)
      root.removeEventListener('keydown', onKey, true)
    }
  })
</script>

<!-- Keys a phone's keyboard lacks. Pressing one keeps the keyboard up: the
     terminal keeps the focus. -->
<div class="keys" bind:this={row} role="toolbar" aria-label={t.mobile.terminalKeys}>
  <button
    class="saved"
    aria-label={t.snippets.pickTitle}
    title={t.snippets.pickTitle}
    onpointerdown={(e) => e.preventDefault()}
    onclick={snippets}
  >
    <Icon name="zap" size={16} />
  </button>
  {#each keys as k (k.label)}
    <button
      class:on={k.kind === 'mod' && mods[k.mod] !== 'off'}
      class:locked={k.kind === 'mod' && mods[k.mod] === 'locked'}
      aria-pressed={k.kind === 'mod' ? mods[k.mod] !== 'off' : undefined}
      onpointerdown={(e) => e.preventDefault()}
      onclick={() => press(k)}>{k.label}</button
    >
  {/each}
</div>

<style>
  .keys {
    flex: none;
    display: flex;
    gap: 6px;
    padding: 6px 8px;
    overflow-x: auto;
    scrollbar-width: none;
    border-top: 1px solid var(--glass-dark-border);
  }

  .keys::-webkit-scrollbar {
    display: none;
  }

  button {
    flex: none;
    min-width: 40px;
    height: 36px;
    padding: 0 10px;
    border: 0;
    border-radius: 9px;
    background: var(--glass-dark-bg);
    color: var(--fg-on-dark);
    font: 500 var(--text-lg) var(--font-mono);
    -webkit-tap-highlight-color: transparent;
  }

  /* Lower keys when the screen is short (on its side, keyboard up). */
  @media (max-height: 300px) {
    .keys {
      padding: 3px 8px;
    }

    button {
      height: 30px;
    }
  }

  button:active,
  button.on {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .saved {
    display: flex;
    align-items: center;
    justify-content: center;
  }

  /* Locked by a double tap: underlined, as a phone keyboard's caps lock. */
  button.locked {
    text-decoration: underline;
    text-underline-offset: 4px;
  }
</style>
