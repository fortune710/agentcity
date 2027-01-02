package city

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var agentcityIgnoreLines = []string{
	".agentcity/state.json",
	".agentcity/cache.db",
	".agentcity/sync.json",
	".agentcity/sync-queue.json",
	".agentcity/reports/",
}

// EnsureGitignore appends AgentCity ephemeral paths to .gitignore when a
// .git directory or existing .gitignore is present. Idempotent.
func EnsureGitignore(root string) error {
	gitDir := filepath.Join(root, ".git")
	giPath := filepath.Join(root, ".gitignore")
	_, gitErr := os.Stat(gitDir)
	_, giErr := os.Stat(giPath)
	if os.IsNotExist(gitErr) && os.IsNotExist(giErr) {
		return nil
	}

	existing := map[string]bool{}
	var body strings.Builder
	if giErr == nil {
		f, err := os.Open(giPath) // #nosec G304
		if err != nil {
			return fmt.Errorf("open .gitignore: %w", err)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			body.WriteString(line)
			body.WriteByte('\n')
			existing[strings.TrimSpace(line)] = true
		}
		_ = f.Close()
		if err := sc.Err(); err != nil {
			return fmt.Errorf("read .gitignore: %w", err)
		}
	}

	var toAdd []string
	for _, line := range agentcityIgnoreLines {
		if !existing[line] {
			toAdd = append(toAdd, line)
		}
	}
	if len(toAdd) == 0 {
		return nil
	}
	if body.Len() > 0 && !strings.HasSuffix(body.String(), "\n") {
		body.WriteByte('\n')
	}
	if body.Len() > 0 {
		body.WriteString("\n# AgentCity ephemeral state\n")
	} else {
		body.WriteString("# AgentCity ephemeral state\n")
	}
	for _, line := range toAdd {
		body.WriteString(line)
		body.WriteByte('\n')
	}
	return atomicWrite(giPath, []byte(body.String()), 0o644)
}
