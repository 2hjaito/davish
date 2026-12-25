// Typed wrappers for the Assistant bindings (internal/app/assistant.go).
import * as App from '../../../wailsjs/go/app/App'

/** What the Assistant knows of the user's Claude Code. */
export interface AssistantInfo {
  path: string
  version: string
  /** '' when it can run; otherwise why not. */
  problem: '' | 'notFound' | 'unsupported' | 'broken'
  detail?: string
}

export const assistantFind = (cliPath: string) =>
  App.AssistantFind(cliPath) as Promise<AssistantInfo>
export const assistantStart = (serverID: string, cliPath: string) =>
  App.AssistantStart(serverID, cliPath)
export const assistantSend = (id: string, text: string) => App.AssistantSend(id, text)
export const assistantStop = (id: string) => App.AssistantStop(id)
