<script lang="ts">
  import { toUserError } from '../../lib/api/errors'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { backend } from './backend'

  // A config file that lives only in the container, or that
  // nginx-proxy-manager writes, shown read-only (#370): an edit there would be
  // lost when the container is recreated or the manager rewrites it.
  interface Props {
    serverID: string
    container: string
    /** The file and the line to show; closed while null. */
    file: { path: string; line?: number } | null
    onclose: () => void
  }

  let { serverID, container, file, onclose }: Props = $props()

  let text = $state<string | null>(null)
  let error = $state('')
  let pre = $state<HTMLElement>()

  const lines = $derived(text === null ? [] : text.replace(/\n$/, '').split('\n'))

  $effect(() => {
    const f = file
    if (!f) return
    text = null
    error = ''
    backend.containerFile(serverID, container, f.path).then(
      (s) => {
        if (file === f) text = s
      },
      (e: unknown) => {
        if (file === f) error = toUserError(e).message
      },
    )
  })

  // The line asked for, in the middle of the view once the text is there.
  $effect(() => {
    if (lines.length > 0) pre?.querySelector('.at')?.scrollIntoView({ block: 'center' })
  })
</script>

<Dialog open={file !== null} title={file?.path ?? ''} width={680} {onclose}>
  <p class="note">{t.nginx.container.readOnly(container)}</p>
  {#if error}
    <p class="bad">{error}</p>
  {:else if text === null}
    <p class="note">{t.nginx.loading}</p>
  {:else}
    <!-- The container's file is shown as text only (.claude/docs/SECURITY.md). -->
    <pre class="code" bind:this={pre}>{#each lines as line, i (i)}<span
          class="line"
          class:at={i + 1 === file?.line}>{line}</span
        >{/each}</pre>
  {/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <!-- svelte-ignore a11y_autofocus -->
    <button type="button" class="btn" autofocus onclick={onclose}>{t.nginx.close}</button>
  {/snippet}
</Dialog>

<style>
  .note {
    margin: 0 0 10px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .bad {
    margin: 0;
    color: var(--danger);
  }

  .code {
    margin: 0;
    max-height: 60vh;
    overflow: auto;
    padding: 8px 0;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    line-height: 1.5;
    counter-reset: line;
    -webkit-user-select: text;
    user-select: text;
  }

  .line {
    display: block;
    padding-inline: 0 12px;
    white-space: pre;
  }

  .line::before {
    counter-increment: line;
    content: counter(line);
    display: inline-block;
    width: 3.5em;
    margin-inline-end: 12px;
    padding-inline-end: 8px;
    text-align: end;
    color: var(--fg-subtle);
    border-inline-end: 1px solid var(--divider-soft);
    -webkit-user-select: none;
    user-select: none;
  }

  .line.at {
    background: var(--accent-soft);
  }

  .spacer {
    flex: 1;
  }
</style>
