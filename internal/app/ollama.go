package app

import "davish/internal/ollama"

// OllamaFind looks for Ollama in the server's containers and on the server
// itself, read-only.
func (a *App) OllamaFind(serverID string) (ollama.Found, error) {
	if err := a.lock.Check(); err != nil {
		return ollama.Found{}, err
	}
	return a.ollama.Find(a.ctx, serverID)
}

// OllamaVersion asks the Ollama at host:port its version; it also tests an
// address before it is added.
func (a *App) OllamaVersion(serverID, host string, port int) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.ollama.Version(a.ctx, serverID, host, port)
}

// OllamaModels lists an instance's models, marking those loaded in memory.
func (a *App) OllamaModels(serverID, host string, port int) ([]ollama.Model, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.ollama.Models(a.ctx, serverID, host, port)
}

// OllamaPullLine is the request a pull sends, as a curl command, for the
// confirmation before a model is replaced by its newer version.
func (a *App) OllamaPullLine(host string, port int, model string) (string, error) {
	return ollama.PullLine(host, port, model)
}

// OllamaPull starts pulling a model; ollama:pull events follow.
func (a *App) OllamaPull(serverID, host string, port int, model string) (ollama.PullProgress, error) {
	if err := a.lock.Check(); err != nil {
		return ollama.PullProgress{}, err
	}
	return a.ollama.Pull(serverID, host, port, model)
}

// OllamaPulls lists the pulls running on a server.
func (a *App) OllamaPulls(serverID string) ([]ollama.PullProgress, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.ollama.Pulls(serverID), nil
}

// OllamaCancelPull stops a pull.
func (a *App) OllamaCancelPull(key string) {
	a.ollama.CancelPull(key)
}

// OllamaDeleteLine is the request a delete sends, as a curl command.
func (a *App) OllamaDeleteLine(host string, port int, model string) (string, error) {
	return ollama.DeleteLine(host, port, model)
}

// OllamaDelete removes a model, after the confirmation of OllamaDeleteLine.
func (a *App) OllamaDelete(serverID, host string, port int, model string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.ollama.Delete(a.change(), serverID, host, port, model)
}

// OllamaChat sends a conversation to a model and returns the reply's
// stream ID; ollama:chat events carry the reply.
func (a *App) OllamaChat(serverID, host string, port int, model string, messages []ollama.ChatMessage) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.ollama.Chat(serverID, host, port, model, messages)
}

// OllamaStopChat ends a reply where it is.
func (a *App) OllamaStopChat(streamID string) {
	a.ollama.StopChat(streamID)
}
