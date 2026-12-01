package acp

// Agent is how to start an ACP agent. Commands follow the ACP registry at cdn.agentclientprotocol.com/registry.
type Agent struct {
	Name        string
	DisplayName string
	Command     string
	Args        []string
	InstallHint string
}

var Agents = []Agent{
	{Name: "claude-acp", DisplayName: "Claude (ACP)", Command: "claude-agent-acp", InstallHint: "npm install -g @agentclientprotocol/claude-agent-acp"},
	{Name: "codex", DisplayName: "Codex", Command: "codex-acp", InstallHint: "npm install -g @agentclientprotocol/codex-acp"},
	{Name: "gemini", DisplayName: "Gemini CLI", Command: "gemini", Args: []string{"--acp"}, InstallHint: "npm install -g @google/gemini-cli"},
	{Name: "opencode", DisplayName: "OpenCode", Command: "opencode", Args: []string{"acp"}, InstallHint: "npm install -g opencode-ai"},
}
