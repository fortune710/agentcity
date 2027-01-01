package hooks

import _ "embed"

// AgentPluginHooksJSON is the hooks.json of the Agent Plugins 1.1 package in plugins/agent-plugin.
//
//go:embed agent_plugin_hooks.json
var AgentPluginHooksJSON []byte

// AgentPluginManifestJSON is the plugin.json of the Agent Plugins 1.1 package.
//
//go:embed agent_plugin.json
var AgentPluginManifestJSON []byte

// ClaudeSettingsJSON is the native type:http settings template for init --hooks.
//
//go:embed claude_settings.json
var ClaudeSettingsJSON []byte

// CodexHooksJSON is the Codex native fallback hooks template for init --hooks.
//
//go:embed codex_hooks.json
var CodexHooksJSON []byte

// AntigravityHooksJSON is the Antigravity native fallback hooks template for init --hooks.
//
//go:embed antigravity_hooks.json
var AntigravityHooksJSON []byte

// CursorHooksJSON is the Grok Build / Cursor version:1 hooks template for init --hooks.
//
//go:embed cursor_hooks.json
var CursorHooksJSON []byte
