// Typed wrappers for the MCP bindings (internal/app/mcp.go, ADR 0048).
import * as App from '../../../wailsjs/go/app/App'

export interface McpStatus {
  enabled: boolean
  /** IDs of the servers an agent may read. */
  servers: string[]
  /** The socket is open. */
  running: boolean
  /** Another Davish on this computer serves MCP already. */
  busy: boolean
  /** The Davish program an agent runs, with the argument `mcp`. */
  command: string
}

const fromGo = (s: McpStatus): McpStatus => ({
  enabled: s.enabled,
  servers: s.servers ?? [],
  running: s.running,
  busy: s.busy,
  command: s.command,
})

export const mcpStatus = async (): Promise<McpStatus> => fromGo(await App.MCPStatus())
export const mcpSetEnabled = async (on: boolean): Promise<McpStatus> =>
  fromGo(await App.MCPSetEnabled(on))
export const mcpSetServers = async (ids: string[]): Promise<McpStatus> =>
  fromGo(await App.MCPSetServers(ids))

/** A way to add Davish to an agent, with the text to paste. */
export interface McpSnippet {
  id: 'claude' | 'codex' | 'json'
  text: string
}

/** The command an agent runs, quoted for a POSIX shell. */
const shellQuote = (s: string) => (/^[\w./:-]+$/.test(s) ? s : `'${s.replaceAll("'", `'\\''`)}'`)

/** The setup text for Claude Code, Codex and agents that read JSON (Cursor…). */
export function mcpSnippets(command: string): McpSnippet[] {
  const json = JSON.stringify({ mcpServers: { davish: { command, args: ['mcp'] } } }, null, 2)
  const toml = `[mcp_servers.davish]\ncommand = ${JSON.stringify(command)}\nargs = ["mcp"]`
  return [
    { id: 'claude', text: `claude mcp add davish -- ${shellQuote(command)} mcp` },
    { id: 'codex', text: toml },
    { id: 'json', text: json },
  ]
}
