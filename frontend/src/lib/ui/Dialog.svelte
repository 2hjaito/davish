<script lang="ts">
  import type { Snippet } from 'svelte'

  import { t } from '../i18n'
  import { claimBack } from './backStack'

  interface Props {
    open: boolean
    title: string
    onclose: () => void
    width?: number
    children: Snippet
    footer?: Snippet
  }

  let { open, title, onclose, width = 420, children, footer }: Props = $props()

  let el = $state<HTMLDialogElement>()

  // The native modal dialog traps focus, sits above every window and closes
  // on Esc, so none of that is reimplemented here.
  $effect(() => {
    if (!el) return
    if (open && !el.open) el.showModal()
    if (!open && el.open) el.close()
  })
  // Android's Back closes it, as Esc does (backStack.ts).
  $effect(() => {
    if (import.meta.env.MODE === 'mobile' && open && el) return claimBack(el, () => onclose(), true)
  })
</script>

<dialog
  bind:this={el}
  class="dialog glass glass-strong"
  style:width="{width}px"
  aria-label={title}
  oncancel={(e) => {
    e.preventDefault()
    onclose()
  }}
>
  {#if open}
    {#if import.meta.env.MODE === 'mobile'}
      <!-- A phone has no window lights: Close is a word on the top left, as
           on an iOS sheet, and the title sits under it, large and left,
           with the whole width to wrap in. -->
      <h2>
        <button type="button" class="close-text" onclick={() => onclose()}>{t.window.close}</button>
        <span class="title">{title}</span>
      </h2>
    {:else}
      <h2><span>{title}</span></h2>
    {/if}
    <div class="body">{@render children()}</div>
    {#if footer}<div class="footer">{@render footer()}</div>{/if}
    <!-- The window's own close light: every dialog closes from here, as
         with Esc. Last in the markup, so the first field keeps the focus.
         Written out, so the phone build keeps only its Close word. -->
    {#if import.meta.env.MODE !== 'mobile'}
      <button type="button" class="close" aria-label={t.window.close} onclick={() => onclose()}>
        <svg viewBox="0 0 85.4 85.4" aria-hidden="true">
          <circle class="ring" cx="42.7" cy="42.7" r="42.7" />
          <circle class="fill" cx="42.7" cy="42.7" r="39.1" />
          <path
            class="glyph"
            d="m22.5 57.8 35.3-35.3c1.4-1.4 3.6-1.4 5 0l.1.1c1.4 1.4 1.4 3.6 0 5l-35.3 35.3c-1.4 1.4-3.6 1.4-5 0l-.1-.1c-1.3-1.4-1.3-3.6 0-5zm5.1-35.3 35.3 35.3c1.4 1.4 1.4 3.6 0 5l-.1.1c-1.4 1.4-3.6 1.4-5 0l-35.3-35.3c-1.4-1.4-1.4-3.6 0-5l.1-.1c1.4-1.3 3.6-1.3 5 0z"
          />
        </svg>
      </button>
    {/if}
  {/if}
</dialog>

<style>
  .dialog {
    padding: 18px 20px 16px;
    border-radius: var(--menu-radius);
    color: var(--fg);
    max-height: calc(100vh - 80px);
    /* A phone is narrower than most dialogs: keep 12px of screen each side. */
    max-width: calc(100vw - 64px);
    overflow-y: auto;
  }

  .dialog[open] {
    animation: pop var(--dur) var(--ease-out);
  }

  .dialog::backdrop {
    background: var(--overlay);
  }

  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.96);
    }
  }

  /* A title bar like a window's: the red light on the left, the title in
     the middle, a rule under it, so the light reads as the close button. */
  .close {
    position: absolute;
    top: 8px;
    inset-inline-start: 10px;
    --ring: #e24b41;
    --fill: #ed6a5f;
    --glyph: #460804;
    flex: none;
    width: 12px;
    height: 12px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
  }

  .close:active {
    --ring: #a14239;
    --fill: #b15048;
    --glyph: #170101;
  }

  .close svg {
    display: block;
    width: 100%;
    height: 100%;
  }

  .ring {
    fill: var(--ring);
  }

  .fill {
    fill: var(--fill);
  }

  .glyph {
    fill: var(--glyph);
    opacity: 0;
    transition: opacity var(--dur-fast) var(--ease-out);
  }

  .close:hover .glyph,
  .close:focus-visible .glyph {
    opacity: 1;
  }

  /* A phone has no hover: the mark is always there, the target finger-sized. */
  .close-text {
    min-height: 44px;
    padding: 0 12px;
    border: 0;
    background: none;
    color: var(--accent);
    font-size: var(--text-md);
    font-weight: 400;
    white-space: nowrap;
  }

  h2 {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 28px;
    margin: -18px -20px 14px;
    padding: 0 36px;
    border-bottom: 1px solid var(--divider-soft);
    background: var(--content-bg);
    font-size: var(--text-sm);
    font-weight: 600;
  }

  /* A long title wraps between the close light's room on both sides,
     never under it and never cut. */
  h2 span {
    min-width: 0;
    text-align: center;
    overflow-wrap: anywhere;
    padding: 4px 0;
  }

  /* Close on its own row, then the title: never squeezed beside it. */
  :global([data-phone]) h2 {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    justify-content: flex-start;
    min-height: 0;
    padding: 0 4px 10px;
    font-size: var(--text-lg);
  }

  :global([data-phone]) h2 .title {
    padding: 2px 16px 0;
    text-align: left;
  }

  /* A label never breaks inside its button ("Save and / connect"); when a
     language's buttons do not fit one row, the row wraps instead. */
  .footer {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 18px;
  }

  .footer > :global(.btn) {
    white-space: nowrap;
  }
</style>
