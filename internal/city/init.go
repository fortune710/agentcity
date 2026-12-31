package city

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

	gitignoreBody, hadGitignore, err := readGitignoreIfPresent(abs)
	if err != nil {
		return nil, err
	}
	dirPatterns := parseGitignoreDirectoryPatterns(gitignoreBody)

	if err := os.MkdirAll(agentDir, 0o750); err != nil {
		return nil, fmt.Errorf("create .agentcity: %w", err)
	}

	hidden := []string{"vendor", "dist", "node_modules", ".git"}
	if hadGitignore {
		hidden = mergeHiddenFolders(hidden, dirPatterns)
	}

	c := &City{
		Schema:    "https://agentcity.dev/schemas/city.v1.schema.json",
		Version:   1,
		Name:      name,
		Grid:      Grid{Unit: 1, RoadWidth: 2},
		Districts: []District{},
		Buildings: []Building{},
		Overrides: Overrides{
			HiddenFolders: hidden,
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
	if hadGitignore {
		if err := importGitignoreDirectoryIgnores(abs, dirPatterns); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// NewBuildingID returns a stable-looking b_<short-hash> id from seed.
// Pass a rename-stable seed (typically content hash and/or original path).
func NewBuildingID(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "b_" + hex.EncodeToString(sum[:])[:6]
}

// NewDistrictID returns dst_<slug> for a relative folder path.
func NewDistrictID(relPath string) string {
	relPath = strings.TrimSpace(relPath)
	if relPath == "" || relPath == "." {
		return "dst_root"
	}
	slug := strings.ToLower(relPath)
	slug = strings.ReplaceAll(slug, "\\", "_")
	slug = strings.ReplaceAll(slug, "/", "_")
	slug = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			return r
		}
		return '_'
	}, slug)
	slug = strings.Trim(slug, "_")
	if slug == "" {
		slug = "root"
	}
	return "dst_" + slug
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return fmt.Errorf("write temp: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename temp: %w", err)
	}
	return nil
}
