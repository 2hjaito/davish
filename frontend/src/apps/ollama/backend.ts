// The Ollama calls, or demo data in the plain browser preview.
import { onOllamaChat, onOllamaPull, type OllamaChatEvent } from '../../lib/api/events'
import {
  ollamaCancelPull,
  ollamaChat,
  ollamaDelete,
  ollamaDeleteLine,
  ollamaFind,
  ollamaModels,
  ollamaPull,
  ollamaPullLine,
  ollamaPulls,
  ollamaStopChat,
  ollamaVersion,
  type ChatMessage,
  type OllamaFound,
  type OllamaModel,
  type PullProgress,
} from '../../lib/api/ollama'
import { hasRuntime } from '../../lib/api/runtime'

type PullHandler = (p: PullProgress) => void
type ChatHandler = (e: OllamaChatEvent) => void

const pullHandlers = new Set<PullHandler>()
const chatHandlers = new Set<ChatHandler>()
const emitPull = (p: PullProgress) => pullHandlers.forEach((h) => h(p))
const emitChat = (e: OllamaChatEvent) => chatHandlers.forEach((h) => h(e))

const demoFound: OllamaFound = {
  docker: 'ok',
  instances: [
    {
      id: 'container:ollama',
      name: 'ollama',
      source: 'container',
      host: '127.0.0.1',
      port: 11435,
      version: '0.12.3',
    },
    { id: 'host', name: 'host', source: 'host', host: '127.0.0.1', port: 11434, version: '0.12.3' },
  ],
}

const model = (
  name: string,
  size: number,
  family: string,
  params: string,
  quant: string,
  daysAgo: number,
  vram = 0,
): OllamaModel => ({
  name,
  size,
  family,
  params,
  quant,
  modified: new Date(Date.now() - daysAgo * 86_400_000).toISOString(),
  loaded: vram > 0,
  vram,
})

const demoModels: Record<number, OllamaModel[]> = {
  11435: [
    model('llama3.2:3b', 2_019_393_189, 'llama', '3.2B', 'Q4_K_M', 4, 2_400_000_000),
    model('qwen2.5-coder:7b', 4_683_087_332, 'qwen2', '7.6B', 'Q4_K_M', 12),
    model('nomic-embed-text:latest', 274_302_450, 'nomic-bert', '137M', 'F16', 30),
  ],
  11434: [model('gemma3:4b', 3_338_801_804, 'gemma3', '4.3B', 'Q4_K_M', 2)],
}

const demoPulls = new Map<string, { p: PullProgress; timer: ReturnType<typeof setInterval> }>()
const demoChats = new Map<string, ReturnType<typeof setInterval>>()

const unreachable = (host: string, port: number) =>
  Promise.reject({ code: 'OLLAMA_UNREACHABLE', message: `nothing answers at ${host}:${port}` })

const known = (port: number) => port in demoModels

const url = (host: string, port: number, path: string) =>
  `http://${host.includes(':') ? `[${host}]` : host}:${port}${path}`

const demoReply =
  'Hello! I am a model running in Ollama on your server. Davish reaches me through your SSH connection, so nothing listens on your computer.\n\n```sh\ncurl http://127.0.0.1:11435/api/version\n```\n\nAsk me anything else.'

function finishPull(key: string, p: PullProgress) {
  const d = demoPulls.get(key)
  if (d) clearInterval(d.timer)
  demoPulls.delete(key)
  emitPull(p)
}

export const backend = hasRuntime
  ? {
      find: ollamaFind,
      version: ollamaVersion,
      models: ollamaModels,
      pullLine: ollamaPullLine,
      pull: ollamaPull,
      pulls: ollamaPulls,
      cancelPull: ollamaCancelPull,
      deleteLine: ollamaDeleteLine,
      delete: ollamaDelete,
      chat: ollamaChat,
      stopChat: ollamaStopChat,
      onPull: onOllamaPull,
      onChat: onOllamaChat,
    }
  : {
      find: (_serverID: string) =>
        new Promise<OllamaFound>((r) => setTimeout(() => r(structuredClone(demoFound)), 400)),
      version: (_serverID: string, host: string, port: number) =>
        known(port) ? Promise.resolve('0.12.3') : unreachable(host, port),
      models: (_serverID: string, host: string, port: number) =>
        known(port)
          ? new Promise<OllamaModel[]>((r) =>
              setTimeout(() => r([...(demoModels[port] ?? [])]), 250),
            )
          : unreachable(host, port),
      pullLine: (host: string, port: number, name: string) =>
        Promise.resolve(`curl ${url(host, port, '/api/pull')} -d '{"model":"${name}"}'`),
      pull: (serverID: string, host: string, port: number, name: string) => {
        const key = `${serverID}|${host}:${port}|${name}`
        const running = demoPulls.get(key)
        if (running) return Promise.resolve(running.p)
        const total = 8_100_000_000
        const p: PullProgress = {
          key,
          serverID,
          host,
          port,
          model: name,
          status: 'starting',
          completed: 0,
          total: 0,
          done: false,
        }
        const timer = setInterval(() => {
          const d = demoPulls.get(key)
          if (!d) return
          if (name.startsWith('nosuch')) {
            finishPull(key, {
              ...d.p,
              done: true,
              error: { code: 'OLLAMA_FAILED', message: 'pull model manifest: file does not exist' },
            })
            return
          }
          const completed = Math.min(total, d.p.completed + total / 10)
          d.p = { ...d.p, status: `pulling ${name}`, completed, total }
          if (completed < total) {
            emitPull(d.p)
            return
          }
          const list = demoModels[port] ?? []
          demoModels[port] = [
            ...list.filter((m) => m.name !== name),
            model(name, total, name.split(':')[0] ?? name, '12B', 'Q4_K_M', 0),
          ]
          finishPull(key, { ...d.p, status: 'success', done: true })
        }, 300)
        demoPulls.set(key, { p, timer })
        return Promise.resolve(p)
      },
      pulls: (serverID: string) =>
        Promise.resolve(
          [...demoPulls.values()].map((d) => d.p).filter((p) => p.serverID === serverID),
        ),
      cancelPull: (key: string) => {
        const d = demoPulls.get(key)
        if (d) finishPull(key, { ...d.p, done: true, canceled: true })
        return Promise.resolve()
      },
      deleteLine: (host: string, port: number, name: string) =>
        Promise.resolve(
          `curl -X DELETE ${url(host, port, '/api/delete')} -d '{"model":"${name}"}'`,
        ),
      delete: (_serverID: string, _host: string, port: number, name: string) => {
        demoModels[port] = (demoModels[port] ?? []).filter((m) => m.name !== name)
        return Promise.resolve()
      },
      chat: (
        _serverID: string,
        _host: string,
        _port: number,
        _model: string,
        _messages: ChatMessage[],
      ) => {
        const id = crypto.randomUUID().replaceAll('-', '')
        const words = demoReply.split(/(?<= )/)
        let i = 0
        const timer = setInterval(() => {
          if (i < words.length) {
            emitChat({ streamID: id, delta: words[i++] ?? '', done: false })
            return
          }
          clearInterval(timer)
          demoChats.delete(id)
          emitChat({
            streamID: id,
            delta: '',
            done: true,
            evalCount: words.length,
            evalDurationNs: words.length * 45_000_000,
          })
        }, 45)
        demoChats.set(id, timer)
        return Promise.resolve(id)
      },
      stopChat: (streamID: string) => {
        const timer = demoChats.get(streamID)
        if (timer !== undefined) {
          clearInterval(timer)
          demoChats.delete(streamID)
          emitChat({ streamID, delta: '', done: true, canceled: true })
        }
        return Promise.resolve()
      },
      onPull: (h: PullHandler) => {
        pullHandlers.add(h)
        return () => void pullHandlers.delete(h)
      },
      onChat: (h: ChatHandler) => {
        chatHandlers.add(h)
        return () => void chatHandlers.delete(h)
      },
    }
