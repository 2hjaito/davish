// Typed wrappers for the Ollama bindings (internal/app/ollama.go).
import * as App from '../../../wailsjs/go/app/App'
import type { ollama } from '../../../wailsjs/go/models'

/** An Ollama Find saw: in a container or on the server itself. */
export interface OllamaInstance {
  /** "container:<name>" or "host". */
  id: string
  name: string
  source: 'container' | 'host'
  /** Where the server reaches it. */
  host: string
  port: number
  /** Set when it answered. */
  version?: string
  /** The error code of why it did not answer. */
  error?: string
}

export interface OllamaFound {
  instances: OllamaInstance[]
  /** ok: containers looked at; none: no usable docker; password: sudo needs one; denied: no way; error: docker failed or hung. */
  docker: 'ok' | 'none' | 'password' | 'denied' | 'error'
}

export interface OllamaModel {
  name: string
  /** Bytes on disk. */
  size: number
  /** RFC 3339. */
  modified: string
  family: string
  /** "3.2B" */
  params: string
  /** "Q4_K_M" */
  quant: string
  loaded: boolean
  /** Bytes in GPU memory while loaded. */
  vram: number
}

export interface PullProgress {
  /** serverID|host:port|model */
  key: string
  serverID: string
  host: string
  port: number
  model: string
  /** Ollama's own status text; "starting" at first. */
  status: string
  /** Bytes, summed over the layers seen so far; total is 0 until known. */
  completed: number
  total: number
  done: boolean
  canceled?: boolean
  error?: { code: string; message: string }
}

export interface ChatMessage {
  role: 'system' | 'user' | 'assistant'
  content: string
}

export const ollamaFind = (serverID: string): Promise<OllamaFound> =>
  App.OllamaFind(serverID) as Promise<OllamaFound>

export const ollamaVersion = (serverID: string, host: string, port: number): Promise<string> =>
  App.OllamaVersion(serverID, host, port)

export const ollamaModels = (
  serverID: string,
  host: string,
  port: number,
): Promise<OllamaModel[]> => App.OllamaModels(serverID, host, port)

export const ollamaPullLine = (host: string, port: number, model: string): Promise<string> =>
  App.OllamaPullLine(host, port, model)

export const ollamaPull = (
  serverID: string,
  host: string,
  port: number,
  model: string,
): Promise<PullProgress> => App.OllamaPull(serverID, host, port, model) as Promise<PullProgress>

export const ollamaPulls = (serverID: string): Promise<PullProgress[]> =>
  App.OllamaPulls(serverID) as Promise<PullProgress[]>

export const ollamaCancelPull = (key: string): Promise<void> => App.OllamaCancelPull(key)

export const ollamaDeleteLine = (host: string, port: number, model: string): Promise<string> =>
  App.OllamaDeleteLine(host, port, model)

export const ollamaDelete = (
  serverID: string,
  host: string,
  port: number,
  model: string,
): Promise<void> => App.OllamaDelete(serverID, host, port, model)

export const ollamaChat = (
  serverID: string,
  host: string,
  port: number,
  model: string,
  messages: ChatMessage[],
): Promise<string> => App.OllamaChat(serverID, host, port, model, messages as ollama.ChatMessage[])

export const ollamaStopChat = (streamID: string): Promise<void> => App.OllamaStopChat(streamID)
