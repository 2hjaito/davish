<script lang="ts">
  import { openURL } from '../api/runtime'
  import { t } from '../i18n'
  import { servers } from '../stores/servers.svelte'
  import Dialog from '../ui/Dialog.svelte'

  // A sign-in the server waits for during login (Tailscale SSH in check
  // mode, #432). The link is the server's text: it is shown in full and
  // opened only when the user clicks.
  const check = $derived(servers.loginCheck)
  const name = $derived(
    servers.list.find((s) => s.id === check?.serverID)?.name ?? check?.host ?? '',
  )
  let opened = $state(false)

  function open() {
    if (!check) return
    openURL(check.url)
    opened = true
  }
</script>

<Dialog
  open={check !== null}
  title={t.loginCheck.title}
  onclose={() => void servers.cancelLoginCheck()}
  width={480}
>
  {#if check}
    <p class="body">{t.loginCheck.body(name, check.host)}</p>
    {#if check.message}<pre class="banner selectable">{check.message}</pre>{/if}
    <p class="link mono selectable">{check.url}</p>
    <p class="wait" role="status">{opened ? t.loginCheck.waiting : t.loginCheck.hint}</p>
  {/if}

  {#snippet footer()}
    <!-- svelte-ignore a11y_autofocus -->
    <button class="btn" autofocus onclick={() => void servers.cancelLoginCheck()}
      >{t.loginCheck.cancel}</button
    >
    <button class="btn btn-primary" onclick={open}>{t.loginCheck.open}</button>
  {/snippet}
</Dialog>

<style>
  .body {
    margin: 0 0 10px;
    font-size: var(--text-sm);
    color: var(--fg-muted);
    line-height: 1.5;
  }

  .banner {
    margin: 0 0 10px;
    padding: 10px 12px;
    max-height: 160px;
    overflow: auto;
    border-radius: var(--control-radius);
    background: var(--fill-soft);
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    white-space: pre-wrap;
    word-break: break-word;
  }

  .link {
    margin: 0 0 10px;
    font-size: var(--text-xs);
    word-break: break-all;
  }

  .wait {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }
</style>
