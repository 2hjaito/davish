<script lang="ts">
  import { untrack } from 'svelte'
  import type { HTMLInputAttributes } from 'svelte/elements'

  import { SuggestList, type Suggestions } from './suggest.svelte'

  // A text field with suggestions listed under it as soon as it is clicked,
  // all of them until the user types (see suggest.svelte.ts for why this is
  // not a <datalist>). Typing and ↓ open the list too; ↑↓ and Enter pick one,
  // Escape closes it. Focus alone does not: autofocus, or the focus a closing
  // dialog gives back, would pop it open unasked.
  interface Props extends Omit<HTMLInputAttributes, 'value' | 'list' | 'type' | 'role'> {
    value: string
    /** The suggestions, when known up front; changes show at once. */
    options?: Suggestions
    /** Loads the suggestions each time the list opens, in place of options. */
    load?: () => Promise<Suggestions>
    /** What load answers for, such as a kind of source; an answer for an older key is dropped. */
    key?: string
    /** Shown while load runs with nothing to show yet. */
    loadingText?: string
  }

  let {
    value = $bindable(''),
    options,
    load,
    key = '',
    loadingText = '',
    onclick,
    oninput,
    onblur,
    onkeydown,
    ...rest
  }: Props = $props()

  const list = new SuggestList({
    value: () => value,
    options: () => options,
    key: () => key,
  })
  const listId = $props.id()
  // The top layer puts the list above windows and modal dialogs alike and
  // keeps it out of their clipping. Without it (Safari before 17, older
  // WebKitGTK) the list is placed by hand in the same host.
  const topLayer =
    typeof HTMLElement !== 'undefined' && Object.hasOwn(HTMLElement.prototype, 'popover')

  let input = $state<HTMLInputElement>()
  let box = $state<HTMLElement>()
  /** Where the list goes, in viewport coordinates, and the field's font. */
  let at = $state<{
    left: number
    top?: number
    bottom?: number
    width: number
    height: number
    font: string
    size: string
  }>()
  /** Without the top layer: how far the host moves fixed elements. */
  let shift = $state({ x: 0, y: 0 })

  const shown = $derived(list.open && !!at && (list.items.length > 0 || list.loading))

  function place() {
    if (!input) return
    const r = input.getBoundingClientRect()
    const css = getComputedStyle(input)
    const below = window.innerHeight - r.bottom - 12
    const above = r.top - 12
    const up = below < 140 && above > below
    at = {
      left: r.left,
      width: r.width,
      height: Math.min(280, up ? above : below),
      font: css.fontFamily,
      size: css.fontSize,
      ...(up ? { bottom: window.innerHeight - r.top + 4 } : { top: r.bottom + 4 }),
    }
  }

  function open() {
    place()
    void list.show(load)
  }

  function pick(v: string) {
    value = v
    list.close()
  }

  /**
   * Moves the list out of the field's parent, which may be a <label> that
   * would otherwise name the field with the list's text, into the modal
   * dialog the field is in (outside it, the list would be inert) or <body>.
   */
  function float(node: HTMLElement) {
    ;(input?.closest('dialog') ?? document.body).append(node)
    if (topLayer) {
      node.popover = 'manual'
      node.showPopover()
    }
    return { destroy: () => node.remove() }
  }

  // Without the top layer, a host with a filter or transform (the glass
  // dialog) places fixed elements from its own corner: measure and correct.
  $effect(() => {
    if (topLayer || !box || !at) return
    const r = box.getBoundingClientRect()
    const s = untrack(() => shift)
    const dx = r.left - (at.left - s.x)
    const dy = at.top !== undefined ? r.top - (at.top - s.y) : s.y
    shift = { x: dx, y: dy }
  })

  $effect(() => {
    if (shown && list.active >= 0)
      document.getElementById(`${listId}-${list.active}`)?.scrollIntoView({ block: 'nearest' })
  })

  // A scrolling dialog or window moves the field: the list follows.
  $effect(() => {
    if (!list.open) return
    const follow = (e: Event) => e.target !== box && place()
    window.addEventListener('scroll', follow, { capture: true, passive: true })
    return () => window.removeEventListener('scroll', follow, { capture: true })
  })
</script>

<svelte:window onresize={() => list.open && place()} onblur={() => list.close()} />

<input
  {...rest}
  bind:this={input}
  bind:value
  type="text"
  role="combobox"
  autocomplete={rest.autocomplete ?? 'off'}
  aria-autocomplete="list"
  aria-expanded={shown}
  aria-controls="{listId}-list"
  aria-activedescendant={shown && list.active >= 0 ? `${listId}-${list.active}` : undefined}
  onclick={(e) => {
    if (!list.open) open()
    onclick?.(e)
  }}
  oninput={(e) => {
    if (!list.open) place()
    list.edit(load)
    oninput?.(e)
  }}
  onblur={(e) => {
    list.close()
    onblur?.(e)
  }}
  onkeydown={(e) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (!list.open) open()
      else list.move(e.key === 'ArrowDown' ? 1 : -1)
      return
    }
    if (e.key === 'Enter') {
      // A suggestion moved to with the arrows is taken; otherwise Enter
      // goes to the form or the field's own handler, as before.
      const chosen = list.chosen
      if (chosen !== undefined) {
        e.preventDefault()
        pick(chosen)
        return
      }
      list.close()
    } else if (e.key === 'Escape' && shown) {
      // Not the dialog's Escape: only the list closes.
      e.preventDefault()
      e.stopPropagation()
      list.close()
      return
    } else if (e.key === 'Tab') list.close()
    onkeydown?.(e)
  }}
/>

{#if shown && at}
  <!-- mousedown would move the focus out of the field and close the list
       before the click picks a suggestion. -->
  <div
    bind:this={box}
    use:float
    id="{listId}-list"
    class="suggestions glass glass-strong"
    role="listbox"
    tabindex="-1"
    aria-label={rest['aria-label'] ?? undefined}
    style:left="{at.left - shift.x}px"
    style:top={at.top !== undefined ? `${at.top - shift.y}px` : undefined}
    style:bottom={at.bottom !== undefined ? `${at.bottom}px` : undefined}
    style:min-width="{at.width}px"
    style:max-width="{Math.max(420, at.width)}px"
    style:max-height="{at.height}px"
    style:--suggest-font={at.font}
    style:--suggest-size={at.size}
    onmousedown={(e) => e.preventDefault()}
  >
    {#each list.items as s, i (s.value)}
      <!-- The keys are the field's: a combobox points at its option. -->
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <div
        id="{listId}-{i}"
        role="option"
        tabindex="-1"
        aria-selected={i === list.active}
        class="option"
        class:active={i === list.active}
        class:current={s.value === value}
        title={s.label ? `${s.value} · ${s.label}` : s.value}
        onclick={() => pick(s.value)}
      >
        <span class="value">{s.value}</span>
        {#if s.label}<span class="label">{s.label}</span>{/if}
      </div>
    {:else}
      <div class="loading" role="presentation">{loadingText}</div>
    {/each}
  </div>
{/if}

<style>
  /* The UA's popover box (centered, bordered, Canvas colors) is reset;
     the list looks like the app's menus. */
  .suggestions {
    position: fixed;
    inset: auto;
    z-index: 3000;
    margin: 0;
    padding: 5px;
    overflow-y: auto;
    border-radius: var(--menu-radius);
    background: var(--glass-bg-menu);
    color: var(--fg);
    font-family: var(--font-ui);
    font-size: var(--text-sm);
  }

  .option {
    display: flex;
    align-items: baseline;
    gap: 16px;
    padding: 4px 10px;
    border-radius: var(--item-radius);
    cursor: default;
  }

  .value {
    flex: 1 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--suggest-font);
    font-size: var(--suggest-size);
  }

  .label {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .current .value {
    font-weight: 600;
  }

  .option:hover,
  .option.active {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .option:hover .label,
  .option.active .label {
    color: inherit;
    opacity: 0.8;
  }

  .loading {
    padding: 4px 10px;
    color: var(--fg-muted);
  }
</style>
