<script lang="ts">
  import { toUserError } from '../lib/api/errors'
  import { shareImage } from '../lib/api/mobile/system'
  import { locale, t } from '../lib/i18n'
  import { railDot } from '../lib/servers/rail'
  import { statView } from '../lib/shell/menuStats'
  import { metrics } from '../lib/stores/metrics.svelte'
  import { notifications } from '../lib/stores/notifications.svelte'
  import type { Server } from '../lib/stores/servers.svelte'
  import Icon from '../lib/ui/Icon.svelte'
  import { drawStatus, statusCard } from './statusImage'

  // A connected server's status as a picture, to the phone's share sheet
  // (statusImage.ts). Only the phone build loads it (All servers).
  let { server }: { server: Server } = $props()

  const IDS = ['cpu', 'mem', 'disk', 'load', 'net', 'uptime'] as const

  async function share() {
    try {
      const sample = metrics.latest(server.id)
      const readings = sample ? IDS.flatMap((id) => statView(id, sample) ?? []) : []
      const card = statusCard(
        server.name,
        railDot(server, '', new Set()).tone,
        readings,
        new Date(),
        locale,
      )
      await shareImage(drawStatus(card))
    } catch (e) {
      notifications.add({
        id: `share-${server.id}`,
        level: 'error',
        title: t.mobile.shareStatus,
        body: toUserError(e).message,
        serverID: server.id,
        at: Date.now(),
      })
    }
  }
</script>

<button class="btn" aria-label={t.mobile.shareStatus} title={t.mobile.shareStatus} onclick={share}>
  <Icon name="upload" size={13} />
</button>
