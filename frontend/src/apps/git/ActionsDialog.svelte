<script lang="ts">
  // Deploy on push from GitHub Actions (ADR 0012): add a key to the server,
  // paste five secrets into GitHub, write the workflow into the repository.
  // Davish keeps none of the secrets; the private key is shown once.
  import { untrack } from 'svelte'

  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import type { ActionsPlan, DeployStep } from '../../lib/api/git'
  import { openURL } from '../../lib/api/runtime'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { backend } from './backend'

  interface Props {
    serverID: string
    dir: string
    branch: string
    steps: DeployStep[]
    onclose: () => void
  }

  let { serverID, dir, branch: startBranch, steps, onclose }: Props = $props()
  const a = t.git.actions

  let branch = $state(untrack(() => startBranch) || 'main')
  let plan = $state.raw<ActionsPlan | null>(null)
  let busy = $state(false)
  let error = $state('')
  let keyAdded = $state(false)
  let copied = $state('')
  let replace = $state(false)
  let written = $state(false)
  // Removing the key: the lines listed first, removed only if unchanged.
  let listed = $state.raw<string[] | null>(null)
  let removed = $state(false)

  async function prepare() {
    busy = true
    error = ''
    plan = null
    keyAdded = written = removed = false
    listed = null
    try {
      plan = await backend.actionsPlan(serverID, dir, branch.trim(), steps)
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }

  async function run(f: () => Promise<void>, after: () => void) {
    busy = true
    error = ''
    try {
      await f()
      after()
    } catch (e) {
      error = toUserError(e).message
    } finally {
      busy = false
    }
  }

  async function copy(name: string, value: string) {
    if (await copyText(value)) copied = name
  }

  async function listKeys() {
    if (!plan) return
    const repo = plan.repo
    await run(
      async () => void (listed = await backend.actionsKeys(serverID, repo)),
      () => {},
    )
  }
</script>

<Dialog open title={a.title} width={600} {onclose}>
  <p class="lead">{a.lead}</p>
  <div class="row">
    <label class="field grow">
      <span>{a.branch}</span>
      <input class="input mono" spellcheck="false" bind:value={branch} />
    </label>
    <button
      class="btn btn-primary"
      disabled={busy || !branch.trim()}
      onclick={() => void prepare()}
    >
      {plan ? a.again : a.prepare}
    </button>
  </div>

  {#if plan}
    {@const p = plan}
    {#if p.sudo}<p class="warn"><Icon name="warning" size={14} /> {a.sudo}</p>{/if}

    <h4>1. {a.keyTitle}</h4>
    <p>{a.keyBody}</p>
    <pre class="code">{p.addCommand}</pre>
    <button
      class="btn"
      disabled={busy || keyAdded}
      onclick={() =>
        void run(
          () => backend.actionsAddKey(serverID, p.authorizedLine),
          () => (keyAdded = true),
        )}>{keyAdded ? a.keyAdded : a.addKey}</button
    >

    <h4>2. {a.secretsTitle(p.repo)}</h4>
    <p class="warn">{a.secretsOnce}</p>
    <ul class="secrets">
      {#each p.secrets as s (s.name)}
        <li>
          <code>{s.name}</code>
          <span class="value mono">{s.name === 'DAVISH_SSH_KEY' ? a.hidden : s.value}</span>
          <button class="btn" onclick={() => void copy(s.name, s.value)}
            >{copied === s.name ? a.copied : a.copy}</button
          >
        </li>
      {/each}
    </ul>
    <button class="btn" onclick={() => openURL(p.secretsURL)}>{a.openSecrets}</button>

    <h4>3. {a.workflowTitle}</h4>
    <p class="mono small">{p.workflowPath}</p>
    <pre class="code tall">{p.workflow}</pre>
    {#if p.workflowExists}
      <label class="check">
        <input type="checkbox" bind:checked={replace} />
        <span>{a.replace}</span>
      </label>
    {/if}
    <button
      class="btn"
      disabled={busy || written || (p.workflowExists && !replace)}
      onclick={() =>
        void run(
          () =>
            backend.actionsWriteWorkflow(serverID, dir, p.workflow, p.workflowExists && replace),
          () => (written = true),
        )}>{written ? a.written : a.write}</button
    >
    {#if written}<p class="small">{a.commitHint}</p>{/if}

    <h4>{a.removeTitle}</h4>
    {#if listed === null}
      <button class="btn" disabled={busy} onclick={() => void listKeys()}>{a.listKeys}</button>
    {:else if listed.length === 0}
      <p class="small">{removed ? a.removed : a.noKeys}</p>
    {:else}
      {@const shown = listed}
      <p>{a.removeBody(shown.length)}</p>
      <pre class="code">{shown.join('\n')}</pre>
      <button
        class="btn btn-danger"
        disabled={busy}
        onclick={() =>
          void run(
            () => backend.actionsRemoveKeys(serverID, p.repo, shown),
            () => {
              listed = []
              removed = true
            },
          )}>{a.remove(shown.length)}</button
      >
    {/if}
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={onclose}>{a.close}</button>
  {/snippet}
</Dialog>

<style>
  p {
    margin: 0 0 8px;
    font-size: var(--text-sm);
  }

  .lead {
    color: var(--fg-muted);
  }

  h4 {
    margin: 14px 0 6px;
    font-size: var(--text-sm);
  }

  .row {
    display: flex;
    align-items: flex-end;
    gap: 8px;
  }

  .grow {
    flex: 1;
  }

  .warn {
    color: var(--warn);
  }

  .error {
    color: var(--danger);
  }

  .small {
    color: var(--fg-muted);
  }

  .mono,
  code {
    font-family: var(--font-mono);
  }

  .code {
    margin: 0 0 8px;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--content-bg);
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-height: 120px;
    overflow: auto;
  }

  .tall {
    max-height: 220px;
  }

  .secrets {
    margin: 0 0 8px;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .secrets li {
    display: grid;
    grid-template-columns: 170px 1fr auto;
    align-items: center;
    gap: 8px;
    font-size: var(--text-xs);
  }

  .value {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
  }

  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 8px;
    font-size: var(--text-sm);
  }

  .spacer {
    flex: 1;
  }
</style>
