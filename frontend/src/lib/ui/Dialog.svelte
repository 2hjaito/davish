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
    <h2>{title}</h2>
    <div class="body">{@render children()}</div>
    {#if footer}<div class="footer">{@render footer()}</div>{/if}
    <!-- The window's own close light: every dialog closes from here, as
         with Esc. Last in the markup, so the first field keeps the focus. -->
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
    top: calc((var(--window-titlebar-h) - 12px) / 2);
    inset-inline-start: 14px;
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
  :global([data-phone]) .close {
    top: 11px;
    width: 22px;
    height: 22px;
  }

  :global([data-phone]) .glyph {
    opacity: 1;
  }

  h2 {
    display: flex;
    align-items: center;
    justify-content: center;
    height: var(--window-titlebar-h);
    margin: -18px -20px 14px;
    padding: 0 44px;
    border-bottom: 1px solid var(--divider-soft);
    background: var(--content-bg);
    font-size: var(--text-md);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  :global([data-phone]) h2 {
    height: 44px;
    padding: 0 48px;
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
