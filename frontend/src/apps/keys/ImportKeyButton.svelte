<script lang="ts">
  import type { LocalKey } from '../../lib/api/keys'
  import { toUserError } from '../../lib/api/errors'
  import { t } from '../../lib/i18n'
  import { notifications } from '../../lib/stores/notifications.svelte'
  import Icon from '../../lib/ui/Icon.svelte'
  import { backend } from './backend'
  import { importName } from './importName'

  // A phone (ADR 0050) has no ~/.ssh to copy a key into: the key file is
  // picked through Android's file chooser and Go saves it there. Only the
  // phone build loads this.
  let {
    taken,
    serverID,
    onimported,
  }: { taken: readonly string[]; serverID: string; onimported: (k: LocalKey) => void } = $props()

  let picker = $state<HTMLInputElement>()
  let busy = $state(false)

  async function picked(input: HTMLInputElement) {
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    busy = true
    try {
      onimported(await backend.importLocal(importName(file.name, taken), await file.text()))
    } catch (e) {
      notifications.add({
        id: 'keys-import',
        level: 'error',
        title: t.mobile.importKey,
        body: toUserError(e).message,
        serverID,
        at: Date.now(),
      })
    } finally {
      busy = false
    }
  }
</script>

<button
  class="tool"
  aria-label={t.mobile.importKey}
  title={t.mobile.importKey}
  disabled={busy}
  onclick={() => picker?.click()}
>
  <Icon name="download" size={15} strokeWidth={2.2} />
</button>
<input bind:this={picker} type="file" hidden onchange={(e) => void picked(e.currentTarget)} />
