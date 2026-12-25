<script lang="ts">
  import { t } from '../../lib/i18n'
  import { terminalTabs, type OpenTab } from '../../lib/stores/terminalTabs.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { wm } from '../../lib/wm/windowManager.svelte'

  interface Props {
    /** The server that refused the session; the dialog is closed while null. */
    serverID: string | null
    /** The tab waiting for a session, left out of the list. */
    waiting: { windowId: string; tabId: number } | null
    /** Tries the waiting tab again, after a tab was closed or on Try again. */
    onretry: () => void
    onclose: () => void
  }

  let { serverID, waiting, onretry, onclose }: Props = $props()
  const l = t.terminal.limit

  const open = $derived(
    serverID
      ? terminalTabs
          .of(serverID)
          .filter((x) => !(x.windowId === waiting?.windowId && x.tabId === waiting?.tabId))
      : [],
  )
  /** Windows with more than one Terminal of the server get their title beside each tab. */
  const severalWindows = $derived(new Set(open.map((x) => x.windowId)).size > 1)
  let closing = $state<string | null>(null)

  const key = (x: OpenTab) => `${x.windowId}:${x.tabId}`

  async function close(x: OpenTab) {
    closing = key(x)
    try {
      await terminalTabs.close(x)
      // sshd frees the session a moment after the channel closes.
      await new Promise((r) => setTimeout(r, 300))
      onretry()
    } finally {
      closing = null
    }
  }
</script>

<Dialog open={serverID !== null} title={l.title} width={480} {onclose}>
  <p>{l.body}</p>
  {#if open.length > 0}
    <ul aria-label={l.list} tabindex="-1">
      {#each open as x (key(x))}
        <li>
          <span class="label" title={x.label}>{x.label}</span>
          {#if severalWindows}
            <span class="win">{wm.windows.find((w) => w.id === x.windowId)?.title ?? ''}</span>
          {/if}
          <button
            type="button"
            class="btn btn-sm"
            disabled={closing !== null}
            onclick={() => void close(x)}>{l.close}</button
          >
        </li>
      {/each}
    </ul>
    <p class="hint">{l.closeHint}</p>
  {:else}
    <p class="hint">{l.none}</p>
  {/if}
  <p class="hint">{l.others}</p>

  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={onclose}>{l.notNow}</button>
    <!-- svelte-ignore a11y_autofocus -->
    <button
      type="button"
      class="btn btn-primary"
      autofocus
      disabled={closing !== null}
      onclick={onretry}>{l.retry}</button
    >
  {/snippet}
</Dialog>

<style>
  p {
    margin: 0 0 10px;
  }

  ul {
    display: flex;
    flex-direction: column;
    gap: 4px;
    max-height: 240px;
    margin: 0 0 10px;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    padding: 5px 6px 5px 10px;
    border-radius: 8px;
    background: var(--fill-soft);
  }

  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .win {
    flex: none;
    color: var(--fg-subtle);
    font-size: var(--text-xs);
  }

  .hint {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }

  .spacer {
    flex: 1;
  }
</style>
