<script lang="ts">
  import type { Entry } from '../../lib/api/files'
  import { toUserError } from '../../lib/api/errors'
  import { t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { parentPath, sortEntries, visibleEntries } from '../files/listing'
  import { backend } from './backend'

  interface Props {
    serverID: string
    onpick: (e: Entry) => void
  }

  let { serverID, onpick }: Props = $props()

  let dir = $state('')
  let entries = $state.raw<readonly Entry[] | null>(null)
  let error = $state('')

  async function open(path: string) {
    dir = path
    entries = null
    error = ''
    try {
      const list = await backend.files(serverID, path)
      if (path === dir)
        entries = visibleEntries(sortEntries(list, { key: 'name', desc: false }), false)
    } catch (e) {
      if (path === dir) error = toUserError(e).message
    }
  }

  $effect(() => {
    backend.home(serverID).then(open, () => open('/'))
  })
</script>

<div class="picker">
  <p class="path" dir="ltr">{dir}</p>
  <ul>
    {#if dir !== '' && dir !== '/'}
      <li>
        <button type="button" aria-label={t.files.up} onclick={() => void open(parentPath(dir))}>
          <Icon name="folder" size={14} /> ..
        </button>
      </li>
    {/if}
    {#each entries ?? [] as e (e.path)}
      <li>
        <button type="button" onclick={() => (e.dir ? void open(e.path) : onpick(e))}>
          <Icon name={e.dir ? 'folder' : 'file'} size={14} />
          <span>{e.name}</span>
        </button>
      </li>
    {/each}
  </ul>
  {#if error}<p class="note bad" role="alert">{error}</p>
  {:else if entries === null}<p class="note">{t.files.loading}</p>
  {:else if entries.length === 0}<p class="note">{t.files.empty}</p>{/if}
</div>

<style>
  .picker {
    border: 1px solid var(--divider);
    border-radius: var(--control-radius);
    background: var(--content-bg);
    font-size: var(--text-sm);
  }

  .path {
    margin: 0;
    padding: 5px 9px;
    border-bottom: 1px solid var(--divider);
    overflow-wrap: anywhere;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  ul {
    max-height: 168px;
    margin: 0;
    padding: 4px;
    overflow-y: auto;
    list-style: none;
  }

  button {
    display: flex;
    align-items: center;
    gap: 7px;
    width: 100%;
    padding: 4px 6px;
    border: 0;
    border-radius: 5px;
    background: none;
    text-align: start;
    color: var(--fg);
  }

  button span {
    min-width: 0;
    overflow-wrap: anywhere;
  }

  button:hover {
    background: var(--fill-soft);
  }

  :global(:root[data-phone]) button {
    min-height: 44px;
  }

  .note {
    margin: 0;
    padding: 0 10px 8px;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .bad {
    color: var(--danger);
  }
</style>
