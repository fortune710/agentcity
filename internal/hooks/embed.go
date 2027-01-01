package hooks

import _ "embed"

// AgentPluginHooksJSON is the hooks.json of the Agent Plugins 1.1 package in plugins/agent-plugin.
//
//go:embed agent_plugin_hooks.json
var AgentPluginHooksJSON []byte

// ClaudeSettingsJSON is the native type:http settings template for init --hooks.
//
//go:embed claude_settings.json
var ClaudeSettingsJSON []byte
