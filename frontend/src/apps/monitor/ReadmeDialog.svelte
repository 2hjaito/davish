<script lang="ts">
  import { untrack } from 'svelte'

  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import { saveTextFile } from '../../lib/api/savefile'
  import { t } from '../../lib/i18n'
  import { servers } from '../../lib/stores/servers.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { renderReadme } from './readme'
  import { collectReadme } from './readmeCollect'

  interface Props {
    serverID: string
    open: boolean
    onclose: () => void
  }

  let { serverID, open, onclose }: Props = $props()

  const r = t.monitor.readme

  let text = $state('')
  let busy = $state(false)
  let note = $state('')
  let error = $state('')

  const server = $derived(servers.list.find((s) => s.id === serverID))

  // Read again each time it opens: the README is of the server as it is now.
  $effect(() => {
    if (open) untrack(() => void build())
  })

  async function build() {
    const s = server
    if (!s) return
    busy = true
    note = ''
    error = ''
    try {
      text = renderReadme(await collectReadme(serverID, s), r.words)
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }

  async function copy() {
    note = (await copyText(text)) ? r.copied : r.copyFailed
  }

  async function save() {
    const name = `${(server?.name ?? 'server').replace(/[^\w.-]+/g, '-')}-README.md`
    try {
      const path = await saveTextFile(name, r.saveTitle, text)
      if (path) note = r.saved(path)
    } catch (e) {
      error = toUserError(e).message
    }
  }
</script>

<Dialog {open} title={r.title(server?.name ?? '')} width={640} {onclose}>
  <p class="muted small">{r.intro}</p>
  {#if busy}
    <p class="muted">{r.reading}</p>
  {:else if text}
    <pre class="readme">{text}</pre>
  {/if}
  {#if note}<p class="muted small" role="status">{note}</p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#snippet footer()}
    <button type="button" class="btn" disabled={busy} onclick={() => void build()}>{r.again}</button
    >
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={onclose}>{t.help.close}</button>
    <button type="button" class="btn" disabled={busy || !text} onclick={() => void copy()}
      >{r.copy}</button
    >
    <button
      type="button"
      class="btn btn-primary"
      disabled={busy || !text}
      onclick={() => void save()}>{r.save}</button
    >
  {/snippet}
</Dialog>

<style>
  p {
    margin: 0 0 10px;
    line-height: 1.45;
  }

  .muted {
    color: var(--fg-muted);
  }

  .small {
    font-size: var(--text-sm);
  }

  .error {
    color: var(--danger);
  }

  /* The Markdown as it will be saved, so what is copied is what is seen. */
  .readme {
    margin: 0 0 10px;
    padding: 10px 12px;
    max-height: 52vh;
    overflow: auto;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
    word-break: break-word;
    -webkit-user-select: text;
    user-select: text;
  }

  .spacer {
    flex: 1;
  }
</style>
