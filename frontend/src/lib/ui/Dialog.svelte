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
  style:width={import.meta.env.MODE === 'mobile' ? undefined : `${width}px`}
  aria-label={title}
  oncancel={(e) => {
    e.preventDefault()
    onclose()
  }}
>
  {#if open}
    {#if import.meta.env.MODE === 'mobile'}
      <!-- A phone: a sheet from the bottom, as iOS and Android show them,
           with a grabber, the title on the left and a round grey close
           mark on the right (Maps, App Store). -->
      <div class="grabber" aria-hidden="true"></div>
      <h2>
        <span class="title">{title}</span>
        <button type="button" class="close-x" aria-label={t.window.close} onclick={() => onclose()}>
          <svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2.5 2.5l7 7m0-7l-7 7" /></svg>
        </button>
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

  /* A phone: a bottom sheet across the screen, title left, close right. */
  :global([data-phone]) .dialog {
    width: 100%;
    max-width: 100%;
    max-height: 92vh;
    margin: auto 0 0;
    padding: 6px 16px calc(16px + var(--sab, 0px));
    border-radius: 14px 14px 0 0;
  }

  :global([data-phone]) .dialog[open] {
    animation: sheet var(--dur) var(--ease-out);
  }

  @keyframes sheet {
    from {
      opacity: 0;
      transform: translateY(40px);
    }
  }

  .grabber {
    width: 36px;
    height: 5px;
    margin: 0 auto 10px;
    border-radius: 3px;
    background: var(--divider);
  }

  :global([data-phone]) h2 {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    min-height: 0;
    margin: 0 0 14px;
    padding: 0;
    border-bottom: 0;
    background: none;
    font-size: var(--text-lg);
    font-weight: 700;
  }

  :global([data-phone]) h2 .title {
    padding: 3px 0 0;
    text-align: start;
  }

  .close-x {
    position: relative;
    flex: none;
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--fill-soft);
    color: var(--fg-muted);
  }

  /* A 44pt target around the 30pt mark. */
  .close-x::after {
    content: '';
    position: absolute;
    inset: -7px;
  }

  .close-x svg {
    width: 12px;
    height: 12px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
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
