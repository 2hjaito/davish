<script lang="ts">
  // Import servers from ~/.ssh/config, an Ansible inventory (INI), PuTTY's
  // saved sessions, Tabby's config, a Voltius export or FinalShell's data
  // folder. All are only read;
  // nothing on any server is touched.
  import { untrack } from 'svelte'
  import { SvelteSet } from 'svelte/reactivity'
  import { toUserError } from '../api/errors'
  import { hasRuntime, openURL } from '../api/runtime'
  import {
    defaultInventory,
    listConfigHosts,
    listInventory,
    listPutty,
    finalShellDir,
    listFinalShell,
    listTabby,
    listVoltius,
    pickFinalShellFolder,
    pickInventory,
    pickTabbyConfig,
    pickVoltiusExport,
    tabbyConfigPath,
    voltiusForget,
    type AppListing,
    type ConfigHost,
    type InventoryListing,
    type PuttyListing,
  } from '../api/servers'
  import { t } from '../i18n'
  import { servers } from '../stores/servers.svelte'
  import { ui } from '../stores/ui.svelte'
  import Dialog from '../ui/Dialog.svelte'
  import AppSessionList from './AppSessionList.svelte'
  import { mockFinalShell, mockTabby, mockVoltius } from './appimport'
  import { address, groupCounts, issueText, mockInventory, visibleHosts } from './inventory'

  const ISSUES_URL = 'https://github.com/2hjaito/davish/issues/new'
  const d = t.importDialog

  type Source = 'ssh' | 'ansible' | 'putty' | 'tabby' | 'voltius' | 'finalshell'
  let source = $state<Source>('ssh')

  let hosts = $state<ConfigHost[] | null>(null)
  const chosen = new SvelteSet<string>()
  let error = $state('')
  let busy = $state(false)

  const available = $derived((hosts ?? []).filter((h) => !h.exists && !h.gitOnly))

  // The inventory tab.
  let inv = $state.raw<InventoryListing | null>(null)
  let invPath = $state('')
  let invLoading = $state(false)
  let invError = $state('')
  /** The error is about YAML: offer to ask for it. */
  let invYAML = $state(false)
  let group = $state('')
  const picked = new SvelteSet<string>()

  // The PuTTY tab, shown only when this computer has PuTTY sessions.
  let putty = $state.raw<PuttyListing | null>(null)
  const puttyPicked = new SvelteSet<string>()
  const puttyFree = $derived((putty?.sessions ?? []).filter((s) => !s.exists))
  const hasPutty = $derived(!!putty && putty.sessions.length + putty.skipped.length > 0)

  // The Tabby tab: its config.yaml, found or chosen (#355).
  let tabby = $state.raw<AppListing | null>(null)
  /** The file shown and listed; '' lists the config found on this computer. */
  let tabbyPath = $state('')
  let tabbyLoading = $state(false)
  let tabbyError = $state('')
  /** The tab was listed once; reopening the dialog lists it again. */
  let tabbyRead = false
  const tabbyPicked = new SvelteSet<string>()

  // The Voltius tab: an export the user chooses, maybe encrypted (#355).
  let voltius = $state.raw<AppListing | null>(null)
  let voltiusPath = $state('')
  let voltiusLoading = $state(false)
  let voltiusError = $state('')
  /** Only ever here, in this field: never logged, stored or sent anywhere but Go. */
  let passphrase = $state('')
  let needPassphrase = $state(false)
  let passphraseError = $state('')
  /** Import passwords too (#459): off each time the dialog opens. */
  let voltiusPasswords = $state(false)
  const voltiusPicked = new SvelteSet<string>()

  // The FinalShell tab: its data folder, found or chosen.
  let finalShell = $state.raw<AppListing | null>(null)
  /** The folder shown and listed; '' lists the one found on this computer. */
  let finalShellPath = $state('')
  let finalShellLoading = $state(false)
  let finalShellError = $state('')
  /** The tab was listed once; reopening the dialog lists it again. */
  let finalShellRead = false
  const finalShellPicked = new SvelteSet<string>()

  const shown = $derived(visibleHosts(inv?.hosts ?? [], group))
  const shownFree = $derived(shown.filter((h) => !h.exists))
  const counts = $derived(groupCounts(inv?.hosts ?? []))

  // Re-read the files each time the dialog opens; they may have been edited.
  $effect(() => {
    if (!ui.importDialog) return
    hosts = null
    error = ''
    chosen.clear()
    picked.clear()
    puttyPicked.clear()
    tabbyPicked.clear()
    finalShellPicked.clear()
    untrack(() => invPath && void loadInventory(invPath))
    untrack(() => tabbyRead && void loadTabby(tabbyPath))
    untrack(() => finalShellRead && void loadFinalShell(finalShellPath))
    if (hasRuntime)
      listPutty()
        .then((l) => (putty = l))
        .catch(() => (putty = null))
    // The browser preview has no ~/.ssh/config to read.
    if (!hasRuntime) {
      hosts = []
      return
    }
    listConfigHosts()
      .then((list) => (hosts = list))
      .catch((err: unknown) => {
        hosts = []
        error = toUserError(err).message
      })
  })

  async function showAnsible() {
    source = 'ansible'
    error = ''
    if (invPath || inv) return
    if (!hasRuntime) {
      inv = mockInventory()
      invPath = inv.path
      return
    }
    const p = await defaultInventory().catch(() => '')
    if (p) await loadInventory(p)
  }

  async function choose() {
    if (!hasRuntime) return
    const p = await pickInventory(d.chooseTitle).catch(() => '')
    if (p) await loadInventory(p)
  }

  async function loadInventory(p: string) {
    if (!hasRuntime) return
    invPath = p
    invLoading = true
    invError = ''
    invYAML = false
    try {
      const next = await listInventory(p)
      inv = next
      if (group && !next.groups.includes(group)) group = ''
      for (const name of [...picked]) {
        if (!next.hosts.some((h) => h.name === name && !h.exists)) picked.delete(name)
      }
    } catch (err) {
      const ue = toUserError(err)
      inv = null
      picked.clear()
      invError = ue.message
      invYAML = ue.code === 'INVENTORY_YAML_UNSUPPORTED'
    } finally {
      invLoading = false
    }
  }

  /** Keeps only the picks still listed and not saved yet. */
  function keepFree(set: SvelteSet<string>, l: AppListing) {
    const free = new Set(l.sessions.filter((s) => !s.exists).map((s) => s.id))
    for (const id of [...set]) if (!free.has(id)) set.delete(id)
  }

  async function showTabby() {
    source = 'tabby'
    error = ''
    if (!tabbyRead) await loadTabby('')
  }

  async function chooseTabby() {
    if (!hasRuntime) return
    const p = await pickTabbyConfig(d.tabbyChooseTitle).catch(() => '')
    if (p) await loadTabby(p)
  }

  async function loadTabby(p: string) {
    tabbyRead = true
    // The browser preview has no Tabby config to read.
    if (!hasRuntime) {
      tabby = mockTabby()
      tabbyPath = tabby.path
      return
    }
    tabbyPath = p
    tabbyLoading = true
    tabbyError = ''
    try {
      const next = await listTabby(p)
      tabby = next
      tabbyPath = next.path
      keepFree(tabbyPicked, next)
    } catch (err) {
      tabby = null
      tabbyPicked.clear()
      tabbyError = toUserError(err).message
      // The config found could not be read: still show which file it was.
      if (!p) tabbyPath = await tabbyConfigPath().catch(() => '')
    } finally {
      tabbyLoading = false
    }
  }

  async function showFinalShell() {
    source = 'finalshell'
    error = ''
    if (!finalShellRead) await loadFinalShell('')
  }

  async function chooseFinalShell() {
    if (!hasRuntime) return
    const p = await pickFinalShellFolder(d.finalShellChooseTitle).catch(() => '')
    if (p) await loadFinalShell(p)
  }

  async function loadFinalShell(p: string) {
    finalShellRead = true
    // The browser preview has no FinalShell folder to read.
    if (!hasRuntime) {
      finalShell = mockFinalShell()
      finalShellPath = finalShell.path
      return
    }
    finalShellPath = p
    finalShellLoading = true
    finalShellError = ''
    try {
      const next = await listFinalShell(p)
      finalShell = next
      finalShellPath = next.path
      keepFree(finalShellPicked, next)
    } catch (err) {
      finalShell = null
      finalShellPicked.clear()
      finalShellError = toUserError(err).message
      // The folder found could not be read: still show which one it was.
      if (!p) finalShellPath = await finalShellDir().catch(() => '')
    } finally {
      finalShellLoading = false
    }
  }

  function showVoltius() {
    source = 'voltius'
    error = ''
    // The browser preview has no export to read.
    if (!hasRuntime && !voltius) {
      voltius = mockVoltius(voltiusPasswords)
      voltiusPath = voltius.path
    }
  }

  async function chooseVoltius() {
    if (!hasRuntime) return
    const p = await pickVoltiusExport(d.voltiusChooseTitle).catch(() => '')
    if (!p) return
    voltiusPath = p
    voltius = null
    voltiusPicked.clear()
    passphrase = ''
    needPassphrase = false
    await loadVoltius('')
  }

  // Passwords are read only when asked: a change reads the file again, and an
  // encrypted one asks for its passphrase again, since it was not kept.
  async function setVoltiusPasswords(on: boolean) {
    voltiusPasswords = on
    if (!hasRuntime) {
      voltius = mockVoltius(on)
      return
    }
    // Go may hold the passwords of the last listing: let go of them first.
    await voltiusForget().catch(() => {})
    if (!voltiusPath) return
    voltius = null
    passphrase = ''
    needPassphrase = false
    await loadVoltius('')
  }

  async function openVoltius() {
    if (passphrase && !voltiusLoading) await loadVoltius(passphrase)
  }

  async function loadVoltius(pass: string) {
    voltiusLoading = true
    voltiusError = ''
    passphraseError = ''
    error = ''
    try {
      const next = await listVoltius(voltiusPath, pass, voltiusPasswords)
      // Go keeps the decrypted export until the import; the field need not.
      passphrase = ''
      needPassphrase = false
      voltius = next
      keepFree(voltiusPicked, next)
    } catch (err) {
      const ue = toUserError(err)
      voltius = null
      if (ue.code === 'IMPORT_PASSPHRASE_NEEDED') {
        needPassphrase = true
      } else if (ue.code === 'IMPORT_PASSPHRASE_WRONG') {
        needPassphrase = true
        passphraseError = ue.message
      } else {
        // Not about the passphrase: do not keep what was typed.
        passphrase = ''
        needPassphrase = false
        voltiusPicked.clear()
        voltiusError = ue.message
      }
    } finally {
      voltiusLoading = false
    }
  }

  function toggle(set: SvelteSet<string>, key: string, on: boolean) {
    if (on) set.add(key)
    else set.delete(key)
  }

  function close() {
    // A decrypted export is not kept once the dialog is gone.
    passphrase = ''
    voltiusPasswords = false
    voltius = null
    voltiusPicked.clear()
    if (hasRuntime) void voltiusForget().catch(() => {})
    ui.importDialog = false
  }

  /** What is picked in a tab: names, or ids for Tabby, Voltius and FinalShell. */
  function picksOf(s: Source): SvelteSet<string> {
    switch (s) {
      case 'ssh':
        return chosen
      case 'ansible':
        return picked
      case 'putty':
        return puttyPicked
      case 'tabby':
        return tabbyPicked
      case 'voltius':
        return voltiusPicked
      case 'finalshell':
        return finalShellPicked
    }
  }

  // A Voltius export waiting for its passphrase is not listed: nothing to import.
  const count = $derived(source === 'voltius' && !voltius ? 0 : picksOf(source).size)

  async function submit() {
    // The browser preview cannot save servers.
    if (!hasRuntime) return close()
    busy = true
    error = ''
    const from = source
    const want = new Set(picksOf(from))
    try {
      const added =
        from === 'ssh'
          ? await servers.importHosts([...want])
          : from === 'putty'
            ? await servers.importPutty([...want])
            : from === 'tabby'
              ? await servers.importTabby(tabby?.path ?? tabbyPath, [...want])
              : from === 'voltius'
                ? await servers.importVoltius(voltiusPath, [...want], voltiusPasswords)
                : from === 'finalshell'
                  ? await servers.importFinalShell(finalShell?.path ?? finalShellPath, [...want])
                  : await servers.importInventory(invPath, [...want])
      close()
      // Open the last imported host the user picked; its jump hosts came first.
      // Tabby, Voltius and FinalShell are picked by id, not by name: their last one is it.
      const byName = from !== 'tabby' && from !== 'voltius' && from !== 'finalshell'
      const last = (byName ? added.findLast((s) => want.has(s.name)) : undefined) ?? added.at(-1)
      if (last) servers.select(last.id)
    } catch (err) {
      const ue = toUserError(err)
      // Go let go of the export (changed, or kept too long): ask again.
      if (from === 'voltius' && ue.code === 'IMPORT_PASSPHRASE_NEEDED') {
        voltius = null
        needPassphrase = true
      }
      error = ue.message
    } finally {
      busy = false
    }
  }
</script>

<Dialog open={ui.importDialog} title={d.title} onclose={close} width={560}>
  <div class="segmented" role="radiogroup" aria-label={d.source}>
    <button
      type="button"
      role="radio"
      aria-checked={source === 'ssh'}
      onclick={() => {
        source = 'ssh'
        error = ''
      }}>{d.tabSSH}</button
    >
    <button
      type="button"
      role="radio"
      aria-checked={source === 'ansible'}
      onclick={() => void showAnsible()}>{d.tabAnsible}</button
    >
    {#if hasPutty}
      <button
        type="button"
        role="radio"
        aria-checked={source === 'putty'}
        onclick={() => {
          source = 'putty'
          error = ''
        }}>{d.tabPutty}</button
      >
    {/if}
    <button
      type="button"
      role="radio"
      aria-checked={source === 'tabby'}
      onclick={() => void showTabby()}>{d.tabTabby}</button
    >
    <button type="button" role="radio" aria-checked={source === 'voltius'} onclick={showVoltius}
      >{d.tabVoltius}</button
    >
    <button
      type="button"
      role="radio"
      aria-checked={source === 'finalshell'}
      onclick={() => void showFinalShell()}>{d.tabFinalShell}</button
    >
  </div>

  {#if source === 'ssh'}
    <p class="lead">{d.lead}</p>
    {#if hosts === null}
      <p class="muted">{d.loading}</p>
    {:else if hosts.length === 0 && !error}
      <p class="muted">{d.empty}</p>
    {:else if hosts.length > 0}
      <label class="row all">
        <input
          type="checkbox"
          checked={available.length > 0 && chosen.size === available.length}
          disabled={available.length === 0}
          onchange={(e) => {
            chosen.clear()
            if (e.currentTarget.checked) for (const h of available) chosen.add(h.alias)
          }}
        />
        <span>{d.selectAll}</span>
      </label>
      {#if hosts.some((h) => h.knownHosts)}
        <p class="hint">{d.knownHostsLead}</p>
      {/if}
      <ul class="list">
        {#each hosts as h (h.alias)}
          <li>
            <label class="row" class:exists={h.exists || h.gitOnly}>
              <input
                type="checkbox"
                disabled={h.exists || h.gitOnly}
                checked={!h.gitOnly && (h.exists || chosen.has(h.alias))}
                onchange={(e) => toggle(chosen, h.alias, e.currentTarget.checked)}
              />
              <span class="name">{h.alias}</span>
              <span class="addr mono">{h.user}@{h.hostName}{h.port === 22 ? '' : `:${h.port}`}</span
              >
              {#if h.exists}
                <span class="tag">{d.exists}</span>
              {:else if h.proxyJump}
                <span class="tag">{d.via(h.proxyJump)}</span>
              {/if}
              {#if h.proxyCommand && !h.proxyJump}
                <span class="tag">{d.proxy}</span>
              {/if}
              {#if h.knownHosts && !h.exists}
                <span class="tag">{d.knownHosts}</span>
              {/if}
              {#if h.gitOnly}
                <span class="tag" title={d.gitOnlyHint}>{d.gitOnly}</span>
              {/if}
            </label>
          </li>
        {/each}
      </ul>
      {#if available.some((h) => h.proxyJump)}
        <p class="muted">{d.jumpNote}</p>
      {/if}
    {/if}
  {:else if source === 'putty' && putty}
    <p class="lead">{d.puttyLead}</p>
    {#if putty.sessions.length > 0}
      <label class="row all">
        <input
          type="checkbox"
          checked={puttyFree.length > 0 && puttyPicked.size === puttyFree.length}
          disabled={puttyFree.length === 0}
          onchange={(e) => {
            puttyPicked.clear()
            if (e.currentTarget.checked) for (const s of puttyFree) puttyPicked.add(s.name)
          }}
        />
        <span>{d.selectAll}</span>
      </label>
      <ul class="list">
        {#each putty.sessions as s (s.name)}
          <li>
            <label class="row" class:exists={s.exists}>
              <input
                type="checkbox"
                disabled={s.exists}
                checked={s.exists || puttyPicked.has(s.name)}
                onchange={(e) => toggle(puttyPicked, s.name, e.currentTarget.checked)}
              />
              <span class="name">{s.name}</span>
              <span class="addr mono"
                >{s.user ? `${s.user}@` : ''}{s.address}{s.port === 22 ? '' : `:${s.port}`}</span
              >
              {#if s.exists}<span class="tag">{d.exists}</span>{/if}
            </label>
            {#each s.notes ?? [] as n (n)}
              <p class="note">{d.puttyNotes[n]}</p>
            {/each}
          </li>
        {/each}
      </ul>
    {/if}
    {#if putty.skipped.length > 0}
      <details class="skipped">
        <summary>{d.skipped(putty.skipped.length)}</summary>
        <ul>
          {#each putty.skipped as s (s.name)}
            <li><span class="name">{s.name}</span> · {d.puttySkips[s.reason]}</li>
          {/each}
        </ul>
      </details>
    {/if}
  {:else if source === 'tabby'}
    <p class="lead">{d.tabbyLead}</p>
    <div class="file">
      <!-- Not "not found" while the first look for it runs. -->
      <span class="path mono" title={tabbyPath}
        >{tabbyPath || (tabbyLoading ? '…' : d.tabbyNotFound)}</span
      >
      <button
        type="button"
        class="btn"
        disabled={!hasRuntime || tabbyLoading}
        onclick={() => void chooseTabby()}>{d.choose}</button
      >
    </div>
    {#if tabbyError}
      <p class="error" role="alert">{tabbyError}</p>
    {:else if tabby}
      {#if tabby.path && tabby.sessions.length === 0}
        <p class="muted">{d.tabbyEmpty}</p>
      {/if}
      <AppSessionList listing={tabby} picked={tabbyPicked} app="Tabby" />
    {/if}
  {:else if source === 'finalshell'}
    <p class="lead">{d.finalShellLead}</p>
    <div class="file">
      <!-- Not "not found" while the first look for it runs. -->
      <span class="path mono" title={finalShellPath}
        >{finalShellPath || (finalShellLoading ? '…' : d.finalShellNotFound)}</span
      >
      <button
        type="button"
        class="btn"
        disabled={!hasRuntime || finalShellLoading}
        onclick={() => void chooseFinalShell()}>{d.chooseFolder}</button
      >
    </div>
    {#if finalShellError}
      <p class="error" role="alert">{finalShellError}</p>
    {:else if finalShell}
      {#if finalShell.path && finalShell.sessions.length === 0}
        <p class="muted">{d.finalShellEmpty}</p>
      {/if}
      <AppSessionList listing={finalShell} picked={finalShellPicked} app="FinalShell" />
    {/if}
  {:else if source === 'voltius'}
    <p class="lead">{d.voltiusLead}</p>
    <div class="file">
      <span class="path mono" title={voltiusPath}>{voltiusPath || d.voltiusNoFile}</span>
      <button
        type="button"
        class="btn"
        disabled={!hasRuntime || voltiusLoading}
        onclick={() => void chooseVoltius()}>{d.choose}</button
      >
    </div>
    <label class="check">
      <input
        type="checkbox"
        checked={voltiusPasswords}
        disabled={voltiusLoading || busy}
        onchange={(e) => void setVoltiusPasswords(e.currentTarget.checked)}
      />
      <span>{d.voltiusPasswords}</span>
    </label>
    <p class="hint">{d.voltiusPasswordsHint}</p>
    {#if needPassphrase}
      <form
        class="pass"
        onsubmit={(e) => {
          e.preventDefault()
          void openVoltius()
        }}
      >
        <label>
          <span>{d.voltiusPassphrase}</span>
          <input
            class="input"
            type="password"
            autocomplete="off"
            aria-invalid={passphraseError ? 'true' : undefined}
            bind:value={passphrase}
            {@attach (el) => el.focus()}
          />
        </label>
        <button type="submit" class="btn" disabled={!passphrase || voltiusLoading}
          >{d.voltiusOpen}</button
        >
      </form>
      {#if passphraseError}<p class="error" role="alert">{passphraseError}</p>{/if}
    {:else if voltiusError}
      <p class="error" role="alert">{voltiusError}</p>
    {:else if voltius}
      {#if voltius.sessions.length === 0}
        <p class="muted">{d.voltiusEmpty}</p>
      {/if}
      <AppSessionList listing={voltius} picked={voltiusPicked} app="Voltius" />
    {/if}
  {:else}
    <p class="lead">{d.ansibleLead}</p>
    <div class="file">
      <span class="path mono" title={invPath}>{invPath || d.noFile}</span>
      <button type="button" class="btn" disabled={!hasRuntime} onclick={() => void choose()}
        >{d.choose}</button
      >
    </div>

    {#if invLoading}
      <p class="muted">{d.loadingInventory}</p>
    {:else if invError}
      <p class="error" role="alert">{invError}</p>
      {#if invYAML}
        <button type="button" class="btn link" onclick={() => openURL(ISSUES_URL)}
          >{d.askYAML}</button
        >
      {/if}
    {:else if inv && inv.hosts.length === 0 && inv.skipped.length === 0}
      <p class="muted">{d.emptyInventory}</p>
    {:else if inv}
      {#if inv.groups.length > 1}
        <div class="groups" role="radiogroup" aria-label={d.groups}>
          <button
            type="button"
            role="radio"
            class="chip"
            aria-checked={group === ''}
            onclick={() => (group = '')}>{d.allGroups}</button
          >
          {#each inv.groups as g (g)}
            <button
              type="button"
              role="radio"
              class="chip"
              aria-checked={group === g}
              onclick={() => (group = g)}>{g}<span class="count">{counts.get(g) ?? 0}</span></button
            >
          {/each}
        </div>
      {/if}
      {#if shown.length > 0}
        <label class="row all">
          <input
            type="checkbox"
            checked={shownFree.length > 0 && shownFree.every((h) => picked.has(h.name))}
            disabled={shownFree.length === 0}
            onchange={(e) => {
              const on = e.currentTarget.checked
              for (const h of shownFree) toggle(picked, h.name, on)
            }}
          />
          <span>{group ? d.selectGroup(group) : d.selectAll}</span>
        </label>
        <ul class="list">
          {#each shown as h (h.name)}
            <li>
              <label class="row" class:exists={h.exists}>
                <input
                  type="checkbox"
                  disabled={h.exists}
                  checked={h.exists || picked.has(h.name)}
                  onchange={(e) => toggle(picked, h.name, e.currentTarget.checked)}
                />
                <span class="name">{h.name}</span>
                <span class="addr mono">{address(h)}</span>
                {#if h.exists}
                  <span class="tag">{d.exists}</span>
                {:else if h.proxyJump}
                  <span class="tag">{d.via(h.proxyJump)}</span>
                {/if}
              </label>
              {#each h.notes ?? [] as n (n.code)}
                <p class="note">{issueText(n)}</p>
              {/each}
            </li>
          {/each}
        </ul>
      {/if}
      {#if shownFree.some((h) => h.proxyJump)}
        <p class="muted">{d.jumpNote}</p>
      {/if}
      {#if inv.skipped.length > 0}
        <details class="skipped">
          <summary>{d.skipped(inv.skipped.length)}</summary>
          <ul>
            {#each inv.skipped as s (s.name)}
              <li><span class="name">{s.name}</span> · {issueText(s.issue)}</li>
            {/each}
          </ul>
        </details>
      {/if}
    {/if}
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={close}>{d.cancel}</button>
    <button type="button" class="btn btn-primary" disabled={busy || count === 0} onclick={submit}
      >{d.submit(count)}</button
    >
  {/snippet}
</Dialog>

<style>
  .lead,
  .muted {
    margin: 0 0 10px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .segmented {
    display: flex;
    margin-bottom: 12px;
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

  .file {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 10px;
  }

  .path {
    flex: 1;
    min-width: 0;
    padding: 5px 8px;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-size: var(--text-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .groups {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 8px;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    border: 0;
    border-radius: 999px;
    padding: 3px 10px;
    background: var(--fill-soft);
    font-size: var(--text-xs);
  }

  .chip[aria-checked='true'] {
    background: var(--accent);
    color: var(--fg-on-accent);
  }

  .count {
    opacity: 0.7;
  }

  .list {
    list-style: none;
    margin: 0 0 10px;
    padding: 4px;
    max-height: 300px;
    overflow: auto;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
  }

  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 6px;
    font-size: var(--text-sm);
  }

  .all {
    padding-inline: 10px;
  }

  .exists {
    opacity: 0.55;
  }

  .name {
    font-weight: 600;
  }

  .addr {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
  }

  .tag {
    font-size: var(--text-xs);
    color: var(--fg-subtle);
  }

  .note {
    margin: -3px 0 4px 30px;
    font-size: var(--text-xs);
    color: var(--warn);
  }

  .skipped {
    margin-bottom: 10px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .skipped summary {
    cursor: pointer;
  }

  .skipped ul {
    margin: 6px 0 0;
    padding-left: 18px;
  }

  .skipped li {
    padding: 2px 0;
  }

  .error {
    margin: 0 0 8px;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .link {
    margin-bottom: 8px;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--text-sm);
  }

  .hint {
    margin: 2px 0 10px 24px;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .pass {
    display: flex;
    align-items: flex-end;
    gap: 8px;
    margin-bottom: 10px;
  }

  .pass label {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 4px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .spacer {
    flex: 1;
  }
</style>
