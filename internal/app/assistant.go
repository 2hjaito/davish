package app

import (
	"os"
	"path/filepath"

	"davish/internal/assistant"
	"davish/internal/events"
	"davish/internal/store"
)

// newAssistant wires the Assistant's agent (ADR 0049): the user's Claude
// Code, reading one server through an MCP grant.
func (a *App) newAssistant(dir string) *assistant.Manager {
	local, err := store.LocalDir()
	if err != nil {
		local = dir
	}
	home, _ := os.UserHomeDir()
	self, err := os.Executable()
	if err != nil {
		self = "Davish"
	}
	return assistant.New(assistant.Config{
		Dir: filepath.Join(local, "assistant"), Home: home, Self: self,
		Grant: a.mcp,
		Emit:  func(e assistant.Event) { emitter{a}.Emit(events.AssistantEvent, e) },
		Log:   a.log,
	})
}

// AssistantFind looks for Claude Code (at cliPath when set) and checks it.
func (a *App) AssistantFind(cliPath string) assistant.Info {
	return a.assistant.Find(a.ctx, cliPath)
}

// AssistantStart begins a conversation about serverID and returns its id;
// its events arrive as assistant:event.
func (a *App) AssistantStart(serverID, cliPath string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.assistant.Start(a.ctx, serverID, cliPath)
}

// AssistantSend asks the next question in a conversation.
func (a *App) AssistantSend(id, text string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.assistant.Send(id, text)
}

// AssistantStop ends a conversation.
func (a *App) AssistantStop(id string) {
	a.assistant.Stop(id)
}
