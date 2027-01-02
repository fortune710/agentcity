package citysync

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/citybuild"
)

const marker = "SECRET_SOURCE_MARKER"

func put(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

// build writes city.json for the files in root, as init and up do.
func build(t *testing.T, root string) *city.City {
	t.Helper()
	prev, err := citybuild.Load(root)
	if err != nil {
		prev, err = city.Init(root, city.Options{Name: "demo"})
		require.NoError(t, err)
	}
	c, _, _, err := citybuild.Rebuild(root, prev)
	require.NoError(t, err)
	require.NoError(t, citybuild.Write(root, c))
	return c
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func paths(d Document) map[string]Metrics {
	out := map[string]Metrics{}
	for _, b := range d.Buildings {
		if b.Path != nil {
			out[*b.Path] = b.Metrics
		}
	}
	return out
}

func TestReadFolderWithoutGit(t *testing.T) {
	root := t.TempDir()
	source := "package main\n\n// " + marker + "\nfunc main() {\n}\n"
	put(t, root, "core/main.go", source)
	put(t, root, "util.py", "x = 1\n")
	c := build(t, root)

	folder, err := ReadFolder(root)
	require.NoError(t, err)
	assert.Nil(t, folder.Doc.Repo)
	assert.Nil(t, folder.Doc.CommitSHA)
	assert.Equal(t, "demo", folder.Doc.Name)
	require.NoError(t, folder.Doc.Validate())
	assert.Equal(t, Metrics{LOC: 3, Bytes: int64(len(source)), Language: "go", Tier: "house"},
		paths(folder.Doc)["core/main.go"])
	assert.Equal(t, 1, paths(folder.Doc)["util.py"].LOC)
	raw, err := json.Marshal(folder.Doc)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), marker, "no source is shared")

	// city.json is a file anyone can edit: it cannot pull in other files.
	outside := t.TempDir()
	put(t, outside, "other.go", "package other\n")
	bad := "../" + filepath.Base(outside) + "/other.go"
	c.Buildings = append(c.Buildings, city.Building{
		ID: "b_bad", Path: &bad, DistrictID: "dst_root", Footprint: city.Footprint{W: 1, D: 1}, LotStatus: "occupied",
	})
	if runtime.GOOS != "windows" {
		require.NoError(t, os.Symlink(filepath.Join(outside, "other.go"), filepath.Join(root, "link.go")))
		link := "link.go"
		c.Buildings = append(c.Buildings, city.Building{
			ID: "b_link", Path: &link, DistrictID: "dst_root", Footprint: city.Footprint{W: 1, D: 1}, LotStatus: "occupied",
		})
	}
	require.NoError(t, citybuild.Write(root, c))
	folder, err = ReadFolder(root)
	require.NoError(t, err)
	assert.Len(t, paths(folder.Doc), 2)
}

func TestReadFolderSharesOnlyWhatIsCommitted(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "remote", "add", "origin", "https://x-access-token:ghs_secret@github.com/org/repo.git")
	put(t, root, "core/main.go", "package main\n")
	git(t, root, "add", "core/main.go")
	build(t, root)

	_, err := ReadFolder(root)
	require.ErrorContains(t, err, "committed")

	git(t, root, "commit", "-qm", "first")
	put(t, root, "core/main.go", "package main\n\nfunc a() {}\n\nfunc b() {}\n")
	put(t, root, "secret-plans/draft.go", "package draft\n")
	git(t, root, "add", "secret-plans/draft.go") // staged, not committed
	c := build(t, root)
	gone := city.Building{
		ID: "b_gone", PreviousPath: "never-committed.go", DistrictID: "dst_core",
		Footprint: city.Footprint{W: 1, D: 1}, Pos: city.Pos{X: 90}, LotStatus: "empty",
	}
	c.Buildings = append(c.Buildings, gone)
	require.NoError(t, citybuild.Write(root, c))

	folder, err := ReadFolder(root)
	require.NoError(t, err)
	assert.Equal(t, ptr("https://github.com/org/repo"), folder.Doc.Repo)
	assert.Equal(t, git(t, root, "rev-parse", "HEAD"), *folder.Doc.CommitSHA)
	assert.Equal(t, map[string]Metrics{"core/main.go": {LOC: 1, Bytes: 13, Language: "go", Tier: "house"}},
		paths(folder.Doc), "the file as committed, and nothing that is not")
	raw, err := json.Marshal(folder.Doc)
	require.NoError(t, err)
	for _, private := range []string{"secret-plans", "never-committed", "ghs_secret"} {
		assert.NotContains(t, string(raw), private)
	}
	require.NoError(t, folder.Doc.Validate())
	assert.Equal(t, "demo", folder.City.Name)
	assert.Len(t, folder.Keys, len(folder.City.Buildings))
}

func TestReadFolderSaysWhatIsMissing(t *testing.T) {
	_, err := ReadFolder(t.TempDir())
	require.ErrorIs(t, err, os.ErrNotExist)

	root := t.TempDir()
	build(t, root)
	put(t, root, ".agentcity/overrides.yaml", "hiddenFolders: {")
	_, err = ReadFolder(root)
	require.ErrorContains(t, err, "overrides")
}

// A city need not be at the top of its repository.
func TestAFolderInsideARepositorySharesOnlyWhatIsCommitted(t *testing.T) {
	top := t.TempDir()
	git(t, top, "init", "-q", "-b", "main")
	git(t, top, "remote", "add", "origin", "https://github.com/org/repo.git")
	put(t, top, ".gitignore", "private/\n")
	put(t, top, "outside.go", "package outside\n")
	root := filepath.Join(top, "svc")
	put(t, root, "core/main.go", "package main\n")
	git(t, top, "add", "-A")
	git(t, top, "commit", "-qm", "first")
	put(t, root, "core/draft.go", "package main\n") // never committed
	put(t, root, "private/acme-plan.md", "plan\n")  // ignored by the repository
	build(t, root)

	folder, err := ReadFolder(root)
	require.NoError(t, err)
	assert.Equal(t, map[string]Metrics{"core/main.go": {LOC: 1, Bytes: 13, Language: "go", Tier: "house"}},
		paths(folder.Doc))
	assert.Equal(t, ptr("https://github.com/org/repo"), folder.Doc.Repo)
	require.NotNil(t, folder.Doc.CommitSHA)
	assert.Equal(t, git(t, top, "rev-parse", "HEAD"), *folder.Doc.CommitSHA)
	raw, err := json.Marshal(folder.Doc)
	require.NoError(t, err)
	for _, private := range []string{"acme", "draft", "outside"} {
		assert.NotContains(t, string(raw), private)
	}

	// A folder with nothing committed shares nothing of itself.
	fresh := filepath.Join(top, "new-service")
	put(t, fresh, "secret.go", "package secret\n")
	build(t, fresh)
	folder, err = ReadFolder(fresh)
	require.NoError(t, err)
	assert.Empty(t, folder.Doc.Buildings)
}

// A home directory kept in git ignores the projects inside it, which are not
// part of that repository.
func TestAFolderARepositoryIgnoresIsNotPartOfIt(t *testing.T) {
	top := t.TempDir()
	git(t, top, "init", "-q")
	put(t, top, ".gitignore", "*\n")
	root := filepath.Join(top, "project")
	put(t, root, "main.go", "package main\n")
	build(t, root)

	folder, err := ReadFolder(root)
	require.NoError(t, err)
	assert.Nil(t, folder.Doc.Repo)
	assert.Nil(t, folder.Doc.CommitSHA)
	assert.Len(t, paths(folder.Doc), 1)
}
