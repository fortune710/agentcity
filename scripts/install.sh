#!/bin/sh
# AgentCity installer: copies or downloads the CLI, then asks for telemetry consent.
set -eu

INSTALL_DIR="${AGENTCITY_INSTALL_DIR:-/usr/local/bin}"
CONFIG_DIR="${HOME}/.config/agentcity"
CONFIG_FILE="${CONFIG_DIR}/config.yaml"
REPO="${AGENTCITY_REPO:-fortune710/agentcity}"

say() { printf '%s\n' "$*"; }

install_binary() {
	mkdir -p "$INSTALL_DIR"
	if [ -n "${AGENTCITY_BIN:-}" ]; then
		cp "$AGENTCITY_BIN" "${INSTALL_DIR}/agentcity"
		chmod 755 "${INSTALL_DIR}/agentcity"
		return
	fi
	os=$(uname -s | tr '[:upper:]' '[:lower:]')
	arch=$(uname -m)
	case "$arch" in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) say "unsupported architecture: $arch"; exit 1 ;;
	esac
	case "$os" in
	linux | darwin) ;;
	*) say "unsupported OS: $os"; exit 1 ;;
	esac
	version="${AGENTCITY_VERSION:-latest}"
	if [ "$version" = "latest" ]; then
		url="https://github.com/${REPO}/releases/latest/download/agentcity_${os}_${arch}.tar.gz"
	else
		url="https://github.com/${REPO}/releases/download/${version}/agentcity_${version}_${os}_${arch}.tar.gz"
	fi
	tmpdir=$(mktemp -d)
	trap 'rm -rf "$tmpdir"' EXIT
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$url" -o "${tmpdir}/agentcity.tgz"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "${tmpdir}/agentcity.tgz" "$url"
	else
		say "curl or wget is required to download AgentCity"
		exit 1
	fi
	tar -xzf "${tmpdir}/agentcity.tgz" -C "$tmpdir"
	found=$(find "$tmpdir" -type f -name agentcity | head -n 1)
	[ -n "$found" ] || { say "downloaded archive did not contain agentcity"; exit 1; }
	cp "$found" "${INSTALL_DIR}/agentcity"
	chmod 755 "${INSTALL_DIR}/agentcity"
}

is_ci() {
	[ "${CI:-}" = "true" ] || [ "${CI:-}" = "1" ] || [ "${GITHUB_ACTIONS:-}" = "true" ]
}

can_prompt() {
	if [ "${AGENTCITY_FORCE_PROMPT:-}" = "1" ]; then
		return 0
	fi
	if is_ci; then
		return 1
	fi
	[ -t 0 ]
}

write_config() {
	enabled="$1"
	mkdir -p "$CONFIG_DIR"
	install_id=""
	if [ -f "$CONFIG_FILE" ]; then
		install_id=$(awk '/installId:/ { print $2; exit }' "$CONFIG_FILE" | tr -d '"' || true)
	fi
	if [ -z "$install_id" ]; then
		if [ -r /proc/sys/kernel/random/uuid ]; then
			install_id=$(cat /proc/sys/kernel/random/uuid)
		else
			install_id=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
		fi
	fi
	cat >"$CONFIG_FILE" <<EOF
port: 4747
host: 127.0.0.1
telemetry:
  enabled: ${enabled}
  prompted: true
  installId: ${install_id}
  host: https://us.i.posthog.com
EOF
	chmod 600 "$CONFIG_FILE"
}

prompt_telemetry() {
	enabled="false"
	case "${AGENTCITY_TELEMETRY:-}" in
	on | true | 1 | yes)
		write_config true
		say "telemetry: on (AGENTCITY_TELEMETRY)"
		return
		;;
	off | false | 0 | no)
		write_config false
		say "telemetry: off (AGENTCITY_TELEMETRY)"
		return
		;;
	esac
	if can_prompt; then
		say "AgentCity can send optional telemetry to help improve the CLI."
		say "Collected fields: CLI version, OS, architecture, command names, timings, and a pseudonymous install ID."
		say "Never source code or file contents."
		printf 'Enable telemetry? [Y/n] '
		answer=""
		IFS= read -r answer || true
		case "$answer" in
		"" | y | Y | yes | YES) enabled="true" ;;
		esac
	else
		say "telemetry: off (non-interactive install)"
	fi
	write_config "$enabled"
	if [ "$enabled" = "true" ]; then
		say "telemetry: on"
	else
		say "telemetry: off"
	fi
}

# start_daemon registers the background service that tracks every city.
start_daemon() {
	case "${AGENTCITY_DAEMON:-}" in
	off | false | 0 | no)
		say "background daemon: off (AGENTCITY_DAEMON)"
		return
		;;
	esac
	if is_ci; then
		return
	fi
	# Under sudo the service would belong to root, not to the person installing.
	if [ -n "${SUDO_USER:-}" ] && [ "$(id -u)" = "0" ]; then
		say "run 'agentcity daemon enable' as ${SUDO_USER} to track your cities in the background"
		return
	fi
	if ! "${INSTALL_DIR}/agentcity" daemon enable; then
		say "the background daemon was not started; run 'agentcity daemon enable' to try again"
	fi
}

install_binary
prompt_telemetry
say "installed agentcity to ${INSTALL_DIR}/agentcity"
start_daemon
