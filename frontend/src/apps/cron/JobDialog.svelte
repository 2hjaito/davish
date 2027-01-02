<script lang="ts">
  import { untrack } from 'svelte'

  import type { CronChange, CronJob, CronPreview } from '../../lib/api/cron'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { backend } from './backend'
  import { describe } from './describe'
  import { formatRun } from './when'
  import { splitNotify, withNotify } from './notifyLine'
  import { DEFAULT, type Pick, runFile, splitLine, toCron, toPick } from './pick'
  import SchedulePicker from './SchedulePicker.svelte'
  import ScriptPicker from './ScriptPicker.svelte'
  import { type Channel, notifyStatus } from '../../lib/api/notify'

  interface Props {
    serverID: string
    /** Open for a new job ('new'), an existing one, or closed (null). */
    job: CronJob | 'new' | null
    /** A new job may go in root's crontab, through sudo. */
    canRoot: boolean
    zone: string
    busy: boolean
    /** Why the last plan failed. */
    error: string
    onclose: () => void
    onsubmit: (c: CronChange) => void
  }

  let { serverID, job, canRoot, zone, busy, error, onclose, onsubmit }: Props = $props()

  /** Whose crontab a new job goes in; an edit keeps the job's own. */
  let target = $state<'user' | 'root'>('user')

  let schedule = $state('')
  let command = $state('')
  let browsing = $state(false)
  let preview = $state.raw<CronPreview | null>(null)
  let bad = $state(false)

  // The pickers and the cron text are two views of `schedule`. A choice in
  // the pickers writes it; text typed or pasted is read back once Go has
  // parsed it, and is never rewritten by looking at it in the pickers.
  let tab = $state<'pick' | 'code'>('pick')
  let pick = $state.raw<Pick | null>(DEFAULT)
  let last = $state.raw<Pick>(DEFAULT)
  /** The schedule the pickers show; not state, only compared. */
  let drawn = ''
  let opened = false

  function choose(p: Pick) {
    pick = last = p
    schedule = drawn = toCron(p)
  }

  function read(raw: string, s: CronPreview['schedule'] | null, opening: boolean) {
    if (raw === drawn) return
    drawn = raw
    pick = s && toPick(s, last)
    if (pick) last = pick
    else if (opening) tab = 'code'
  }

  /** A whole crontab line pasted as the schedule fills in the command too. */
  function paste(e: ClipboardEvent) {
    const line = splitLine(e.clipboardData?.getData('text') ?? '')
    if (!line) return
    e.preventDefault()
    schedule = line.schedule
    command = line.command
  }
  const listId = $props.id()

  // "Report a failure through": the Notify channels this login has (ADR
  // 0056). Not for root's crontab, whose $HOME has no davish-notify.
  let channels = $state.raw<Channel[]>([])
  let notifyOn = $state('')
  const forRoot = $derived(
    (job === 'new' && target === 'root') || (!!job && job !== 'new' && job.source === 'root'),
  )
  $effect(() => {
    if (!job) return
    const id = serverID
    notifyStatus(id).then(
      (st) => id === serverID && (channels = st.channels),
      () => (channels = []),
    )
  })

  $effect(() => {
    const j = job
    untrack(() => {
      schedule = j && j !== 'new' ? j.schedule.raw : '0 3 * * *'
      const split = j && j !== 'new' ? splitNotify(j.command) : null
      command = split ? split.command : j && j !== 'new' ? j.command : ''
      notifyOn = split?.channel ?? ''
      target = 'user'
      browsing = false
      tab = 'pick'
      pick = last = DEFAULT
      drawn = j === 'new' ? schedule : ''
      opened = false
    })
  })

  // Parsed by Go as the user types, a moment after they stop.
  $effect(() => {
    const raw = schedule
    if (!job) return
    const timer = setTimeout(() => {
      backend.preview(raw, zone).then(
        (p) => {
          if (raw !== schedule) return
          preview = p
          bad = false
          read(raw, p.schedule, !opened)
          opened = true
        },
        () => {
          if (raw !== schedule) return
          preview = null
          bad = true
          read(raw, null, !opened)
          opened = true
        },
      )
    }, 200)
    return () => clearTimeout(timer)
  })

  // An unescaped % ends the command in cron and feeds the rest to stdin.
  const percent = $derived(/(^|[^\\])%/.test(command))
  const ready = $derived(!bad && preview !== null && command.trim() !== '' && !busy)

  function submit(e: SubmitEvent) {
    e.preventDefault()
    if (!ready || !job) return
    onsubmit({
      source: job === 'new' ? target : job.source === 'root' ? 'root' : 'user',
      op: job === 'new' ? 'add' : 'edit',
      id: job === 'new' ? '' : job.id,
      schedule: schedule.trim(),
      command: notifyOn && !forRoot ? withNotify(command, notifyOn) : command.trim(),
    })
  }
</script>

<Dialog
  open={job !== null}
  title={job === 'new' ? t.cron.dialogAdd : t.cron.dialogEdit}
  width={520}
  {onclose}
>
  <form id="{listId}-form" onsubmit={submit}>
    {#if job === 'new' && canRoot}
      <label class="field">
        <span>{t.cron.target}</span>
        <select class="input" bind:value={target}>
          <option value="user">{t.cron.mine}</option>
          <option value="root">{t.cron.rootSource}</option>
        </select>
      </label>
    {/if}
    {#if (job === 'new' && target === 'root') || (job && job !== 'new' && job.source === 'root')}
      <p class="warn">{t.cron.rootWarn}</p>
    {/if}
    <div class="head">
      <span id="{listId}-schedule">{t.cron.schedule}</span>
      <div class="segmented" role="group" aria-labelledby="{listId}-schedule">
        <button type="button" aria-pressed={tab === 'pick'} onclick={() => (tab = 'pick')}
          >{t.cron.tabPick}</button
        >
        <button type="button" aria-pressed={tab === 'code'} onclick={() => (tab = 'code')}
          >{t.cron.tabCode}</button
        >
      </div>
    </div>
    {#if tab === 'pick'}
      <SchedulePicker {pick} {last} {zone} onpick={choose} />
    {:else}
      <input
        class="input mono"
        type="text"
        bind:value={schedule}
        onpaste={paste}
        aria-labelledby="{listId}-schedule"
        aria-describedby="{listId}-hint"
        placeholder="0 3 * * *"
        spellcheck="false"
        autocomplete="off"
      />
      <p class="hint" id="{listId}-hint">{t.cron.scheduleHint} {t.cron.pasteHint}</p>
    {/if}
    <p class="preview" class:bad aria-live="polite">
      {#if bad}{t.cron.invalidSchedule}
      {:else if preview}
        {@const words = describe(preview.schedule)}
        <strong>{words}</strong>
        {#if preview.next[0]}· {t.cron.preview(formatRun(preview.next[0], zone))}{/if}
        {#if tab === 'pick' && words !== schedule}<code dir="ltr">{schedule}</code>{/if}
      {/if}
    </p>
    <div class="head">
      <label for="{listId}-command">{t.cron.command}</label>
      <button
        type="button"
        class="btn btn-sm"
        aria-expanded={browsing}
        onclick={() => (browsing = !browsing)}>{t.cron.chooseFile}</button
      >
    </div>
    {#if browsing}
      <ScriptPicker
        {serverID}
        onpick={(e) => {
          command = runFile(e.path, e.perm)
          browsing = false
        }}
      />
    {/if}
    <input
      id="{listId}-command"
      class="input mono"
      type="text"
      bind:value={command}
      placeholder={t.cron.commandHint}
      spellcheck="false"
      autocomplete="off"
    />
    {#if percent}<p class="warn">{t.cron.percentWarning}</p>{/if}
    {#if channels.length > 0 && !forRoot}
      <label class="field">
        <span>{t.cron.notifyOn}</span>
        <select class="input" bind:value={notifyOn}>
          <option value="">{t.cron.notifyNone}</option>
          {#each channels as ch (ch.name)}
            <option value={ch.name}>{ch.name} · {t.notify.kinds[ch.kind]}</option>
          {/each}
        </select>
      </label>
      {#if notifyOn}<p class="hint">{t.cron.notifyHint}</p>{/if}
    {/if}
    {#if error}<p class="warn" role="alert">{error}</p>{/if}
  </form>

  {#snippet footer()}
    <span class="spacer"></span>
    <button type="button" class="btn" onclick={onclose}>{t.common.cancel}</button>
    <button type="submit" form="{listId}-form" class="btn btn-primary" disabled={!ready}>
      {busy ? t.cron.planning : t.cron.continue}
    </button>
  {/snippet}
</Dialog>

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    font-size: var(--text-sm);
  }

  .head > span,
  .head > label {
    color: var(--fg-label);
    font-weight: 500;
  }

  .segmented {
    display: flex;
    padding: 2px;
    border-radius: 8px;
    background: var(--fill-soft);
  }

  .segmented button {
    padding: 2px 10px;
    border: 0;
    border-radius: 6px;
    background: none;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .segmented button[aria-pressed='true'] {
    background: var(--content-bg);
    color: var(--fg);
    font-weight: 600;
    box-shadow: var(--switch-knob-shadow);
  }

  .preview code {
    white-space: nowrap;
    margin-inline-start: 6px;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
  }

  .preview {
    min-height: 18px;
    margin: 0 0 4px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .preview strong {
    color: var(--fg);
    font-weight: 600;
  }

  .preview.bad,
  .warn {
    color: var(--danger);
  }

  .warn {
    margin: 0;
    font-size: var(--text-xs);
    line-height: 1.4;
  }

  .spacer {
    flex: 1;
  }

  .hint {
    margin: 0;
    font-size: var(--text-xs);
    line-height: 1.4;
    color: var(--fg-muted);
  }
</style>
