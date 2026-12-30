package city

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Options configures city initialization.
type Options struct {
	Name  string
	Force bool
}

// Init creates .agentcity/city.json in root (git or non-git).
func Init(root string, opts Options) (*City, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}
	name := opts.Name
	if name == "" {
		name = filepath.Base(abs)
	}

	agentDir := filepath.Join(abs, ".agentcity")
	cityPath := filepath.Join(agentDir, "city.json")
	if _, err := os.Stat(cityPath); err == nil && !opts.Force {
		return nil, fmt.Errorf("city already exists at %s (use --force to overwrite)", cityPath)
	}
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		return nil, fmt.Errorf("create .agentcity: %w", err)
	}

	c := &City{
		Schema:    "https://agentcity.dev/schemas/city.v1.schema.json",
		Version:   1,
		Name:      name,
		Grid:      Grid{Unit: 1, RoadWidth: 2},
		Districts: []District{},
		Buildings: []Building{},
		Overrides: Overrides{
			HiddenFolders: []string{"vendor", "dist", "node_modules", ".git"},
		},
	}
	if err := Validate(c); err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode city.json: %w", err)
	}
	data = append(data, '\n')
	if err := atomicWrite(cityPath, data, 0o644); err != nil {
		return nil, err
	}
	if err := EnsureGitignore(abs); err != nil {
		return nil, err
	}
	return c, nil
}

// NewBuildingID returns a stable-looking b_<short-hash> id.
func NewBuildingID(seed string) string {
	h := sha1.Sum([]byte(seed + "|" + time.Now().UTC().Format(time.RFC3339Nano)))
	return "b_" + hex.EncodeToString(h[:])[:6]
}

// NewDistrictID returns dst_<slug> for a relative folder path.
func NewDistrictID(relPath string) string {
	slug := strings.ToLower(relPath)
	slug = strings.ReplaceAll(slug, "\\", "_")
	slug = strings.ReplaceAll(slug, "/", "_")
	slug = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			return r
		}
		return '_'
	}, slug)
	if slug == "" || slug == "." {
		slug = "root"
	}
	return "dst_" + slug
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write temp: %w", err)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("chmod temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close temp: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("rename temp: %w", err)
	}
	return nil
}
