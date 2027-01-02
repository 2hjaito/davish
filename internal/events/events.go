// Package events holds the names of every event emitted from Go to the
// frontend. Keep in sync with frontend/src/lib/api/events.ts.
package events

// Event names, grouped by the service that emits them.
const (
	ConnStatus        = "conn:status"
	ConnHostKeyPrompt = "conn:hostkey-prompt"
	ConnLoginCheck    = "conn:login-check"
	TermData          = "term:data"
	TermExit          = "term:exit"
	FleetJob          = "fleet:job"
	SysmonTick        = "sysmon:tick"
	SysmonStatus      = "sysmon:status"
	LogsLine          = "logs:line"
	LogsEnd           = "logs:end"
	TransferProgress  = "transfer:progress"
	TransferDone      = "transfer:done"
	NotifyNew         = "notify:new"
	NotifyClear       = "notify:clear"
	AuditEntry        = "audit:entry"
	PackagesLine      = "packages:line"
	LockState         = "lock:state"
	TunnelChanged     = "tunnel:changed"
	UpdateProgress    = "update:progress"
	OllamaPull        = "ollama:pull"
	OllamaChat        = "ollama:chat"
	DatabaseExport    = "database:export"
	AssistantEvent    = "assistant:event"
)
