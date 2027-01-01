package hooks

import _ "embed"

// AgentPluginHooksJSON is the hooks.json of the Agent Plugins 1.1 package in plugins/agent-plugin.
//
//go:embed agent_plugin_hooks.json
var AgentPluginHooksJSON []byte
