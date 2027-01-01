package localserver

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fortune710/agentcity/internal/pathutil"
)

const (
	previewBytes  = 4096
	previewHidden = "Preview hidden: this file may hold secrets."
)

var secretNames = []string{
	".npmrc", ".netrc", ".pypirc", "credentials", "credentials.json",
	"secrets.json", "secrets.yaml", "secrets.yml", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519",
}

var secretExtensions = []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".tfvars"}

// mayHoldSecrets judges a file by its name.
func mayHoldSecrets(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	return strings.HasPrefix(name, ".env") || slices.Contains(secretNames, name) ||
		slices.Contains(secretExtensions, filepath.Ext(name))
}

// readPreview returns the start of a file of the city. Any local program can
// ask for one, so it never shows likely secrets, and never anything that a
// link or a crafted path would take it to outside the city.
func readPreview(root, rel string) string {
	if mayHoldSecrets(rel) {
		return previewHidden
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	if _, ok := pathutil.Within(pathutil.Resolve(root), pathutil.Resolve(full)); !ok {
		return ""
	}
	f, err := os.Open(full) // #nosec G304 -- checked to be a file of the city
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	body, err := io.ReadAll(io.LimitReader(f, previewBytes))
	if err != nil {
		return ""
	}
	return string(body)
}
