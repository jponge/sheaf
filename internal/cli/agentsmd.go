package cli

import "github.com/jponge/sheaf/internal/ops"

// autoRegenAgentsMD regenerates AGENTS.md if it already exists and noAgents
// is false. Errors are silently ignored: the user can always run
// `sheaf agents` explicitly.
func autoRegenAgentsMD(w *ops.Workspace, noAgents bool) {
	if noAgents || !ops.AgentsMDExists(w.Root) {
		return
	}
	data := ops.GenerateAgentsMD(w.Bundle(), w.Root)
	_ = ops.WriteAgentsMD(w.Root, data)
}
