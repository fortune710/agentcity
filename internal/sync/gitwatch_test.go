package citysync

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func commit(t *testing.T, dir, name, content string) {
	t.Helper()
	put(t, dir, name, content)
	gitIn(t, dir, "add", name)
	gitIn(t, dir, "commit", "-qm", name)
}

// syncedAfter waits for the sync that action causes, without moving the clock.
func (r *autoRig) syncedAfter(action func()) {
	r.t.Helper()
	for settled := false; !settled; {
		select {
		case <-r.calls:
		case <-time.After(200 * time.Millisecond):
			settled = true
		}
	}
	action()
	r.synced()
}

func TestCommitsBranchesAndPushesAreSentAtOnce(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	commit(t, repo, "a.go", "package a\n")

	r := newAutoRig(t, repo)
	r.synced()
	r.syncedAfter(func() { commit(t, repo, "b.go", "package a\n") })
	r.syncedAfter(func() { gitIn(t, repo, "checkout", "-qb", "feature/roads") })
	// The branch's folder did not exist when watching began.
	r.syncedAfter(func() { commit(t, repo, "c.go", "package a\n") })
	r.syncedAfter(func() { gitIn(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD") })
}

func TestAWorktreeSeesItsCommits(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	commit(t, repo, "a.go", "package a\n")
	tree := filepath.Join(t.TempDir(), "tree")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "side", tree)

	r := newAutoRig(t, tree)
	r.synced()
	r.syncedAfter(func() { commit(t, tree, "b.go", "package a\n") })
}
