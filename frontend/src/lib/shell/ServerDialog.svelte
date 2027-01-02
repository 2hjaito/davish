<script lang="ts">
  import { untrack } from 'svelte'
  import type { Credential } from '../api/credentials'
  import { toUserError } from '../api/errors'
  import type { AuthMethod, ServerDraft, ServerKind } from '../api/servers'
  import { isServiceDistro, wslDistributions } from '../api/wsl'
  import { t } from '../i18n'
  import { servers } from '../stores/servers.svelte'
  import { ui } from '../stores/ui.svelte'
  import Dialog from '../ui/Dialog.svelte'
  import Icon from '../ui/Icon.svelte'
  import SuggestInput from '../ui/SuggestInput.svelte'
  import { duplicateDraft } from './duplicate'
  import { groupNames } from './groups'
  import {
    isSwatchColor,
    MAX_GROUP_LENGTH,
    MAX_NOTES_LENGTH,
    MAX_TAG_LENGTH,
    SERVER_COLORS,
    TAG_PRESETS,
    wantsDarkInk,
  } from './tags'

  const phone = import.meta.env.MODE === 'mobile'
  /** Set when a server came here with "automatic", which a phone cannot do. */
  let noAgent = $state(false)

  // Folders already in use, offered while typing so a typo does not make a new one.
  const knownGroups = $derived(groupNames(servers.list))

  const editing = $derived(
    ui.serverDialog?.mode === 'edit'
      ? servers.list.find((s) => s.id === (ui.serverDialog as { id: string }).id)
      : undefined,
  )
  // Servers that reach this one through it as a jump host: deleting it makes
  // them connect directly, which the confirmation must say.
  const viaThis = $derived(
    editing ? servers.list.filter((s) => s.jumpID === editing.id).map((s) => s.name) : [],
  )

  // Set when the add form was opened from "Duplicate": the server it copies.
  const source = $derived(
    ui.serverDialog?.mode === 'add' && ui.serverDialog.from
      ? servers.list.find((s) => s.id === (ui.serverDialog as { from: string }).from)
      : undefined,
  )

  let draft = $state<ServerDraft>(blank())
  // The WSL distributions of this computer, for the kind's dropdown. Empty
  // anywhere but Windows, where the kind is not offered at all.
  let wslDistros = $state<string[]>([])
  // A distribution typed before it was listed (or listed after the record
  // was saved) must still be selectable in the dropdown.
  const knownDistros = $derived(
    draft.wslDistro && !wslDistros.includes(draft.wslDistro)
      ? [draft.wslDistro, ...wslDistros]
      : wslDistros,
  )
  // Saved logins (ADR 0045): picking one fills the form, and its secret is
  // copied to the server in Go when it is saved.
  let creds = $state.raw<Credential[]>([])
  let keepAsLogin = $state(false)
  let loginName = $state('')
  let error = $state('')
  let busy = $state(false)
  let confirmingDelete = $state(false)

  function blank(): ServerDraft {
    return {
      id: '',
      name: '',
      host: '',
      port: 22,
      user: '',
      // A phone has no agent or ~/.ssh (#668): a new server uses a key of its own.
      auth: phone ? 'key' : 'agent',
      keyPath: phone ? '' : '~/.ssh/id_ed25519',
      color: '',
      tag: '',
      group: '',
      notes: '',
      jumpID: '',
      proxyCommand: '',
      controlPath: '',
      protocol: 'ssh',
      kind: 'ssh',
      wslDistro: '',
      domain: '',
      password: '',
      passphrase: '',
    }
  }

  function setProtocol(next: ServerDraft['protocol']) {
    const prev = draft.protocol
    // SSH, SFTP and RDP are all hosts to log in to.
    draft.kind = 'ssh'
    draft.protocol = next
    if (next === 'rdp' && (draft.port === 22 || draft.port === 0)) draft.port = 3389
    if (prev === 'rdp' && next !== 'rdp' && draft.port === 3389) draft.port = 22
    if (next === 'rdp') draft.auth = 'password'
  }

  // A WSL distribution is on this computer: there is no connection type, no
  // host and no login to choose.
  function setKind(next: ServerKind) {
    draft.kind = next
    if (next === 'wsl') {
      draft.protocol = 'ssh'
      draft.jumpID = ''
      draft.proxyCommand = ''
      draft.controlPath = ''
    }
  }

  // Start from the server being edited, or a blank form, each time it opens.
  $effect(() => {
    if (!ui.serverDialog) return
    const s = editing
    draft = s
      ? {
          ...blank(),
          ...s,
          keyPath: s.keyPath ?? '~/.ssh/id_ed25519',
          color: s.color ?? '',
          tag: s.tag ?? '',
          group: s.group ?? '',
          notes: s.notes ?? '',
          jumpID: s.jumpID ?? '',
          proxyCommand: s.proxyCommand ?? '',
          controlPath: s.controlPath ?? '',
          protocol: s.protocol === 'sftp' || s.protocol === 'rdp' ? s.protocol : 'ssh',
          kind: s.kind === 'wsl' ? 'wsl' : 'ssh',
          wslDistro: s.wslDistro ?? '',
          domain: s.domain ?? '',
          password: '',
          passphrase: '',
        }
      : source
        ? duplicateDraft(
            source,
            servers.list.map((x) => x.name),
          )
        : blank()
    // A server paired from the computer may say "automatic"; on a phone that
    // can never work, so the form starts on a key and says why.
    untrack(() => {
      noAgent = phone && draft.auth === 'agent' && draft.protocol !== 'rdp'
      if (noAgent) {
        draft.auth = 'key'
        draft.keyPath = ''
      }
    })
    error = ''
    confirmingDelete = false
    keepAsLogin = false
    loginName = ''
    // The WSL distributions are asked for with the dialog too: on a computer
    // without them the call answers nothing, and the kind is not offered.
    void wslDistributions().then((d) => (wslDistros = d))
    // Loaded with the dialog, not at start.
    void import('../api/credentials')
      .then((m) => m.listCredentials())
      .then((c) => (creds = c))
      .catch(() => (creds = []))
  })

  // Only servers that do not already jump through this one, so no loop.
  const jumpTargets = $derived(
    servers.list.filter((s) => {
      // An SFTP-only account cannot forward a connection.
      if (s.protocol === 'sftp' || s.protocol === 'rdp') return false
      if (!editing) return true
      for (let cur: string | undefined = s.id, n = 0; cur && n < 10; n++) {
        if (cur === editing.id) return false
        cur = servers.list.find((x) => x.id === cur)?.jumpID
      }
      return true
    }),
  )

  // A color that is none of the swatches, from the wheel: the wheel shows it.
  const customColor = $derived(!isSwatchColor(draft.color))
  let colorInput = $state<HTMLInputElement>()
  // click, not showPicker: WebKit's showPicker loses the anchor and opens the
  // panel in a screen corner; a click opens it under the wheel.
  const openColorPicker = () => colorInput?.click()

  const auths: { value: AuthMethod; label: string }[] = [
    { value: 'agent' as AuthMethod, label: t.serverDialog.authAgent },
    { value: 'key' as AuthMethod, label: t.serverDialog.authKey },
    { value: 'password' as AuthMethod, label: t.serverDialog.authPassword },
  ].filter((a) => !(phone && a.value === 'agent'))

  function pickLogin(id: string) {
    const c = creds.find((x) => x.id === id)
    if (!c) {
      draft.credentialID = ''
      return
    }
    draft.user = c.user
    draft.auth = c.auth
    if (c.auth === 'key') draft.keyPath = c.keyPath ?? ''
    draft.password = draft.passphrase = ''
    draft.credentialID = c.id
  }

  const pickedSecret = $derived(
    !!draft.credentialID && !!creds.find((c) => c.id === draft.credentialID)?.hasSecret,
  )

  // A login changed by hand is no longer the saved one, so its secret is
  // not copied.
  function leaveLogin() {
    draft.credentialID = ''
  }

  // Which button was pressed: "Save" keeps the session as it is, "Save and
  // connect" reconnects. Rearranging ten servers is not ten logins (#711).
  let thenConnect = $state(true)

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    // The name is shown in plain text in Settings, so it must not be the
    // secret itself (typed there by mistake, or put there by autofill).
    const secret =
      draft.auth === 'password' ? draft.password : draft.auth === 'key' ? draft.passphrase : ''
    if (keepAsLogin && secret && loginName.trim() === secret.trim()) {
      error = t.serverDialog.loginNameIsSecret
      return
    }
    busy = true
    error = ''
    try {
      // A new or changed proxy command is saved unconfirmed: the user
      // confirms it before it first runs (ADR 0031).
      // Read before the dialog closes: `editing` follows the dialog, and
      // closing it clears that.
      const wasEditing = editing
      const wasSFTP = editing?.protocol === 'sftp'
      const wasRDP = editing?.protocol === 'rdp'
      const wasWSL = editing?.kind === 'wsl'
      const saved = await servers.save($state.snapshot(draft))
      if (keepAsLogin && loginName.trim()) {
        const { saveCredential } = await import('../api/credentials')
        await saveCredential(
          {
            name: loginName.trim(),
            user: draft.user,
            auth: draft.auth,
            keyPath: draft.auth === 'key' ? draft.keyPath : '',
          },
          draft.auth === 'password' ? draft.password : draft.auth === 'key' ? draft.passphrase : '',
        )
      }
      ui.closeServerDialog()
      // Reconnect so edited credentials take effect at once. A change of
      // connection type drops the old session first: a shell that was
      // already open must not keep running on a server that is now SFTP-only
      // or Remote Desktop.
      if (wasEditing && thenConnect) {
        const typeChanged =
          wasSFTP !== (saved.protocol === 'sftp') ||
          wasRDP !== (saved.protocol === 'rdp') ||
          wasWSL !== (saved.kind === 'wsl')
        if (typeChanged) await servers.disconnect(saved.id)
        if (saved.protocol !== 'rdp') await servers.reconnect(saved.id)
      } else if (wasEditing && wasRDP !== (saved.protocol === 'rdp')) {
        // A change of connection type still drops the old session: a shell
        // must not keep running on a server that is now Remote Desktop only.
        await servers.disconnect(saved.id)
      }
      // select opens Remote Desktop and leaves the current workspace alone.
      if (thenConnect || !wasEditing) servers.select(saved.id)
    } catch (err) {
      error = toUserError(err).message
    } finally {
      busy = false
    }
  }

  async function remove() {
    if (!editing) return
    busy = true
    try {
      await servers.remove(editing.id)
      ui.closeServerDialog()
    } catch (err) {
      error = toUserError(err).message
    } finally {
      busy = false
    }
  }
</script>

<Dialog
  open={ui.serverDialog !== null}
  title={editing
    ? t.serverDialog.editTitle
    : source
      ? t.serverDialog.duplicateTitle
      : t.serverDialog.addTitle}
  onclose={() => ui.closeServerDialog()}
  width={440}
>
  <form id="server-form" class="form" onsubmit={submit}>
    <label class="field">
      <span>{t.serverDialog.name}</span>
      <input
        class="input"
        required
        maxlength="64"
        placeholder={t.serverDialog.namePlaceholder}
        bind:value={draft.name}
      />
    </label>

    <div class="field">
      <span>{t.serverDialog.protocol}</span>
      <div class="segmented" role="radiogroup" aria-label={t.serverDialog.protocol}>
        <button
          type="button"
          role="radio"
          aria-checked={draft.kind !== 'wsl' && draft.protocol === 'ssh'}
          onclick={() => setProtocol('ssh')}>{t.serverDialog.protocolSSH}</button
        >
        <button
          type="button"
          role="radio"
          aria-checked={draft.kind !== 'wsl' && draft.protocol === 'sftp'}
          onclick={() => setProtocol('sftp')}>{t.serverDialog.protocolSFTP}</button
        >
        <button
          type="button"
          role="radio"
          aria-checked={draft.kind !== 'wsl' && draft.protocol === 'rdp'}
          onclick={() => setProtocol('rdp')}>{t.serverDialog.protocolRDP}</button
        >
        {#if wslDistros.length > 0 || draft.kind === 'wsl'}
          <button
            type="button"
            role="radio"
            aria-checked={draft.kind === 'wsl'}
            onclick={() => setKind('wsl')}>{t.serverDialog.protocolWSL}</button
          >
        {/if}
      </div>
    </div>
    <p class="hint">
      {draft.kind === 'wsl'
        ? t.serverDialog.protocolWSLHint
        : draft.protocol === 'sftp'
          ? t.serverDialog.protocolSFTPHint
          : draft.protocol === 'rdp'
            ? t.serverDialog.protocolRDPHint
            : t.serverDialog.protocolSSHHint}
    </p>

    {#if draft.kind === 'wsl'}
      <label class="field">
        <span>{t.serverDialog.distribution}</span>
        <select class="input" required bind:value={draft.wslDistro}>
          {#if !draft.wslDistro}
            <option value="">{t.serverDialog.distributionNone}</option>
          {/if}
          {#each knownDistros as d (d)}<option value={d}
              >{isServiceDistro(d) ? `${d} — ${t.serverDialog.distributionService}` : d}</option
            >{/each}
        </select>
        <small>{t.serverDialog.distributionHint}</small>
        {#if isServiceDistro(draft.wslDistro)}
          <!-- Docker Desktop's own distribution: it is a real entry in the
               list, and nothing anyone can work in. -->
          <small class="warn">{t.serverDialog.distributionServiceHint}</small>
        {/if}
      </label>
    {:else}
      <div class="row">
        <label class="field grow">
          <span>{t.serverDialog.host}</span>
          <input
            class="input"
            required
            placeholder={t.serverDialog.hostPlaceholder}
            autocapitalize="off"
            spellcheck="false"
            bind:value={draft.host}
          />
        </label>
        <label class="field port">
          <span>{t.serverDialog.port}</span>
          <input class="input" type="number" min="1" max="65535" required bind:value={draft.port} />
        </label>
      </div>

      {#if draft.protocol !== 'rdp' && creds.length > 0}
        <label class="field">
          <span>{t.serverDialog.savedLogin}</span>
          <select
            class="input"
            value={draft.credentialID ?? ''}
            onchange={(e) => pickLogin(e.currentTarget.value)}
          >
            <option value="">{t.serverDialog.savedLoginNone}</option>
            {#each creds as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
          </select>
          {#if draft.credentialID}<small>{t.serverDialog.savedLoginHint}</small>{/if}
        </label>
      {/if}

      <label class="field">
        <span>{t.serverDialog.user}</span>
        <input
          class="input"
          required
          autocapitalize="off"
          spellcheck="false"
          bind:value={draft.user}
          oninput={leaveLogin}
        />
      </label>

      {#if draft.protocol === 'rdp'}
        <label class="field">
          <span>{t.serverDialog.domain}</span>
          <input
            class="input"
            autocapitalize="off"
            spellcheck="false"
            maxlength="64"
            bind:value={draft.domain}
          />
          <small>{t.serverDialog.domainHint}</small>
        </label>
        <label class="field">
          <span>{t.serverDialog.password}</span>
          <input class="input" type="password" autocomplete="off" bind:value={draft.password} />
          <small
            >{editing?.hasPassword ? t.serverDialog.secretSaved : t.serverDialog.secretHint}</small
          >
          <small>{t.serverDialog.passwordWindows}</small>
          <small>{t.serverDialog.passwordLinux}</small>
        </label>
      {:else}
        <div class="field">
          <span>{t.serverDialog.auth}</span>
          <div class="segmented" role="radiogroup" aria-label={t.serverDialog.auth}>
            {#each auths as a (a.value)}
              <button
                type="button"
                role="radio"
                aria-checked={draft.auth === a.value}
                onclick={() => {
                  draft.auth = a.value
                  leaveLogin()
                }}>{a.label}</button
              >
            {/each}
          </div>
        </div>

        {#if noAgent}<p class="hint">{t.mobile.noAgent}</p>{/if}
        {#if draft.auth === 'agent'}
          <p class="hint">{t.serverDialog.authAgentHint}</p>
        {:else if draft.auth === 'key'}
          {#if import.meta.env.MODE === 'mobile'}
            {#await import('../../mobile/KeyPicker.svelte') then m}
              <m.default value={draft.keyPath} onpick={(p: string) => (draft.keyPath = p)} />
            {/await}
          {:else}
            <label class="field">
              <span>{t.serverDialog.keyPath}</span>
              <input class="input mono" required spellcheck="false" bind:value={draft.keyPath} />
              <small>{t.serverDialog.keyPathHint}</small>
            </label>
          {/if}
          <label class="field">
            <span>{t.serverDialog.passphrase}</span>
            <input class="input" type="password" autocomplete="off" bind:value={draft.passphrase} />
            <small
              >{editing?.hasPassphrase
                ? t.serverDialog.secretSaved
                : t.serverDialog.secretHint}</small
            >
          </label>
        {:else if draft.auth === 'password'}
          <label class="field">
            <span>{t.serverDialog.password}</span>
            <input
              class="input"
              type="password"
              autocomplete="off"
              required={!editing?.hasPassword && !pickedSecret}
              bind:value={draft.password}
            />
            <small
              >{editing?.hasPassword
                ? t.serverDialog.secretSaved
                : t.serverDialog.secretHint}</small
            >
          </label>
        {/if}

        {#if !draft.credentialID}
          <label class="check">
            <input type="checkbox" bind:checked={keepAsLogin} />
            <span>{t.serverDialog.keepLogin}</span>
          </label>
          {#if keepAsLogin}
            <label class="field">
              <span>{t.serverDialog.loginName}</span>
              <input
                class="input"
                required
                maxlength="64"
                autocomplete="off"
                spellcheck="false"
                placeholder={draft.user ? `${draft.user} (${draft.auth})` : ''}
                bind:value={loginName}
              />
              <small>{t.serverDialog.keepLoginHint}</small>
            </label>
          {/if}
        {/if}
      {/if}

      {#if draft.protocol !== 'rdp' && jumpTargets.length > 0}
        <label class="field">
          <span>{t.serverDialog.jump}</span>
          <select class="input" bind:value={draft.jumpID}>
            <option value="">{t.serverDialog.jumpNone}</option>
            {#each jumpTargets as s (s.id)}
              <option value={s.id}>{s.name} ({s.user}@{s.host})</option>
            {/each}
          </select>
          <small>{t.serverDialog.jumpHint}</small>
        </label>
      {/if}

      {#if draft.protocol !== 'rdp' && !draft.jumpID}
        <details class="field" open={draft.proxyCommand !== ''}>
          <summary>{t.serverDialog.proxy}</summary>
          <input
            class="input mono"
            spellcheck="false"
            placeholder="websocat -b - ws://relay.example.com/tunnel"
            bind:value={draft.proxyCommand}
          />
          <small>{t.serverDialog.proxyHint}</small>
        </details>
        <details class="field" open={draft.controlPath !== ''}>
          <summary>{t.serverDialog.control}</summary>
          <input
            class="input mono"
            spellcheck="false"
            placeholder="~/.ssh/davish-mux"
            bind:value={draft.controlPath}
          />
          <small>{t.serverDialog.controlHint}</small>
        </details>
      {/if}
    {/if}

    <div class="field">
      <span>{t.serverDialog.tag}</span>
      <div class="presets" role="group" aria-label={t.serverDialog.tag}>
        <button
          type="button"
          class="preset"
          aria-pressed={draft.tag === ''}
          onclick={() => (draft.tag = '')}>{t.serverDialog.tagNone}</button
        >
        {#each TAG_PRESETS as p (p.tag)}
          <button
            type="button"
            class="preset"
            aria-pressed={draft.tag.trim().toLowerCase() === p.tag}
            onclick={() => {
              draft.tag = p.tag
              draft.color = p.color
            }}
          >
            <span class="pdot" style:background={p.color}></span>{p.tag}
          </button>
        {/each}
      </div>
      <input
        class="input"
        bind:value={draft.tag}
        maxlength={MAX_TAG_LENGTH}
        placeholder={t.serverDialog.tagPlaceholder}
        aria-label={t.serverDialog.tag}
      />
      <small>{t.serverDialog.tagHint}</small>
    </div>

    <label class="field">
      <span>{t.serverDialog.group}</span>
      <SuggestInput
        class="input"
        bind:value={draft.group}
        options={knownGroups.map((g) => g.name)}
        maxlength={MAX_GROUP_LENGTH}
        placeholder={t.serverDialog.groupPlaceholder}
      />
      <small>{t.serverDialog.groupHint}</small>
    </label>

    <label class="field">
      <span>{t.serverDialog.notes}</span>
      <textarea
        class="input notes"
        rows="4"
        maxlength={MAX_NOTES_LENGTH}
        bind:value={draft.notes}
        placeholder={t.serverDialog.notesPlaceholder}></textarea>
      <small>{t.serverDialog.notesHint}</small>
    </label>

    <div class="field">
      <span>{t.serverDialog.color}</span>
      <div class="colors">
        <div class="swatches" role="radiogroup" aria-label={t.serverDialog.color}>
          {#each SERVER_COLORS as c (c)}
            {@const on = draft.color.toLowerCase() === c}
            <button
              type="button"
              class="swatch"
              class:none={c === ''}
              role="radio"
              aria-checked={on}
              aria-label={c || t.serverDialog.colorNone}
              title={c || t.serverDialog.colorNone}
              style:--c={c || undefined}
              onclick={() => (draft.color = c)}
            >
              {#if on}<Icon name="check" size={14} strokeWidth={3} />{/if}
            </button>
          {/each}
          <span class="custom-slot">
            <button
              type="button"
              class="swatch custom"
              class:dark={customColor && wantsDarkInk(draft.color)}
              role="radio"
              aria-checked={customColor}
              aria-label={t.serverDialog.colorCustom}
              title={t.serverDialog.colorCustom}
              style:--c={customColor ? draft.color : undefined}
              onclick={openColorPicker}
            >
              {#if customColor}<Icon name="check" size={14} strokeWidth={3} />{/if}
            </button>
            <!-- The native well hides behind the wheel: WebKit draws it square, whatever its opacity. -->
            <input
              bind:this={colorInput}
              type="color"
              tabindex="-1"
              aria-hidden="true"
              value={draft.color || SERVER_COLORS[1]}
              oninput={(e) => (draft.color = e.currentTarget.value.toLowerCase())}
            />
          </span>
        </div>
        {#if draft.color}<code class="hex">{draft.color.toUpperCase()}</code>{/if}
      </div>
    </div>

    {#if error}<p class="error" role="alert">{error}</p>{/if}

    {#if confirmingDelete && editing}
      <div class="confirm">
        <p>{t.serverDialog.confirmDelete(editing.name)}</p>
        {#if viaThis.length > 0}
          <p class="warn">{t.serverDialog.confirmDeleteJump(viaThis.join(', '))}</p>
        {/if}
        <div class="confirm-actions">
          <button type="button" class="btn" onclick={() => (confirmingDelete = false)}
            >{t.serverDialog.cancel}</button
          >
          <button type="button" class="btn btn-danger" disabled={busy} onclick={remove}
            >{t.serverDialog.confirmDeleteButton}</button
          >
        </div>
      </div>
    {/if}
  </form>

  {#snippet footer()}
    {#if editing}
      <button type="button" class="btn delete" onclick={() => (confirmingDelete = true)}
        >{t.serverDialog.delete}</button
      >
    {/if}
    <!-- The way out and forward stay together at the end; when a language's
         labels do not fit beside Delete, Delete takes the row above. -->
    <div class="ends">
      <button type="button" class="btn" onclick={() => ui.closeServerDialog()}
        >{t.serverDialog.cancel}</button
      >
      <button
        type="submit"
        form="server-form"
        class="btn"
        disabled={busy}
        onclick={() => (thenConnect = false)}>{t.serverDialog.saveOnly}</button
      >
      <button
        type="submit"
        form="server-form"
        class="btn btn-primary"
        disabled={busy}
        onclick={() => (thenConnect = true)}>{t.serverDialog.save}</button
      >
    </div>
  {/snippet}
</Dialog>

<style>
  /* Room for a few lines of Markdown; it grows by hand. */
  .notes {
    resize: vertical;
    min-height: 72px;
    font-family: var(--font-mono);
    font-size: var(--text-sm);
  }

  .form {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .row {
    display: flex;
    gap: 10px;
  }

  .grow {
    flex: 1;
  }

  .port {
    width: 90px;
  }

  .segmented {
    display: flex;
    padding: 2px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .segmented button {
    flex: 1;
    border: 0;
    border-radius: 5px;
    padding: 5px 8px;
    background: none;
    font-size: var(--text-sm);
    transition: background var(--dur-fast) var(--ease-out);
  }

  .segmented button[aria-checked='true'] {
    background: var(--content-bg);
    box-shadow: var(--switch-knob-shadow);
    font-weight: 600;
  }

  .presets {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .preset {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 11px;
    border: 1px solid var(--divider);
    border-radius: 999px;
    background: var(--fill-soft);
    color: var(--fg);
    font-size: var(--text-sm);
  }

  .preset[aria-pressed='true'] {
    border-color: var(--accent);
    background: var(--accent-soft);
    font-weight: 600;
  }

  .pdot {
    width: 8px;
    height: 8px;
    border-radius: 2px;
  }

  .colors {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .swatches {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    /* Room for the selection ring, which sits outside the swatch. */
    padding: 4px;
  }

  .swatch {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--c);
    /* A hairline so a swatch near the dialog's own color keeps its edge. */
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--fg) 14%, transparent);
    color: #fff;
    cursor: pointer;
    transition:
      transform var(--dur-fast) var(--ease-spring),
      outline-color var(--dur-fast) var(--ease-out);
    outline: 2px solid transparent;
    outline-offset: 2px;
  }

  .swatch :global(svg) {
    filter: drop-shadow(0 0 1px rgb(0 0 0 / 0.45));
  }

  .swatch:hover {
    transform: scale(1.1);
  }

  /* The chosen one: a ring in its own color, a gap, and a check mark. */
  .swatch[aria-checked='true'] {
    outline-color: var(--c, var(--fg-muted));
  }

  /* No color: an empty swatch, struck through until it is the chosen one. */
  .swatch.none {
    background: var(--content-bg);
    color: var(--fg);
  }

  .swatch.none[aria-checked='false'] {
    background:
      linear-gradient(
        135deg,
        transparent calc(50% - 1px),
        var(--fg-muted) calc(50% - 1px) calc(50% + 1px),
        transparent calc(50% + 1px)
      ),
      var(--content-bg);
  }

  .swatch.none :global(svg) {
    filter: none;
  }

  /* Any color: a color wheel, with the picked color filling its middle once chosen. */
  .swatch.custom {
    background:
      radial-gradient(circle closest-side, var(--c, transparent) 0 68%, transparent 70%),
      conic-gradient(#ff6b6b, #ffd93d, #6bcb77, #4dd4e6, #4d96ff, #b06bff, #ff6bb5, #ff6b6b);
  }

  .swatch.custom.dark {
    color: #1d1d1f;
  }

  .swatch.custom.dark :global(svg) {
    filter: none;
  }

  .custom-slot {
    position: relative;
    display: inline-flex;
    isolation: isolate;
  }

  /* Small and centered behind the wheel, so it never shows and the picker opens under the wheel. */
  .custom-slot input {
    position: absolute;
    left: 50%;
    top: 50%;
    z-index: -1;
    width: 12px;
    height: 12px;
    margin: -6px 0 0 -6px;
    padding: 0;
    border: 0;
    opacity: 0;
    pointer-events: none;
  }

  .hex {
    margin-left: auto;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .hint {
    margin: -4px 0 0;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .error {
    margin: 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .confirm {
    padding: 10px 12px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-size: var(--text-sm);
  }

  .confirm p {
    margin: 0 0 8px;
  }

  .confirm .warn {
    color: var(--warn);
  }

  /* A service distribution: offered, since wsl.exe lists it, but said for
     what it is. */
  small.warn {
    color: var(--warn);
  }

  .confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .delete {
    color: var(--danger);
    background: none;
    padding-inline: 4px;
    margin-inline-end: auto;
  }

  .ends {
    display: flex;
    gap: 8px;
    margin-inline-start: auto;
  }

  .ends .btn {
    white-space: nowrap;
  }

  /* A narrow phone: the three stacked, each as wide as the dialog, the way
     forward on top, and Delete under them. */
  :global([data-phone]:not([data-wide])) .ends {
    flex-direction: column-reverse;
    width: 100%;
  }

  :global([data-phone]:not([data-wide])) .ends .btn,
  :global([data-phone]:not([data-wide])) .delete {
    width: 100%;
  }

  :global([data-phone]:not([data-wide])) .delete {
    order: 1;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--text-sm);
  }
</style>
