<script lang="ts">
  // Notify (ADR 0056): channels a server's cron jobs and deploys send
  // messages to, through the davish-notify script Davish installs there.
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import {
    CHANNEL_KINDS,
    type Channel,
    type ChannelKind,
    type CopyResult,
    notifyCopy,
    FIELDS,
    notifyRemoveChannel,
    notifySaveChannel,
    type NotifyStatus,
    notifyStatus,
    notifyTest,
    notifyUninstall,
    notifyUninstallPlan,
    type UninstallPlan,
    validName,
  } from '../../lib/api/notify'
  import { t } from '../../lib/i18n'
  import { servers } from '../../lib/stores/servers.svelte'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { techIcons } from '../../lib/ui/techIcons'
  import TitleBar from '../../lib/wm/TitleBar.svelte'
  import { openTerminalAt } from '../../lib/wm/intents.svelte'
  import type { AppProps } from '../types'

  let { win }: AppProps = $props()

  const n = $derived(t.notify)
  const server = $derived(servers.list.find((x) => x.id === win.serverID))
  const connected = $derived(server?.state === 'connected')

  let status = $state.raw<NotifyStatus | null>(null)
  let error = $state('')
  let flash = $state('')

  // The form: null while closed.
  let form = $state<{
    editing: boolean
    name: string
    kind: ChannelKind
    fields: Record<string, string>
  } | null>(null)
  let formError = $state('')
  let busy = $state(false)
  /** A channel of that name exists: replacing it waits for a yes. */
  let replacing = $state(false)
  let removing = $state<string | null>(null)
  let uninstall = $state.raw<UninstallPlan | null>(null)
  let testing = $state<string | null>(null)
  let copied = $state('')

  // "Use on other servers": the channels picked here, set up on the servers
  // picked there (the script and each channel's file, read from this server).
  let sharing = $state<{ names: string[]; to: string[]; replace: boolean } | null>(null)
  let shareResults = $state.raw<CopyResult[] | null>(null)
  const others = $derived(servers.list.filter((x) => x.id !== win.serverID))
  const serverName = (id: string) => servers.list.find((x) => x.id === id)?.name ?? id

  function openShare(name?: string) {
    shareResults = null
    sharing = {
      names: name ? [name] : (status?.channels.map((c) => c.name) ?? []),
      to: [],
      replace: false,
    }
  }

  const toggle = (list: string[], v: string) =>
    list.includes(v) ? list.filter((x) => x !== v) : [...list, v]

  async function share() {
    if (!sharing) return
    busy = true
    try {
      shareResults = await notifyCopy(win.serverID, sharing.names, sharing.to, sharing.replace)
    } catch (e) {
      error = toUserError(e).message
      sharing = null
    } finally {
      busy = false
    }
  }

  const shareOk = $derived((shareResults ?? []).filter((r) => !r.error).length)
  const shareTaken = $derived((shareResults ?? []).filter((r) => r.code === 'FS_EXISTS'))

  const channelsDir = $derived(
    status
      ? status.script.replace(/\/\.local\/bin\/davish-notify$/, '/.config/davish-notify/channels')
      : '',
  )
  const fileOf = (name: string) => `${channelsDir}/${name}.conf`

  const logo = (k: ChannelKind) =>
    k === 'webhook' ? null : k === 'wecom' ? techIcons.wechat : techIcons[k]

  async function load() {
    error = ''
    try {
      status = await notifyStatus(win.serverID)
    } catch (e) {
      error = toUserError(e).message
    }
  }

  $effect(() => {
    if (connected) void load()
  })

  function say(text: string) {
    flash = text
    setTimeout(() => flash === text && (flash = ''), 2500)
  }

  function open(ch?: Channel) {
    formError = ''
    replacing = false
    const kind = ch?.kind ?? 'telegram'
    const fields: Record<string, string> = {}
    // Secrets come back masked: an edit asks for them again.
    for (const f of FIELDS[kind]) fields[f.key] = ch && !f.secret ? (ch.fields[f.key] ?? '') : ''
    form = { editing: !!ch, name: ch?.name ?? '', kind, fields }
  }

  function pick(kind: ChannelKind) {
    if (!form) return
    const fields: Record<string, string> = {}
    for (const f of FIELDS[kind]) fields[f.key] = form.fields[f.key] ?? ''
    form = { ...form, kind, fields }
  }

  const formReady = $derived(
    !!form &&
      validName(form.name) &&
      FIELDS[form.kind].every((f) => !f.required || (form?.fields[f.key] ?? '').trim()),
  )

  async function save(replace: boolean) {
    if (!form || !formReady) return
    busy = true
    formError = ''
    const ch: Channel = { name: form.name, kind: form.kind, fields: {} }
    for (const f of FIELDS[form.kind]) {
      const v = (form.fields[f.key] ?? '').trim()
      if (v) ch.fields[f.key] = v
    }
    try {
      await notifySaveChannel(win.serverID, ch, replace || form.editing)
      form = null
      replacing = false
      await load()
      say(n.savedAt(fileOf(ch.name)))
    } catch (e) {
      const err = toUserError(e)
      if (err.code === 'FS_EXISTS' && !replace && status?.channels.some((c) => c.name === ch.name))
        replacing = true
      else formError = err.message
    } finally {
      busy = false
    }
  }

  async function remove(name: string) {
    busy = true
    try {
      await notifyRemoveChannel(win.serverID, name)
      removing = null
      await load()
    } catch (e) {
      error = toUserError(e).message
      removing = null
    } finally {
      busy = false
    }
  }

  async function test(name: string) {
    testing = name
    try {
      await notifyTest(win.serverID, name, n.testMessage(server?.name ?? win.serverID))
      say(n.testSent)
    } catch (e) {
      error = toUserError(e).message
    } finally {
      testing = null
    }
  }

  async function askUninstall() {
    try {
      uninstall = await notifyUninstallPlan(win.serverID)
    } catch (e) {
      error = toUserError(e).message
    }
  }

  async function doUninstall() {
    busy = true
    try {
      await notifyUninstall(win.serverID)
      uninstall = null
      await load()
    } catch (e) {
      error = toUserError(e).message
      uninstall = null
    } finally {
      busy = false
    }
  }

  const usage = (name: string) => [
    {
      label: n.usageShell,
      line: `davish-notify -c ${name} "Deploy done on $(hostname)"`,
      run: true,
    },
    {
      label: n.usageCron,
      line: `0 3 * * * /path/backup.sh || ~/.local/bin/davish-notify -c ${name} "Backup failed"`,
      run: false,
    },
    {
      label: n.usageStdin,
      line: `tail -20 /var/log/syslog | davish-notify -c ${name} -`,
      run: true,
    },
  ]

  async function copy(line: string) {
    if (await copyText(line)) {
      copied = line
      setTimeout(() => copied === line && (copied = ''), 1500)
    }
  }
</script>

{#snippet mark(kind: ChannelKind, size: number)}
  {@const def = logo(kind)}
  <span class="mark" style:color={def?.color ?? 'var(--fg-muted)'}>
    {#if def}<Icon {def} {size} />{:else}<Icon name="link" {size} />{/if}
  </span>
{/snippet}

<TitleBar>
  <span class="title">{win.title}</span>
  <button
    class="tool"
    aria-label={n.add}
    title={n.add}
    disabled={!connected}
    onclick={() => open()}
  >
    <Icon name="plus" size={15} strokeWidth={2.2} />
  </button>
</TitleBar>

<div class="body">
  <p class="lead muted">{n.lead}</p>
  {#if error}<p class="error">{error}</p>{/if}
  {#if flash}<p class="flash">{flash}</p>{/if}

  {#if status && status.channels.length === 0}
    <div class="empty">
      <Icon name="bell" size={28} />
      <p class="muted">{status.installed ? n.noChannels : n.notInstalled}</p>
      <button class="btn btn-primary" disabled={!connected} onclick={() => open()}>{n.add}</button>
    </div>
  {:else if status}
    <div class="list">
      {#each status.channels as ch (ch.name)}
        <section class="card">
          <header>
            {@render mark(ch.kind, 22)}
            <span class="who">
              <strong class="mono">{ch.name}</strong>
              <small class="muted">{n.kinds[ch.kind] ?? ch.kind}</small>
            </span>
            <span class="actions">
              <button
                class="btn btn-sm"
                disabled={testing !== null}
                onclick={() => void test(ch.name)}>{testing === ch.name ? '…' : n.test}</button
              >
              <button class="btn btn-sm" onclick={() => open(ch)}>{n.edit}</button>
              <button
                class="btn btn-sm"
                disabled={others.length === 0}
                onclick={() => openShare(ch.name)}>{n.share}</button
              >
              <button class="btn btn-sm danger" onclick={() => (removing = ch.name)}
                >{n.remove}</button
              >
            </span>
          </header>
          <dl>
            {#each Object.entries(ch.fields) as [k, v] (k)}
              <dt>{n.fields[k] ?? k}</dt>
              <dd class="mono">{v}</dd>
            {/each}
          </dl>
          <details>
            <summary>{n.usage}</summary>
            {#each usage(ch.name) as u (u.label)}
              <div class="use">
                <small class="muted">{u.label}</small>
                <span class="line">
                  <code class="mono" title={u.line}>{u.line}</code>
                  {#if u.run}
                    <!-- Typed at the prompt, not run: the user reads it and presses Enter. -->
                    <button
                      class="btn btn-sm"
                      aria-label={t.common.runInTerminal}
                      title={t.common.runInTerminal}
                      onclick={() => openTerminalAt(win.serverID, undefined, u.line)}
                      ><Icon name="terminal" size={13} /></button
                    >
                  {:else}
                    <!-- Holds the Run button's place so every line is as wide. -->
                    <span class="btn btn-sm spacer" aria-hidden="true"
                      ><Icon name="terminal" size={13} /></span
                    >
                  {/if}
                  <button
                    class="btn btn-sm"
                    aria-label={copied === u.line ? n.copied : n.copy}
                    title={copied === u.line ? n.copied : n.copy}
                    onclick={() => void copy(u.line)}
                    ><Icon name={copied === u.line ? 'check' : 'copy'} size={13} /></button
                  >
                </span>
              </div>
            {/each}
          </details>
        </section>
      {/each}
    </div>
  {/if}

  {#if status?.installed}
    <footer class="foot muted">
      <span>{n.scriptAt(status.script, String(status.version))}</span>
      {#if !status.current}<span class="warn">{n.scriptOld}</span>{/if}
      {#if status.channels.length > 1 && others.length > 0}
        <button class="btn btn-sm" onclick={() => openShare()}>{n.shareAll}</button>
      {/if}
      <button class="btn btn-sm" onclick={() => void askUninstall()}>{n.uninstall}</button>
    </footer>
  {/if}
</div>

<Dialog
  open={form !== null}
  title={form?.editing ? `${n.edit} ${form.name}` : n.add}
  width={480}
  onclose={() => (form = null)}
>
  {#if form}
    <div class="kinds" role="radiogroup" aria-label={n.kind}>
      {#each CHANNEL_KINDS as k (k)}
        <button
          type="button"
          class="kind"
          role="radio"
          aria-checked={form.kind === k}
          disabled={form.editing && form.kind !== k}
          onclick={() => pick(k)}
        >
          {@render mark(k, 20)}
          <span>{n.kinds[k]}</span>
        </button>
      {/each}
    </div>
    <p class="help muted">{n.help[form.kind]}</p>
    <label class="field">
      <span>{n.name}</span>
      <input
        class="input mono"
        bind:value={form.name}
        disabled={form.editing}
        placeholder={form.kind}
        spellcheck="false"
      />
      <small class="muted">{n.nameHint}</small>
    </label>
    {#each FIELDS[form.kind] as f (f.key)}
      <label class="field">
        <span
          >{n.fields[f.key]}{#if !f.required}<small class="muted"> · {n.optional}</small>{/if}</span
        >
        <input
          class="input mono"
          type={f.secret ? 'password' : 'text'}
          autocomplete="off"
          spellcheck="false"
          placeholder={f.placeholder}
          bind:value={form.fields[f.key]}
        />
        {#if form.editing && f.secret}<small class="muted">{n.secretAgain}</small>{/if}
      </label>
    {/each}
    {#if form.name && validName(form.name) && status}
      <p class="muted small">{n.savedAt(fileOf(form.name))}</p>
    {/if}
    {#if replacing}
      <p class="warn">{n.replaceBody(fileOf(form.name))}</p>
    {/if}
    {#if formError}<p class="error">{formError}</p>{/if}
  {/if}
  {#snippet footer()}
    {#if replacing}
      <button class="btn btn-danger" disabled={busy} onclick={() => void save(true)}
        >{n.replace}</button
      >
    {:else}
      <button class="btn btn-primary" disabled={busy || !formReady} onclick={() => void save(false)}
        >{n.save}</button
      >
    {/if}
  {/snippet}
</Dialog>

<Dialog
  open={removing !== null}
  title={n.removeTitle(removing ?? '')}
  width={440}
  onclose={() => (removing = null)}
>
  <p>{n.removeBody(fileOf(removing ?? ''))}</p>
  {#snippet footer()}
    <button class="btn btn-danger" disabled={busy} onclick={() => removing && void remove(removing)}
      >{n.remove}</button
    >
  {/snippet}
</Dialog>

<Dialog
  open={uninstall !== null}
  title={n.uninstallTitle}
  width={520}
  onclose={() => (uninstall = null)}
>
  {#if uninstall}
    <p>{n.uninstallBody}</p>
    <ul class="paths mono">
      {#each [...uninstall.files, ...uninstall.folders] as p (p)}<li>{p}</li>{/each}
    </ul>
    {#if uninstall.kept.length}
      <p>{n.uninstallKept}</p>
      <ul class="paths mono">
        {#each uninstall.kept as p (p)}<li>{p}</li>{/each}
      </ul>
    {/if}
    <p class="muted">{n.uninstallCron}</p>
  {/if}
  {#snippet footer()}
    <button class="btn btn-danger" disabled={busy} onclick={() => void doUninstall()}
      >{n.uninstallAction}</button
    >
  {/snippet}
</Dialog>

<Dialog open={sharing !== null} title={n.shareTitle} width={480} onclose={() => (sharing = null)}>
  {#if sharing && !shareResults}
    <p class="muted small">{n.shareBody}</p>
    <fieldset class="picks">
      <legend>{n.shareChannels}</legend>
      {#each status?.channels ?? [] as ch (ch.name)}
        <label class="check">
          <input
            type="checkbox"
            checked={sharing.names.includes(ch.name)}
            onchange={() => sharing && (sharing.names = toggle(sharing.names, ch.name))}
          />
          {@render mark(ch.kind, 16)}
          <span class="mono">{ch.name}</span>
        </label>
      {/each}
    </fieldset>
    <fieldset class="picks">
      <legend>{n.shareServers}</legend>
      {#each others as srv (srv.id)}
        <label class="check" class:off={srv.state !== 'connected'}>
          <input
            type="checkbox"
            disabled={srv.state !== 'connected'}
            checked={sharing.to.includes(srv.id)}
            onchange={() => sharing && (sharing.to = toggle(sharing.to, srv.id))}
          />
          <span>{srv.name}</span>
          {#if srv.state !== 'connected'}<small class="muted">{n.shareOffline}</small>{/if}
        </label>
      {/each}
    </fieldset>
    <label class="check">
      <input type="checkbox" bind:checked={sharing.replace} />
      <span>{n.shareReplace}</span>
    </label>
  {:else if shareResults}
    <p>{n.shareDone(shareOk)}</p>
    {#if shareResults.some((r) => r.error)}
      <ul class="results">
        {#each shareResults.filter((r) => r.error) as r (r.server + r.name)}
          <li>
            <span class="mono">{r.name}</span> → {serverName(r.server)}:
            <span class="error">{r.code === 'FS_EXISTS' ? n.shareTaken : r.error}</span>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
  {#snippet footer()}
    {#if shareResults}
      {#if shareTaken.length > 0 && sharing}
        <button
          class="btn btn-danger"
          disabled={busy}
          onclick={() => {
            if (!sharing) return
            sharing = {
              names: [...new Set(shareTaken.map((r) => r.name))],
              to: [...new Set(shareTaken.map((r) => r.server))],
              replace: true,
            }
            void share()
          }}>{n.replace}</button
        >
      {/if}
      <button class="btn btn-primary" onclick={() => (sharing = null)}>{n.shareClose}</button>
    {:else}
      <button
        class="btn btn-primary"
        disabled={busy || !sharing || sharing.names.length === 0 || sharing.to.length === 0}
        onclick={() => void share()}>{n.shareAction}</button
      >
    {/if}
  {/snippet}
</Dialog>

<style>
  .picks {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 0 0 12px;
    padding: 0;
    border: 0;
  }

  .picks legend {
    margin-bottom: 6px;
    font-size: var(--text-sm);
    font-weight: 600;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--text-sm);
  }

  .check.off {
    color: var(--fg-muted);
  }

  .results {
    margin: 6px 0 0;
    padding-inline-start: 18px;
    font-size: var(--text-sm);
  }

  .title {
    flex: 1;
    text-align: center;
    font-weight: 600;
  }

  .tool {
    display: flex;
    padding: 3px;
    border: 0;
    background: none;
    color: var(--fg-muted);
  }

  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
    overflow-y: auto;
    background: var(--content-bg);
  }

  .lead {
    margin: 0;
    font-size: var(--text-sm);
  }

  .muted {
    color: var(--fg-muted);
  }

  .small {
    font-size: var(--text-xs);
  }

  .error {
    margin: 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .warn {
    margin: 0;
    color: var(--warn);
    font-size: var(--text-sm);
  }

  .flash {
    margin: 0;
    color: var(--ok);
    font-size: var(--text-sm);
  }

  .empty {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    color: var(--fg-muted);
    text-align: center;
  }

  .empty p {
    max-width: 360px;
    margin: 0;
  }

  .list {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .card {
    padding: 12px 14px;
    border: 1px solid var(--divider-soft);
    border-radius: var(--card-radius);
    background: var(--fill-soft);
  }

  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }

  .mark {
    flex: none;
    display: flex;
  }

  .who {
    flex: 1;
    /* Keeps the name readable: on a narrow window the buttons go under it. */
    min-width: 8em;
    display: flex;
    flex-direction: column;
  }

  .actions {
    margin-left: auto;
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 6px;
  }

  .danger {
    color: var(--danger);
  }

  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 2px 12px;
    margin: 10px 0 0;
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
  }

  details {
    margin-top: 8px;
    font-size: var(--text-sm);
  }

  summary {
    cursor: pointer;
    color: var(--accent);
  }

  .use {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin-top: 8px;
  }

  .line {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .spacer {
    visibility: hidden;
  }

  code {
    flex: 1;
    min-width: 0;
    padding: 4px 8px;
    border-radius: var(--control-radius);
    background: var(--content-bg);
    font-size: var(--text-xs);
    overflow-wrap: break-word;
    /* A long line wraps on a narrow window, three lines at most; Copy and
       the tooltip still give all of it. */
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    overflow: hidden;
  }

  .foot {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    margin-top: auto;
    padding-top: 8px;
    border-top: 1px solid var(--divider-soft);
    font-size: var(--text-xs);
  }

  .foot button {
    margin-inline-start: auto;
  }

  .kinds {
    display: grid;
    grid-template-columns: repeat(6, 1fr);
    gap: 6px;
  }

  .kind {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    padding: 8px 4px;
    border: 1px solid var(--divider);
    border-radius: var(--control-radius);
    background: var(--content-bg);
    color: var(--fg);
    font-size: var(--text-xs);
  }

  .kind[aria-checked='true'] {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .kind:disabled {
    opacity: 0.4;
  }

  .help {
    margin: 10px 0;
    font-size: var(--text-xs);
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-bottom: 10px;
    font-size: var(--text-sm);
  }

  .paths {
    margin: 6px 0 12px;
    padding-inline-start: 18px;
    font-size: var(--text-xs);
    overflow-wrap: anywhere;
  }

  :global([data-phone]) .kinds {
    grid-template-columns: repeat(3, 1fr);
  }

  /* A phone names the app in the header above; the title here repeated it. */
  :global([data-phone]) .title {
    visibility: hidden;
  }
</style>
