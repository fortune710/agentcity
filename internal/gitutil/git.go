package gitutil

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// Enclosing reports whether root, a folder below the top of a working tree, is
// part of that repository. One that the repository ignores and tracks nothing
// in is not: a home directory kept in git holds projects of their own. Without
// git there is no telling, and the folder counts as part.
func Enclosing(root string) bool {
	dir, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	for top := filepath.Dir(dir); !IsRepo(top); top = filepath.Dir(top) {
		if top == filepath.Dir(top) {
			return false
		}
	}
	// check-ignore fails for a folder that is not ignored.
	if !GitAvailable() || command(dir, "check-ignore", "-q", ".").Run() != nil {
		return true
	}
	tracked, err := command(dir, "ls-files", "-z").Output()
	return err != nil || len(tracked) > 0
}

// Dirs returns the folder that holds root's HEAD and the one that holds the
// repository's refs. They differ in a linked worktree.
func Dirs(root string) (gitDir, commonDir string, err error) {
	out, err := command(root, "rev-parse", "--absolute-git-dir", "--git-common-dir").Output()
	if err != nil {
		return "", "", fmt.Errorf("git rev-parse: %w", err)
	}
	gitDir, commonDir, ok := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if !ok {
		return "", "", errors.New("git rev-parse: no common directory")
	}
	gitDir, commonDir = filepath.FromSlash(strings.TrimSpace(gitDir)), filepath.FromSlash(strings.TrimSpace(commonDir))
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(root, commonDir)
	}
	return filepath.Clean(gitDir), filepath.Clean(commonDir), nil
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

// Head returns the commit checked out in root, or "" before the first commit.
func Head(root string) (string, error) {
	out, err := command(root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}").Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// RemoteURL returns the address of origin as configured, or "". It can hold
// credentials.
func RemoteURL(root string) string {
	out, _ := command(root, "config", "--get", "remote.origin.url").Output() // none is not a failure
	return strings.TrimSpace(string(out))
}

// ReadCommitted calls fn with the content that commit has for each path in want
// that is a file of at most maxBytes. Paths are relative to root, and nothing
// outside it is read. Links are not followed.
func ReadCommitted(root, commit string, want map[string]bool, maxBytes int64, fn func(string, []byte)) error {
	tree, err := command(root, "ls-tree", "-r", "-z", commit).Output()
	if err != nil {
		return fmt.Errorf("git ls-tree: %w", err)
	}
	var paths []string
	var ids bytes.Buffer
	for _, entry := range strings.Split(string(tree), "\x00") {
		meta, path, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(meta) // mode, type, id
		if len(fields) == 3 && fields[1] == "blob" && fields[0] != "120000" && want[path] {
			paths = append(paths, path)
			ids.WriteString(fields[2] + "\n")
		}
	}
	cmd := command(root, "cat-file", "--batch")
	cmd.Stdin = &ids
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("git cat-file: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git cat-file: %w", err)
	}
	if err := readBlobs(bufio.NewReader(out), paths, maxBytes, fn); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("git cat-file: %w", err)
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("git cat-file: %w", err)
	}
	return nil
}

// readBlobs reads what cat-file answers: "id type size", the content, a newline.
func readBlobs(r *bufio.Reader, paths []string, maxBytes int64, fn func(string, []byte)) error {
	for _, path := range paths {
		header, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		fields := strings.Fields(header)
		if len(fields) != 3 {
			return errors.New("an object is missing")
		}
		size, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || size < 0 {
			return errors.New("unreadable answer")
		}
		if size > maxBytes {
			if _, err := io.CopyN(io.Discard, r, size+1); err != nil {
				return err
			}
			continue
		}
		content := make([]byte, size+1)
		if _, err := io.ReadFull(r, content); err != nil {
			return err
		}
		fn(path, content[:size])
	}
	return nil
}
