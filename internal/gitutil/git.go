package gitutil

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// IsRepo reports whether root contains a .git directory.
func IsRepo(root string) bool {
	info, err := os.Stat(filepath.Join(root, ".git"))
	return err == nil && info.IsDir()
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

// DiffRenames returns rename pairs from `git diff -M --name-status` when available.
func DiffRenames(root string) (map[string]string, error) {
	if !IsRepo(root) || !GitAvailable() {
		return map[string]string{}, nil
	}
	cmd := exec.Command("git", "diff", "-M", "--name-status", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return map[string]string{}, nil
	}
	renames := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && strings.HasPrefix(fields[0], "R") {
			renames[fields[1]] = fields[2]
		}
	}
	return renames, nil
}
