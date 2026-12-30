package gitutil

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// IsRepo reports whether root is a Git working tree (.git directory or gitfile).
func IsRepo(root string) bool {
	info, err := os.Stat(filepath.Join(root, ".git"))
	if err != nil {
		return false
	}
	if info.IsDir() {
		return true
	}
	// Linked worktrees / some submodule checkouts use a .git file.
	return info.Mode().IsRegular()
}

// GitAvailable reports whether the git binary is on PATH.
func GitAvailable() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

// LSFiles returns tracked file paths via `git ls-files -z`.
func LSFiles(root string) ([]string, error) {
	if !IsRepo(root) {
		return nil, fmt.Errorf("not a git repository: %s", root)
	}
	cmd := exec.Command("git", "ls-files", "-z")
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git ls-files: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	parts := bytes.Split(stdout.Bytes(), []byte{0})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) == 0 {
			continue
		}
		out = append(out, filepath.ToSlash(string(p)))
	}
	return out, nil
}

// DiffRenames returns rename pairs from `git diff --name-status -z -M HEAD`.
func DiffRenames(root string) (map[string]string, error) {
	if !IsRepo(root) || !GitAvailable() {
		return map[string]string{}, nil
	}
	cmd := exec.Command("git", "diff", "--name-status", "-z", "-M", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return map[string]string{}, nil
	}
	renames := map[string]string{}
	parts := bytes.Split(out, []byte{0})
	for i := 0; i < len(parts); {
		status := string(parts[i])
		if status == "" {
			i++
			continue
		}
		if strings.HasPrefix(status, "R") {
			if i+2 >= len(parts) {
				break
			}
			oldPath := filepath.ToSlash(string(parts[i+1]))
			newPath := filepath.ToSlash(string(parts[i+2]))
			if oldPath != "" && newPath != "" {
				renames[oldPath] = newPath
			}
			i += 3
			continue
		}
		// Other statuses: STATUS\0PATH\0
		i += 2
	}
	return renames, nil
}
