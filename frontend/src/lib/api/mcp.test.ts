import { describe, expect, it } from 'vitest'
import { mcpSnippets } from './mcp'

describe('mcpSnippets', () => {
  it('quotes a path with spaces for the shell and as JSON and TOML strings', () => {
    const exe = "/Users/an/My Apps/Davish.app/Contents/MacOS/Davish'x"
    const [claude, codex, json] = mcpSnippets(exe)
    expect(claude!.text).toBe(
      `claude mcp add davish -- '/Users/an/My Apps/Davish.app/Contents/MacOS/Davish'\\''x' mcp`,
    )
    expect(codex!.text).toContain(`command = ${JSON.stringify(exe)}`)
    expect(JSON.parse(json!.text)).toEqual({
      mcpServers: { davish: { command: exe, args: ['mcp'] } },
    })
  })

  it('leaves a plain path as it is', () => {
    expect(mcpSnippets('/usr/bin/davish')[0]!.text).toBe(
      'claude mcp add davish -- /usr/bin/davish mcp',
    )
  })

  it('keeps a Windows path readable in JSON', () => {
    const exe = 'C:\\Tools\\Davish.exe'
    expect(JSON.parse(mcpSnippets(exe)[2]!.text).mcpServers.davish.command).toBe(exe)
  })
})
