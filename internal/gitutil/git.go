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

// command runs git in root without letting the repository choose programs to
// run. The daemon reads folders the user never opened, such as an unpacked
// archive, whose .git/config could otherwise name any program.
func command(root string, args ...string) *exec.Cmd {
	safe := append([]string{
		"-c", "core.fsmonitor=false",
		"-c", "core.hooksPath=/dev/null",
	}, args...)
	cmd := exec.Command("git", safe...) // #nosec G204 -- fixed subcommands
	cmd.Dir = root
	// No transport may run either: a partial clone fetches missing objects.
	cmd.Env = append(os.Environ(), "GIT_ALLOW_PROTOCOL=none", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	return cmd
}

// definesFilters reports whether the repository's own configuration names
// filter programs, which git runs when it reads changed files.
func definesFilters(root string) bool {
	for _, scope := range []string{"--local", "--worktree"} {
		// Exit status 1 means that nothing matched.
		out, _ := command(root, "config", scope, "--includes", "--name-only", "--get-regexp", `^filter\.`).Output()
		if len(out) > 0 {
			return true
		}
	}
	return false
}

// LSFiles returns tracked file paths via `git ls-files -z`.
func LSFiles(root string) ([]string, error) {
	if !IsRepo(root) {
		return nil, fmt.Errorf("not a git repository: %s", root)
	}
	cmd := command(root, "ls-files", "-z")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git ls-files: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	parts := bytes.Split(stdout.Bytes(), []byte{0})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) == 0 || !filepath.IsLocal(filepath.FromSlash(string(p))) {
			continue
		}
		out = append(out, filepath.ToSlash(string(p)))
	}
	return out, nil
}

// DiffRenames returns rename pairs from `git diff --name-status -z -M HEAD`.
func DiffRenames(root string) (map[string]string, error) {
	if !IsRepo(root) || !GitAvailable() || definesFilters(root) {
		return map[string]string{}, nil
	}
	cmd := command(root, "diff", "--name-status", "-z", "-M",
		"--no-ext-diff", "--no-textconv", "--ignore-submodules=all", "HEAD")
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
