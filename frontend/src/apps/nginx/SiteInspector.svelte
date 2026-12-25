<script lang="ts">
  import type { NginxContainer, NginxSite } from '../../lib/api/nginx'
  import { locale, t } from '../../lib/i18n'
  import Icon from '../../lib/ui/Icon.svelte'
  import { fileTarget, siteNote } from './containers'
  import { certState, daysLeft, stateLabel } from './sites'

  interface Props {
    site: NginxSite
    /** The container nginx runs in, null for an nginx on the server itself. */
    container: NginxContainer | null
    busy: boolean
    /** A note after a toggle, with a way to reload. */
    flash: string
    /** Opens the site's file at line: in the Editor, or read-only from a container. */
    onopen: (site: NginxSite, line?: number) => void
    ontoggle: (site: NginxSite) => void
    onremove: (site: NginxSite) => void
    onreload: () => void
    onssl: (site: NginxSite) => void
    onedit: (site: NginxSite) => void
    /** OpenLiteSpeed (#278): only shown, with the file to open. */
    readonly?: boolean
    /** Apache or Caddy by name (#278): turned on and off where the layout has links, nothing else. */
    web?: string
  }

  let {
    site,
    container,
    busy,
    flash,
    onopen,
    ontoggle,
    onremove,
    onreload,
    onssl,
    onedit,
    readonly = false,
    web,
  }: Props = $props()

  // In a container only reading, testing and reloading: changes that write
  // files and links run on the server's own nginx (#370).
  const onServer = $derived(container === null && !readonly)
  /** nginx's own actions: certificates, the site editor, deleting. */
  const nginxOnly = $derived(onServer && !web)
  const editable = $derived('editor' in fileTarget(site.path, site.hostPath, container))
  const note = $derived(siteNote(site, container))

  const fmtDate = new Intl.DateTimeFormat(locale, {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
  })
</script>

<section class="inspector" aria-label={site.name}>
  <header>
    <span class="dot" class:on={site.enabled} aria-hidden="true"></span>
    <div class="heading">
      <h3>{site.name}</h3>
      <p class="path"><code>{site.path}</code></p>
      {#if container && site.hostPath && !container.managed}
        <p class="path">{t.nginx.container.onServer} <code>{site.hostPath}</code></p>
      {/if}
    </div>
  </header>

  <p class="state" class:on={site.enabled}>
    {t.nginx[stateLabel(site)]}
  </p>

  <div class="actions">
    {#if onServer && site.toggleable}
      <button type="button" class="btn" disabled={busy} onclick={() => ontoggle(site)}>
        {site.enabled ? t.nginx.disable : t.nginx.enable}
      </button>
    {/if}
    {#if nginxOnly && site.enabled && !site.servers.some((s) => s.ssl)}
      <button type="button" class="btn" disabled={busy} onclick={() => onssl(site)}>
        {t.nginx.ssl.open}
      </button>
    {/if}
    {#if nginxOnly && (site.kind === 'conf' || site.toggleable)}
      <button type="button" class="btn" disabled={busy} onclick={() => onedit(site)}>
        {t.nginx.edit.open}
      </button>
    {/if}
    <button type="button" class="btn" onclick={() => onopen(site)}>
      {editable ? t.nginx.openFile : t.nginx.container.showFile}
    </button>
    {#if nginxOnly}
      <button type="button" class="btn remove" disabled={busy} onclick={() => onremove(site)}>
        {t.nginx.remove}
      </button>
    {/if}
  </div>
  {#if nginxOnly && !site.toggleable && site.kind === 'site'}
    <p class="hint">{t.nginx.fileInEnabled}</p>
  {:else if web && !site.toggleable}
    <p class="hint">{t.nginx.web.alwaysOn(web)}</p>
  {/if}
  {#if note}<p class="hint">{t.nginx.container.notes[note]}</p>{/if}
  {#if readonly}<p class="hint">{t.nginx.web.readOnly}</p>{/if}

  {#if flash}
    <div class="flash" role="status">
      <span>{flash}</span>
      <button type="button" class="btn btn-primary" disabled={busy} onclick={onreload}>
        {t.nginx.reloadNow}
      </button>
    </div>
  {/if}

  {#if site.error}<p class="bad">{t.nginx.unreadable}</p>{/if}

  {#each site.servers as srv, i (i)}
    <div class="block">
      <div class="block-head">
        <h4>{t.nginx.servers}</h4>
        <button type="button" class="link" onclick={() => onopen(site, srv.line)}>
          {t.nginx.serverAt(srv.line)}
        </button>
      </div>
      <dl class="facts">
        <dt>{t.nginx.names}</dt>
        <dd>{srv.names.length > 0 ? srv.names.join(', ') : t.nginx.none}</dd>
        <dt>{t.nginx.listen}</dt>
        <dd class="chips">
          {#each srv.listen as l (l)}<code class="chip" class:tls={/\bssl\b/.test(l)}>{l}</code
            >{/each}
        </dd>
        {#if srv.root}
          <dt>{t.nginx.root}</dt>
          <dd><code>{srv.root}</code></dd>
        {/if}
        {#if srv.proxyPass.length > 0}
          <dt>{t.nginx.proxy}</dt>
          <dd><code>{srv.proxyPass.join('\n')}</code></dd>
        {/if}
      </dl>
    </div>
  {/each}

  {#if site.upstreams.length > 0}
    <dl class="facts">
      <dt>{t.nginx.upstreams}</dt>
      <dd><code>{site.upstreams.join(', ')}</code></dd>
    </dl>
  {/if}

  {#if site.certs.length > 0}
    <h4>{t.nginx.certs}</h4>
    <ul class="certs">
      {#each site.certs as c (c.path)}
        {@const state = certState(c)}
        <li>
          <Icon name="shield" size={14} />
          <div>
            <code>{c.path}</code>
            {#if c.names.length > 0}<span class="muted">{c.names.join(', ')}</span>{/if}
            <span class="when {state}">
              {#if c.error === 'unreadable'}{t.nginx.certUnreadable}
              {:else if c.error}{t.nginx.certInvalid}
              {:else if state === 'expired'}{t.nginx.certExpired(-daysLeft(c))}
              {:else}{t.nginx.certLeft(daysLeft(c))} · {t.nginx.expires(
                  fmtDate.format(c.notAfter * 1000),
                )}{/if}
            </span>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .remove {
    margin-left: auto;
    color: var(--danger);
  }

  .inspector {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 14px 16px 16px;
    overflow-y: auto;
  }

  header {
    display: flex;
    gap: 10px;
    align-items: flex-start;
  }

  .heading {
    min-width: 0;
  }

  .dot {
    width: 10px;
    height: 10px;
    margin-top: 6px;
    border-radius: 50%;
    flex-shrink: 0;
    background: var(--offline);
  }

  .dot.on {
    background: var(--ok);
  }

  h3 {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  code {
    font-family: var(--font-mono);
    font-size: var(--text-sm);
    white-space: pre-wrap;
    word-break: break-all;
    -webkit-user-select: text;
    user-select: text;
  }

  .path {
    margin: 2px 0 0;
    color: var(--fg-muted);
  }

  .state {
    margin: 0;
    font-weight: 600;
    color: var(--fg-muted);
  }

  .state.on {
    color: var(--ok);
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .hint,
  .muted {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }

  .flash {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    border-radius: var(--control-radius);
    background: var(--accent-soft);
    font-size: var(--text-sm);
  }

  .flash span {
    flex: 1;
  }

  .bad {
    margin: 0;
    color: var(--danger);
    font-size: var(--text-sm);
  }

  .block {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 10px 12px;
    border-radius: var(--card-radius);
    background: var(--card-bg);
    border: 1px solid var(--divider-soft);
  }

  .block-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  h4 {
    margin: 4px 0 0;
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--fg-muted);
  }

  .block h4 {
    margin: 0;
  }

  .link {
    padding: 0;
    border: 0;
    background: none;
    font-size: var(--text-xs);
    color: var(--accent);
  }

  .link:hover {
    text-decoration: underline;
  }

  .facts {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 5px 14px;
    margin: 0;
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

  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }

  .chip {
    padding: 0 6px;
    border-radius: 5px;
    background: var(--fill-soft);
    font-size: var(--text-xs);
  }

  .chip.tls {
    background: var(--accent-soft);
    color: var(--accent);
  }

  .certs {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .certs li {
    display: flex;
    gap: 8px;
  }

  .certs li > :global(svg) {
    flex-shrink: 0;
    margin-top: 2px;
    color: var(--accent);
  }

  .certs li div {
    display: flex;
    flex-direction: column;
    gap: 1px;
    min-width: 0;
  }

  .when {
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }

  .when.soon,
  .when.unknown {
    color: var(--warn);
  }

  .when.expired {
    color: var(--danger);
    font-weight: 600;
  }
</style>
