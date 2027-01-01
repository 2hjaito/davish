<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity'

  import type {
    ActionPlan,
    ComposeAction,
    Container,
    ContainerAction,
    ContainerStats,
  } from '../../lib/api/docker'
  import { copyText } from '../../lib/api/clipboard'
  import { toUserError } from '../../lib/api/errors'
  import { withSudo } from '../../lib/stores/sudoPrompt.svelte'
  import { formatBytes, formatPct } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import ActionMenu from '../../lib/ui/ActionMenu.svelte'
  import ConfirmCommand from '../../lib/ui/ConfirmCommand.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import {
    openFileInEditor,
    openInBrowser,
    openLogs,
    openTerminalAt,
  } from '../../lib/wm/intents.svelte'
  import { backend } from './backend'
  import { caps } from '../../lib/stores/caps.svelte'
  import { servers } from '../../lib/stores/servers.svelte'
  import { containerRefused } from '../../lib/shell/rights'
  import {
    ago,
    canDo,
    type Group,
    groupHealth,
    groups,
    health,
    parsePorts,
    unhealthy,
  } from './containers'
  import StackCard from './StackCard.svelte'
  import StackLogo from './StackLogo.svelte'
  import { imageTech } from './tech'
  import { techIcons } from '../../lib/ui/techIcons'

  interface Props {
    serverID: string
    containers: readonly Container[]
    stats: Record<string, ContainerStats>
    /** Opens a container's detail page. */
    onopen: (name: string) => void
    /** Shows an image's layers. */
    onimage: (ref: string) => void
    onchanged: () => void
    /** Cards, one per compose project or lone container, or the table. */
    view?: 'cards' | 'rows'
    /** Shows every group open: a short list of problems must not fold away. */
    unfolded?: boolean
    /** Why a container is unhealthy, by name: the check's last words. */
    why?: Record<string, string>
  }

  let {
    serverID,
    containers,
    stats,
    onopen,
    onimage,
    onchanged,
    view = 'rows',
    unfolded: allOpen = false,
    why = {},
  }: Props = $props()

  const d = t.docker

  // Single containers granted by the Users app (ADR 0060): an action the
  // account's sudo leaves out is dimmed, with the reason, instead of failing.
  const accountCaps = $derived(
    caps.of(serverID, servers.list.find((x) => x.id === serverID)?.state === 'connected'),
  )
  const refused = (c: Container, action: string) => containerRefused(accountCaps, action, c.name)
  const tipFor = (c: Container, action: string, label: string) =>
    refused(c, action) ? t.launchpad.noSudoFor : label
  const tb = t.docker.table
  // Compose projects start folded, like Docker Desktop.
  const unfolded = new SvelteSet<string>()

  let confirming = $state.raw<ActionPlan | null>(null)
  let busy = $state<string | null>(null)
  let error = $state('')
  let runLine = $state.raw<{ name: string; command: string; public: string[] } | null>(null)
  /** The command to run with sudo, after the server refused for lack of root. */
  let sudo = $state('')

  const shown = $derived(groups(containers))

  const running = (c: Container) =>
    c.state === 'running' || c.state === 'restarting' || c.state === 'paused'

  function sum(g: Group, f: (s: ContainerStats) => number): number | undefined {
    const ss = g.containers.map((c) => stats[c.id]).filter((s) => s !== undefined)
    return ss.length ? ss.reduce((a, s) => a + f(s), 0) : undefined
  }

  async function act(c: Container, action: ContainerAction) {
    error = ''
    sudo = ''
    try {
      const plan = await backend.plan(serverID, c.name, action)
      if (plan.confirm) confirming = plan
      else await run(plan)
    } catch (e) {
      error = toUserError(e).message
    }
  }

  async function run(plan: ActionPlan) {
    confirming = null
    busy = plan.name
    try {
      if (
        !(await withSudo(serverID, plan.sudo, () => backend.act(serverID, plan.name, plan.action)))
      )
        return
      onchanged()
    } catch (e) {
      const ue = toUserError(e)
      if (ue.code === 'CMD_NEEDS_ROOT') sudo = plan.sudo
      else error = ue.message
    } finally {
      busy = null
    }
  }

  function menu(c: Container) {
    return [
      { label: tb.details, run: () => onopen(c.name) },
      { label: `${d.copyRun.label}…`, run: () => void showRun(c) },
      { label: tb.logs, run: () => openLogs(serverID, { kind: 'docker', target: c.name }) },
      {
        label: tb.shell,
        disabled: c.state !== 'running',
        run: () => openTerminalAt(serverID, undefined, `docker exec -it ${c.name} sh`),
      },
      null,
      {
        label: `${d.actions.restart}…`,
        disabled: !canDo(c.state, 'restart') || refused(c, 'restart'),
        run: () => void act(c, 'restart'),
      },
      {
        label: `${d.actions.rm}…`,
        danger: true,
        disabled: running(c) || refused(c, 'rm'),
        run: () => void act(c, 'rm'),
      },
    ]
  }

  async function showRun(c: Container) {
    try {
      runLine = { name: c.name, ...(await backend.runCommand(serverID, c.name)) }
    } catch (e) {
      error = toUserError(e).message
    }
  }

  async function compose(g: Group, action: ComposeAction) {
    const c = g.containers[0]
    try {
      const cmd = await backend.composeCommand(
        serverID,
        g.project ?? '',
        c?.projectDir ?? '',
        c?.projectFile ?? '',
        action,
      )
      openTerminalAt(serverID, c?.projectDir || undefined, cmd)
    } catch (e) {
      error = toUserError(e).message
    }
  }

  // Compose commands are typed into a terminal: the user reads them and
  // presses Enter (.claude/docs/SECURITY.md).
  function projectMenu(g: Group) {
    const c = g.containers[0]
    const known = !!c?.projectDir
    const file = {
      label: d.compose.file,
      disabled: !c?.projectFile,
      run: () => c?.projectFile && openFileInEditor(serverID, c.projectFile),
    }
    return [
      { label: d.compose.up, disabled: !known, run: () => void compose(g, 'up') },
      { label: d.compose.pull, disabled: !known, run: () => void compose(g, 'pull') },
      { label: d.compose.restart, run: () => void compose(g, 'restart') },
      file,
      null,
      { label: d.compose.down, danger: true, run: () => void compose(g, 'down') },
    ]
  }

  const kind = $derived(confirming?.action ?? 'stop')
</script>

{#snippet logo(tech: ReturnType<typeof imageTech>, letter: string)}
  {#if tech}
    {@const l = techIcons[tech]}
    <span class="dk-logo" style:color={l.color ?? 'var(--fg)'} title={tech}>
      <Icon def={l} size={16} />
    </span>
  {:else}
    <span class="dk-logo dk-letter" aria-hidden="true">{letter.slice(0, 1).toUpperCase()}</span>
  {/if}
{/snippet}

{#snippet row(c: Container, child: boolean)}
  {@const s = stats[c.id]}
  {@const ports = parsePorts(c.ports)}
  {@const label = child && c.service ? c.service : c.name}
  <tr class:dk-child={child} onclick={() => onopen(c.name)}>
    <td class="dk-name">
      <div class="dk-who">
        {@render logo(imageTech(c.image), label)}
        <div class="dk-lines">
          <span class="dk-title" title={c.name}>{label}</span>
          <button
            class="dk-link dk-sub"
            title={c.image}
            onclick={(e) => {
              e.stopPropagation()
              onimage(
                c.image.includes(':') || c.image.startsWith('sha256')
                  ? c.image
                  : `${c.image}:latest`,
              )
            }}>{c.image}</button
          >
        </div>
      </div>
    </td>
    <td class="dk-status" title={c.status}>
      <span class="dk-dot {health(c.state, unhealthy(c))}"></span>
      {d.states[c.state] ?? c.state}
      {#if why[c.name]}
        <span class="dk-why" title={why[c.name]}>{why[c.name]}</span>
      {/if}
    </td>
    <td class="c-ports">
      {#each ports as p (`${p.host}:${p.container}`)}
        {#if p.host}
          <button
            class="dk-port"
            title={tb.openPort(p.host)}
            onclick={(e) => {
              e.stopPropagation()
              openInBrowser(serverID, p.host ?? 0)
            }}>{p.host}→{p.container}</button
          >
        {:else}
          <span class="dk-port off">{p.container}</span>
        {/if}
      {:else}
        <span class="muted">—</span>
      {/each}
    </td>
    <td class="num c-cpu">{s ? formatPct(s.cpu) : '—'}</td>
    <td class="num c-ram">{s ? formatBytes(s.memUsed) : '—'}</td>
    <td class="muted c-created">{c.runningFor ? ago(c.runningFor) : '—'}</td>
    <td>
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="dk-actions" onclick={(e) => e.stopPropagation()}>
        <button
          class="icon-btn"
          aria-label={d.actions.restart}
          title={tipFor(c, 'restart', d.actions.restart)}
          disabled={busy === c.name || !canDo(c.state, 'restart') || refused(c, 'restart')}
          onclick={() => void act(c, 'restart')}><Icon name="refresh" size={13} /></button
        >
        {#if running(c)}
          <button
            class="icon-btn danger"
            aria-label={d.actions.stop}
            title={tipFor(c, 'stop', d.actions.stop)}
            disabled={busy === c.name || refused(c, 'stop')}
            onclick={() => void act(c, 'stop')}><Icon name="stop" size={13} /></button
          >
        {:else}
          <button
            class="icon-btn go"
            aria-label={d.actions.start}
            title={tipFor(c, 'start', d.actions.start)}
            disabled={busy === c.name || !canDo(c.state, 'start') || refused(c, 'start')}
            onclick={() => void act(c, 'start')}><Icon name="play" size={14} /></button
          >
        {/if}
        <button
          class="icon-btn danger"
          aria-label={d.actions.rm}
          disabled={running(c) || busy === c.name || refused(c, 'rm')}
          title={running(c) ? tb.stopFirst : tipFor(c, 'rm', d.actions.rm)}
          onclick={() => void act(c, 'rm')}><Icon name="trash" size={13} /></button
        >
        <ActionMenu label={tb.more(c.name)} actions={menu(c)} />
      </div>
    </td>
  </tr>
{/snippet}

{#if error}
  <div class="dk-banner error">
    <Icon name="warning" size={14} /><span class="grow">{error}</span>
  </div>
{/if}
{#if sudo}
  <div class="dk-banner">
    <span class="grow">{t.common.needsRoot}</span>
    <button class="btn" onclick={() => (openTerminalAt(serverID, undefined, sudo), (sudo = ''))}
      >{t.common.runInTerminal}</button
    >
  </div>
{/if}

<div class="dk-scroll">
  {#if shown.length === 0}
    <p class="dk-empty">{d.noMatch}</p>
  {:else if view === 'cards'}
    <div class="dk-cards">
      {#each shown as g (g.key)}
        {@const lone = g.project ? undefined : g.containers[0]}
        <StackCard
          {serverID}
          group={g}
          {stats}
          {busy}
          open={!!g.project && (allOpen || unfolded.has(g.project))}
          actions={lone ? menu(lone) : projectMenu(g)}
          {menu}
          {refused}
          ontoggle={() => {
            const p = g.project ?? ''
            if (unfolded.has(p)) unfolded.delete(p)
            else unfolded.add(p)
          }}
          {onopen}
          onact={(c, a) => void act(c, a)}
        />
      {/each}
    </div>
  {:else}
    <table class="dk-table dk-containers">
      <thead>
        <tr>
          <th>{tb.name}</th>
          <th>{tb.status}</th>
          <th class="c-ports">{tb.ports}</th>
          <th class="num c-cpu">CPU</th>
          <th class="num c-ram">RAM</th>
          <th class="c-created">{tb.created}</th>
          <th class="num">{tb.actions}</th>
        </tr>
      </thead>
      <tbody>
        {#each shown as g (g.key)}
          {#if g.project}
            {@const open = allOpen || unfolded.has(g.project)}
            {@const cpu = sum(g, (s) => s.cpu)}
            {@const mem = sum(g, (s) => s.memUsed)}
            {@const up = g.containers.filter((c) => c.state === 'running').length}
            <tr
              class="dk-group"
              onclick={() =>
                open ? unfolded.delete(g.project ?? '') : unfolded.add(g.project ?? '')}
            >
              <td class="dk-name">
                <div class="dk-who">
                  <button
                    class="dk-chevron"
                    class:open
                    aria-label={open ? tb.fold : tb.unfold}
                    aria-expanded={open}><Icon name="chevronRight" size={13} /></button
                  >
                  <StackLogo {serverID} group={g} size={28} letter={g.project} />
                  <div class="dk-lines">
                    <span class="dk-title">{g.project}</span>
                    <span class="dk-sub"
                      ><span class="dk-dot {groupHealth(g)}"></span>
                      {tb.compose(up, g.containers.length)}</span
                    >
                  </div>
                </div>
              </td>
              <td></td>
              <td class="c-ports"></td>
              <td class="num c-cpu">{cpu !== undefined ? formatPct(cpu) : ''}</td>
              <td class="num c-ram">{mem !== undefined ? formatBytes(mem) : ''}</td>
              <td class="c-created"></td>
              <td class="num" onclick={(e) => e.stopPropagation()}>
                <div class="dk-actions">
                  <ActionMenu label={d.compose.more(g.project)} actions={projectMenu(g)} />
                </div>
              </td>
            </tr>
            {#if open}
              {#each g.containers as c (c.id)}{@render row(c, true)}{/each}
            {/if}
          {:else}
            {@render row(g.containers[0] as Container, false)}
          {/if}
        {/each}
      </tbody>
    </table>
  {/if}
</div>

<ConfirmCommand
  command={runLine?.command ?? null}
  title={runLine ? d.copyRun.title(runLine.name) : ''}
  body={runLine?.public.length ? d.copyRun.bodyPublic(runLine.public.join(', ')) : d.copyRun.body}
  action={d.copyRun.copy}
  tone="primary"
  onclose={() => (runLine = null)}
  onconfirm={() => {
    if (runLine) void copyText(runLine.command)
    runLine = null
  }}
/>
<ConfirmCommand
  command={confirming?.command ?? null}
  title={confirming ? d.confirmTitle[kind === 'start' ? 'stop' : kind](confirming.name) : ''}
  body={d.confirmBody[kind === 'start' ? 'stop' : kind]}
  action={d.actions[kind]}
  onclose={() => (confirming = null)}
  onconfirm={() => confirming && void run(confirming)}
/>
