<script lang="ts">
  import { untrack } from 'svelte'

  import type { CronChange, CronJob, CronPreview } from '../../lib/api/cron'
  import { t } from '../../lib/i18n'
  import Dialog from '../../lib/ui/Dialog.svelte'
  import { backend } from './backend'
  import { describe } from './describe'
  import { formatRun } from './when'
  import { splitNotify, withNotify } from './notifyLine'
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
  let preview = $state.raw<CronPreview | null>(null)
  let bad = $state(false)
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
        },
        () => {
          if (raw !== schedule) return
          preview = null
          bad = true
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
    <label class="field">
      <span>{t.cron.schedule}</span>
      <input
        class="input mono"
        type="text"
        bind:value={schedule}
        placeholder={t.cron.scheduleHint}
        spellcheck="false"
        autocomplete="off"
      />
    </label>
    <div class="presets">
      {#each t.cron.presets as [raw, label] (raw)}
        <button
          type="button"
          class="chip"
          aria-pressed={schedule.trim() === raw}
          onclick={() => (schedule = raw)}>{label}</button
        >
      {/each}
    </div>
    <p class="preview" class:bad aria-live="polite">
      {#if bad}{t.cron.invalidSchedule}
      {:else if preview}
        <strong>{describe(preview.schedule)}</strong>
        {#if preview.next[0]}· {t.cron.preview(formatRun(preview.next[0], zone))}{/if}
      {/if}
    </p>
    <label class="field">
      <span>{t.cron.command}</span>
      <input
        class="input mono"
        type="text"
        bind:value={command}
        placeholder={t.cron.commandHint}
        spellcheck="false"
        autocomplete="off"
      />
    </label>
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

  .presets {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .chip {
    padding: 2px 10px;
    border: 0;
    border-radius: 11px;
    background: var(--fill-soft);
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .chip[aria-pressed='true'] {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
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
