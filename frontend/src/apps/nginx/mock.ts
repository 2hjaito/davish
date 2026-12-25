// Demo data for the plain browser preview (vite dev), where there is no Go side.
import type {
  CreatePlan,
  CreateResult,
  EditPlan,
  NewSite,
  NginxContainer,
  NginxReload,
  NginxServer,
  NginxSite,
  NginxTest,
  RemovePlan,
  SiteEdit,
  SiteOptions,
  SSLPlan,
  TogglePlan,
} from '../../lib/api/nginx'

const day = 86_400
const now = () => Math.floor(Date.now() / 1000)

let sites: NginxSite[] = [
  {
    name: 'default',
    path: '/etc/nginx/sites-available/default',
    kind: 'site',
    enabled: true,
    toggleable: true,
    servers: [
      {
        names: ['_'],
        listen: ['80 default_server', '[::]:80 default_server'],
        root: '/var/www/html',
        ssl: false,
        certs: [],
        proxyPass: [],
        line: 22,
      },
    ],
    upstreams: [],
    certs: [],
  },
  {
    name: 'shop.davitek.com',
    path: '/etc/nginx/sites-available/shop.davitek.com',
    kind: 'site',
    enabled: true,
    toggleable: true,
    servers: [
      {
        names: ['shop.davitek.com', 'davitek.com'],
        listen: ['443 ssl http2', '[::]:443 ssl'],
        ssl: true,
        certs: ['/etc/letsencrypt/live/shop.davitek.com/fullchain.pem'],
        proxyPass: ['http://shop_backend'],
        line: 6,
      },
      {
        names: ['shop.davitek.com'],
        listen: ['80'],
        ssl: false,
        certs: [],
        proxyPass: [],
        line: 24,
      },
    ],
    upstreams: ['shop_backend'],
    certs: [
      {
        path: '/etc/letsencrypt/live/shop.davitek.com/fullchain.pem',
        notAfter: now() + 9 * day,
        names: ['shop.davitek.com', 'davitek.com'],
      },
    ],
  },
  {
    name: 'old-blog',
    path: '/etc/nginx/sites-available/old-blog',
    kind: 'site',
    enabled: false,
    toggleable: true,
    servers: [
      {
        names: ['blog.dangth.dev'],
        listen: ['80'],
        root: '/srv/blog',
        ssl: false,
        certs: [],
        proxyPass: [],
        line: 1,
      },
    ],
    upstreams: [],
    certs: [],
  },
  {
    name: 'gzip.conf',
    path: '/etc/nginx/conf.d/gzip.conf',
    kind: 'conf',
    enabled: true,
    toggleable: false,
    servers: [],
    upstreams: [],
    certs: [],
  },
]

const delay = <T>(v: T, ms = 150) => new Promise<T>((r) => setTimeout(() => r(v), ms))

/** With ?nginx-docker the demo server has no nginx of its own: it runs in containers (#370). */
const inDocker = typeof location !== 'undefined' && location.search.includes('nginx-docker')

export const mockList = () =>
  inDocker
    ? delay(null).then(() =>
        Promise.reject({ code: 'CMD_MISSING', message: 'nginx is not installed' }),
      )
    : delay(sites.map((s) => ({ ...s })))

// Apache, Caddy and OpenLiteSpeed in the demo: one site each (#278).
const other = (path: string, names: string[], extra: Partial<NginxServer>): NginxSite => ({
  name: path.split('/').pop() ?? path,
  path,
  kind: 'conf',
  enabled: true,
  toggleable: false,
  servers: [{ names, listen: names, ssl: true, certs: [], proxyPass: [], line: 1, ...extra }],
  upstreams: [],
  certs: [],
})

export const mockApacheList = () =>
  delay([
    // Debian's layout: a site of sites-available, on and off by its link.
    {
      ...other('/etc/apache2/sites-available/wiki.conf', ['wiki.example.com'], {
        root: '/var/www/wiki',
      }),
      kind: 'site' as const,
      toggleable: true,
    },
  ])

export const mockCaddyList = () =>
  delay([other('/etc/caddy/Caddyfile', ['app.example.com'], { proxyPass: ['127.0.0.1:8080'] })])

export function mockPlanToggle(name: string, enable: boolean): Promise<TogglePlan> {
  const command = enable
    ? `ln -s -- /etc/nginx/sites-available/${name} /etc/nginx/sites-enabled/${name}`
    : `rm -- /etc/nginx/sites-enabled/${name}`
  return delay({ name, enable, command, sudo: `sudo ${command}` })
}

export function mockPlanRemove(path: string, withCerts: boolean): Promise<RemovePlan> {
  const site = sites.find((s) => s.path === path)!
  const certs = [
    ...new Set(
      site.servers
        .flatMap((s) => s.certs)
        .map((c) => /^\/etc\/letsencrypt\/live\/([^/]+)\//.exec(c)?.[1])
        .filter((n): n is string => !!n),
    ),
  ]
  const steps = [
    ...(site.toggleable && site.enabled ? [`rm -- /etc/nginx/sites-enabled/${site.name}`] : []),
    `rm -- ${site.path}`,
    ...(withCerts ? certs.map((n) => `certbot delete --non-interactive --cert-name ${n}`) : []),
  ]
  return delay({
    path,
    name: site.name,
    enabled: site.enabled,
    certs,
    withCerts: withCerts && certs.length > 0,
    sharedCerts: [],
    command: steps.join(' && '),
    sudo: steps.map((s) => `sudo ${s}`).join(' && '),
  })
}

export async function mockRemove(plan: RemovePlan): Promise<void> {
  await delay(null)
  sites = sites.filter((s) => s.path !== plan.path)
}

export async function mockToggle(plan: TogglePlan): Promise<void> {
  await delay(null)
  sites = sites.map((s) => (s.name === plan.name ? { ...s, enabled: plan.enable } : s))
}

const okTest: NginxTest = {
  ok: true,
  needsRoot: false,
  issues: [],
  output:
    'nginx: the configuration file /etc/nginx/nginx.conf syntax is ok\nnginx: configuration file /etc/nginx/nginx.conf test is successful',
}

// old-blog enabled breaks the demo config, to show an error with a line.
const broken = () => sites.some((s) => s.name === 'old-blog' && s.enabled)
const badTest = (): NginxTest => ({
  ok: false,
  needsRoot: false,
  issues: [
    {
      level: 'emerg',
      message: 'unknown directive "bogus_directive"',
      file: '/etc/nginx/sites-available/old-blog',
      line: 7,
    },
  ],
  output:
    '2026/10/27 [emerg] 1#1: unknown directive "bogus_directive" in /etc/nginx/sites-available/old-blog:7\nnginx: configuration file /etc/nginx/nginx.conf test failed',
})

export const mockTest = () => delay(broken() ? badTest() : okTest, 400)

export const mockReload = (): Promise<NginxReload> =>
  delay(
    broken()
      ? { test: badTest(), reloaded: false, needsRoot: false, sudo: '' }
      : {
          test: okTest,
          reloaded: false,
          needsRoot: true,
          sudo: 'sudo nginx -t && sudo systemctl reload nginx',
        },
    500,
  )

export const mockSiteOptions = (): Promise<SiteOptions> =>
  delay({ confD: false, phpSockets: ['/run/php/php8.3-fpm.sock'] })

export function mockRenderSite(site: NewSite): Promise<string> {
  const body =
    site.type === 'proxy'
      ? `    location / {\n        proxy_pass http://${site.upstream};\n        proxy_set_header Host $host;\n    }`
      : `    root ${site.root};\n    index index.html;`
  return delay(`server {\n    listen 80;\n    server_name ${site.names.join(' ')};\n\n${body}\n}\n`)
}

export function mockPlanCreate(site: NewSite, config: string): Promise<CreatePlan> {
  const name = site.names[0] ?? 'site'
  const path = `/etc/nginx/sites-available/${name}`
  const link = `/etc/nginx/sites-enabled/${name}`
  const command = `printf %s '${config}' | tee -- ${path} > /dev/null && ln -s -- ${path} ${link} && { nginx -t && systemctl reload nginx || { rm -- ${link}; false; }; }`
  return delay({ name, path, config, command, sudo: command })
}

export async function mockCreate(plan: CreatePlan): Promise<CreateResult> {
  await delay(null, 500)
  const name = plan.name
  sites = [
    ...sites,
    {
      name,
      path: plan.path,
      kind: 'site',
      enabled: true,
      toggleable: true,
      servers: [{ names: [name], listen: ['80'], ssl: false, certs: [], proxyPass: [], line: 1 }],
      upstreams: [],
      certs: [],
    },
  ]
  return { created: true, test: okTest, needsRoot: false, sudo: plan.sudo }
}

export function mockPlanSSL(names: string[], redirect: boolean): Promise<SSLPlan> {
  const ok = names.filter((n) => n.includes('.') && !n.startsWith('*'))
  return delay({
    names: ok,
    skipped: names.filter((n) => !ok.includes(n)),
    serverIPs: ['203.0.113.5'],
    dns: ok.map((n, i) =>
      i === 0
        ? { name: n, ips: ['203.0.113.5'], ok: true }
        : { name: n, ips: [], ok: false, error: 'no DNS record' },
    ),
    redirect,
    sudo: ok.length
      ? `sudo certbot --nginx ${ok.map((n) => `-d ${n}`).join(' ')} ${redirect ? '--redirect' : '--no-redirect'}`
      : '',
  })
}

export function mockPlanEdit(path: string, edit: SiteEdit): Promise<EditPlan> {
  const backup = `${path}.bak-20261029T080000Z`
  const lines = [
    edit.addNames.length ? `    server_name … ${edit.addNames.join(' ')};` : '',
    edit.upstream ? `        proxy_pass http://${edit.upstream};` : '',
    edit.gzip ? `    gzip ${edit.gzip};` : '',
    edit.maxBody ? `    client_max_body_size ${edit.maxBody};` : '',
  ].filter(Boolean)
  const after = `server {\n    listen 80;\n${lines.join('\n')}\n}\n`
  const command = `cp -p -- ${path} ${backup} && printf %s '${after}' | tee -- ${path} > /dev/null && { nginx -t && systemctl reload nginx || { cp -p -- ${backup} ${path}; false; }; }`
  return delay({ path, backup, before: '', after, command, sudo: command })
}

export const mockEdit = (plan: EditPlan): Promise<CreateResult> =>
  delay({ created: true, test: okTest, needsRoot: false, sudo: plan.sudo }, 500)

// The demo's nginx containers (the Docker demo lists them): an official image
// whose sites are mounted from the server, and nginx-proxy-manager.
const confSite = (
  name: string,
  path: string,
  names: string[],
  over: Partial<NginxSite> = {},
): NginxSite => ({
  name,
  path,
  kind: 'conf',
  enabled: true,
  toggleable: false,
  servers: [
    {
      names,
      listen: ['80'],
      ssl: false,
      certs: [],
      proxyPass: names[0] === '_' ? [] : ['http://app:3000'],
      line: 1,
    },
  ],
  upstreams: [],
  certs: [],
  ...over,
})

const containers: Record<string, NginxContainer> = {
  'docs-web': {
    container: 'docs-web',
    image: 'nginx:1.27-alpine',
    managed: false,
    sites: [
      confSite('default.conf', '/etc/nginx/conf.d/default.conf', ['localhost']),
      confSite('docs.conf', '/etc/nginx/conf.d/docs.conf', ['docs.davitek.com'], {
        hostPath: '/srv/docs/nginx/conf.d/docs.conf',
      }),
      confSite('nginx.conf', '/etc/nginx/nginx.conf', ['_'], {
        hostPath: '/srv/docs/nginx/nginx.conf',
        fileMount: true,
      }),
    ],
    test: 'docker exec docs-web nginx -t',
    reload: 'docker exec docs-web nginx -t && docker exec docs-web nginx -s reload',
  },
  'proxy-manager': {
    container: 'proxy-manager',
    image: 'jc21/nginx-proxy-manager:2.11.3',
    managed: true,
    sites: [
      confSite('default.conf', '/etc/nginx/conf.d/default.conf', ['_']),
      confSite('proxy_host/1.conf', '/data/nginx/proxy_host/1.conf', ['cloud.dangth.dev']),
      confSite('proxy_host/2.conf', '/data/nginx/proxy_host/2.conf', ['photos.dangth.dev']),
      confSite('redirection_host/1.conf', '/data/nginx/redirection_host/1.conf', [
        'www.dangth.dev',
      ]),
    ],
    test: 'docker exec proxy-manager nginx -t',
    reload: 'docker exec proxy-manager nginx -t && docker exec proxy-manager nginx -s reload',
  },
}

export const mockContainerList = (name: string): Promise<NginxContainer> => {
  const c = containers[name]
  return c
    ? delay(structuredClone(c), 300)
    : Promise.reject({ code: 'NOT_FOUND', message: 'no such container' })
}

export const mockContainerFile = (path: string): Promise<string> =>
  delay(
    path.endsWith('default.conf')
      ? 'server {\n    listen       80;\n    server_name  localhost;\n\n    location / {\n        root   /usr/share/nginx/html;\n        index  index.html index.htm;\n    }\n}\n'
      : `# ${path}\nserver {\n    listen 80;\n    location / {\n        proxy_pass http://app:3000;\n    }\n}\n`,
  )

const containerTest: NginxTest = {
  ...okTest,
  output: `2026/12/03 10:00:00 [notice] 31#31: using the "epoll" event method\n${okTest.output}`,
}

export const mockContainerTest = () => delay(containerTest, 400)

export const mockContainerReload = (command: string): Promise<NginxReload> =>
  delay(
    {
      test: containerTest,
      reloaded: true,
      needsRoot: false,
      sudo: command
        .split(' && ')
        .map((x) => `sudo ${x}`)
        .join(' && '),
    },
    500,
  )

export const mockLiteSpeedList = () =>
  delay([
    other('/usr/local/lsws/conf/vhosts/shop/vhconf.conf', ['shop.example.com'], {
      root: '/home/shop.example.com/public_html',
      proxyPass: ['127.0.0.1:3000'],
    }),
  ])
