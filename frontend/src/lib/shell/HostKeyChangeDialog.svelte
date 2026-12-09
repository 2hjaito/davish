<script lang="ts">
  // A server's host key no longer matches the pinned one (issue #447). The
  // person sees both fingerprints, what is removed and what is added, and
  // types the host name before anything changes. Cancel is the default.
  import { toUserError } from '../api/errors'
  import { hostKeyChange, replaceHostKey, type HostKeyChange } from '../api/hostkeys'
  import { t } from '../i18n'
  import Dialog from '../ui/Dialog.svelte'

  let { serverID, name, onclose }: { serverID: string; name: string; onclose: () => void } =
    $props()

  const c = t.hostKey.changed
  let change = $state.raw<HostKeyChange | null>(null)
  let typed = $state('')
  let busy = $state(false)
  let error = $state('')

  $effect(() => {
    void hostKeyChange(serverID)
      .then((ch) => (change = ch))
      .catch((e: unknown) => (error = toUserError(e).message))
  })

  /** The host part of "host" or "[host]:port", which the person types. */
  const hostName = $derived(change ? change.host.replace(/^\[(.*)\]:\d+$/, '$1') : '')
  const confirmed = $derived(hostName !== '' && typed.trim() === hostName)

  async function replace() {
    if (!change || !confirmed) return
    busy = true
    error = ''
    try {
      await replaceHostKey(
        serverID,
        change.fingerprint,
        change.old.map((k) => k.fingerprint),
      )
      onclose()
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }
</script>

<Dialog open title={c.title(name)} {onclose} width={520}>
  <p class="warn" role="alert">{c.warn}</p>
  {#if change}
    <dl>
      <dt>{c.host}</dt>
      <dd class="mono selectable">{change.host}</dd>
      <dt>{c.remove}</dt>
      <dd>
        {#each change.old as k (k.fingerprint)}
          <div class="mono selectable">{k.type} {k.fingerprint}</div>
        {:else}
          <div class="muted">{c.none}</div>
        {/each}
      </dd>
      <dt>{c.add}</dt>
      <dd class="mono selectable">{change.keyType} {change.fingerprint}</dd>
    </dl>
    <p class="hint">{c.check}</p>
    <pre class="mono selectable">ssh-keygen -lf /etc/ssh/ssh_host_{change.keyType === 'ssh-ed25519'
        ? 'ed25519'
        : change.keyType.startsWith('ecdsa')
          ? 'ecdsa'
          : 'rsa'}_key.pub</pre>
    <label class="field">
      <span>{c.type(hostName)}</span>
      <input
        type="text"
        spellcheck="false"
        autocomplete="off"
        bind:value={typed}
        onkeydown={(e) => e.key === 'Enter' && void replace()}
      />
    </label>
  {:else if !error}
    <p class="muted">{c.loading}</p>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <!-- Cancel comes first and takes focus, like other confirmations. -->
    <!-- svelte-ignore a11y_autofocus -->
    <button class="btn" autofocus onclick={onclose}>{t.hostKey.reject}</button>
    <button class="btn btn-danger" disabled={!confirmed || busy} onclick={() => void replace()}>
      {c.replace}
    </button>
  {/snippet}
</Dialog>

<style>
  p {
    margin: 0 0 10px;
    font-size: var(--text-sm);
  }

  .warn {
    color: var(--danger);
    line-height: 1.45;
  }

  .hint,
  .muted {
    color: var(--fg-muted);
    font-size: var(--text-xs);
  }

  .error {
    color: var(--danger);
  }

  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 6px 12px;
    margin: 0 0 10px;
    font-size: var(--text-sm);
  }

  dt {
    color: var(--fg-muted);
  }

  dd {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .mono {
    font-family: var(--font-mono);
    font-size: var(--text-xs);
  }

  pre {
    margin: 0 0 10px;
    padding: 6px 10px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    white-space: pre-wrap;
  }

  .selectable {
    -webkit-user-select: text;
    user-select: text;
  }

  .spacer {
    flex: 1;
  }
</style>
