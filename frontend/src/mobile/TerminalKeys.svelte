<script lang="ts">
  import { t } from '../lib/i18n'
  import { activeInput, ctrlKeyOf, EXTRA_KEYS, type ExtraKey, keydown, typeText } from './keys'

  let row = $state<HTMLElement>()
  /** Ctrl waits for the next character typed on the phone's keyboard. */
  let ctrl = $state(false)

  const screen = () => row?.closest<HTMLElement>('.screen') ?? null

  function press(k: ExtraKey) {
    if (k.kind === 'ctrl') {
      ctrl = !ctrl
      return
    }
    const root = screen()
    const input = root && activeInput(root)
    if (!input) return
    input.focus()
    if (k.kind === 'text') typeText(input, k.text)
    else input.dispatchEvent(keydown(k.key, k.keyCode))
  }

  // The next character typed becomes Ctrl with it (Ctrl and c is ^C). A
  // phone keyboard types through beforeinput, a hardware one through keydown;
  // whichever comes first is taken.
  $effect(() => {
    const root = screen()
    if (!ctrl || !root) return
    const isTerm = (t: EventTarget | null): t is HTMLTextAreaElement =>
      t instanceof HTMLTextAreaElement && t.matches('.xterm-helper-textarea')
    const send = (target: HTMLTextAreaElement, ch: string, e: Event): boolean => {
      const k = ctrlKeyOf(ch)
      if (!k) return false
      e.preventDefault()
      e.stopImmediatePropagation()
      ctrl = false
      target.dispatchEvent(keydown(k.key, k.keyCode, true))
      return true
    }
    const onInput = (e: Event) => {
      const data = (e as InputEvent).data
      if (isTerm(e.target) && data) send(e.target, data, e)
    }
    const onKey = (e: KeyboardEvent) => {
      if (isTerm(e.target) && e.isTrusted && !e.ctrlKey && e.key.length === 1)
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
  {#each EXTRA_KEYS as k (k.label)}
    <button
      class:on={k.kind === 'ctrl' && ctrl}
      aria-pressed={k.kind === 'ctrl' ? ctrl : undefined}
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

  button:active,
  button.on {
    background: var(--accent);
    color: var(--fg-on-accent);
  }
</style>
