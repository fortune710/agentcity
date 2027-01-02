package citysync

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/citybuild"
)

// hub is a sync server in memory, with the real server's rules for versions.
type hub struct {
	mu      sync.Mutex
	docs    map[string]Document
	version map[string]int64
	calls   []string
	status  int // when set, every request gets this
	busy    int // how many patches to refuse as conflicts
}

func newHub(t *testing.T) (*hub, *Client) {
	t.Helper()
	h := &hub{docs: map[string]Document{}, version: map[string]int64{}}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return h, &Client{Host: srv.URL, Token: "t"}
}

func (h *hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, r.Method+" "+r.URL.Path[len("/v1/cities"):])
	if h.status != 0 {
		w.WriteHeader(h.status)
		return
	}
	var body []byte
	if zr, err := gzip.NewReader(r.Body); err == nil {
		body, _ = io.ReadAll(zr)
	}
	id := strings.Split(r.URL.Path+"//", "/")[3]
	state := func() State {
		doc := h.docs[id]
		return State{
			CityID: id, Version: h.version[id], LayoutHash: doc.LayoutHash(), MetricsHash: doc.MetricsHash(),
			CommitSHA: doc.CommitSHA,
		}
	}
	if _, known := h.docs[id]; !known && id != "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch {
	case r.Method == http.MethodPost:
		var doc Document
		_ = json.Unmarshal(body, &doc)
		id = "cty_" + strings.Repeat("a", 23) + string(rune('0'+len(h.docs)))
		h.docs[id], h.version[id] = doc, 1
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodPatch:
		var change struct {
			BaseVersion int64 `json:"baseVersion"`
			Ops         []Op  `json:"ops"`
		}
		_ = json.Unmarshal(body, &change)
		next, err := Apply(h.docs[id], change.Ops)
		if change.BaseVersion != h.version[id] || err != nil || h.busy > 0 {
			h.busy--
			w.WriteHeader(http.StatusConflict)
			return
		}
		h.docs[id], h.version[id] = next, h.version[id]+1
	case !strings.HasSuffix(r.URL.Path, "/head"):
		_ = json.NewEncoder(w).Encode(Remote{State: state(), Document: h.docs[id]})
		return
	}
	_ = json.NewEncoder(w).Encode(state())
}

func (h *hub) took() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	calls := h.calls
	h.calls = nil
	return calls
}

func syncIn(t *testing.T, c *Client, root string) Result {
	t.Helper()
	res, err := Sync(context.Background(), c, root, Options{})
	require.NoError(t, err)
	return res
}

func lots(t *testing.T, root string) map[string]city.Pos {
	t.Helper()
	c, err := citybuild.Load(root)
	require.NoError(t, err)
	out := map[string]city.Pos{}
	for _, b := range c.Buildings {
		if b.Path != nil {
			out[*b.Path] = b.Pos
		}
	}
	return out
}

func TestSyncCreatesThenSendsOnlyChanges(t *testing.T) {
	h, client := newHub(t)
	root := t.TempDir()
	put(t, root, "a.go", "package a\n")
	put(t, root, ".gitignore", "node_modules/\n")
	build(t, root)

	res := syncIn(t, client, root)
	assert.Equal(t, Created, res.Action)
	assert.EqualValues(t, 1, res.Version)
	assert.Equal(t, 3, res.Lots, ".gitignore and .agentcityignore are files of the city too")
	assert.Positive(t, res.Uploaded)
	stored, err := citybuild.Load(root)
	require.NoError(t, err)
	assert.Equal(t, res.CityID, stored.CityID, "city.json remembers the city")
	ignored, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	require.NoError(t, err)
	assert.Contains(t, string(ignored), ".agentcity/sync.json")
	assert.Equal(t, []string{"POST "}, h.took())

	assert.Equal(t, UpToDate, syncIn(t, client, root).Action)
	assert.Equal(t, []string{"GET /" + res.CityID + "/head"}, h.took(), "nothing else is asked or sent")

	put(t, root, "a.go", "package a\n\nfunc A() {}\n")
	build(t, root)
	dry, err := Sync(context.Background(), client, root, Options{DryRun: true, Refresh: true})
	require.NoError(t, err)
	assert.Equal(t, Patched, dry.Action)
	assert.Positive(t, dry.Changes)
	assert.Equal(t, []string{"GET /" + res.CityID + "/head"}, h.took(), "a dry run sends nothing")

	res = syncIn(t, client, root)
	assert.Equal(t, Patched, res.Action)
	assert.EqualValues(t, 2, res.Version)
	shared := h.docs[res.CityID]
	assert.Equal(t, 2, shared.Buildings[keyAt(shared, "a.go")].Metrics.LOC)
	assert.Equal(t, []string{"GET /" + res.CityID + "/head", "PATCH /" + res.CityID}, h.took())

	// Without its notes, as on another clone, the same content is recognised.
	require.NoError(t, os.Remove(filepath.Join(root, ".agentcity", "sync.json")))
	assert.Equal(t, UpToDate, syncIn(t, client, root).Action)
	assert.Equal(t, []string{"GET /" + res.CityID + "/head"}, h.took())
}

// clone copies a city's folder as a teammate's checkout would have it.
func clone(t *testing.T, from string) string {
	t.Helper()
	to := t.TempDir()
	for _, name := range []string{"a.go", ".agentcity/city.json"} {
		content, err := os.ReadFile(filepath.Join(from, name))
		require.NoError(t, err)
		put(t, to, name, string(content))
	}
	return to
}

func TestTwoMachinesMergeAndKeepEachOthersLots(t *testing.T) {
	h, client := newHub(t)
	mine := t.TempDir()
	put(t, mine, "a.go", "package a\n")
	build(t, mine)
	id := syncIn(t, client, mine).CityID
	theirs := clone(t, mine)
	assert.Equal(t, UpToDate, syncIn(t, client, theirs).Action)

	put(t, theirs, "theirs.go", "package a\n")
	build(t, theirs)
	assert.Equal(t, Patched, syncIn(t, client, theirs).Action)
	put(t, mine, "mine.go", "package a\n")
	build(t, mine)
	h.took()
	res := syncIn(t, client, mine)
	assert.Equal(t, Merged, res.Action)
	assert.Equal(t, 1, res.Conflicts)
	assert.EqualValues(t, 3, res.Version)
	assert.Equal(t, []string{
		"GET /" + id + "/head", "PATCH /" + id, "GET /" + id, "PATCH /" + id,
	}, h.took(), "refused, pulled, merged and sent again")

	shared := h.docs[id]
	require.Len(t, shared.Buildings, 3)
	noOverlaps(t, shared, keyAt(shared, "mine.go"))
	assert.NotContains(t, lots(t, mine), "theirs.go", "a file this machine lacks is not put in city.json")
	assert.Equal(t, shared.Buildings[keyAt(shared, "mine.go")].Pos, lots(t, mine)["mine.go"],
		"city.json follows where the merge put it")

	// Another change here must not remove what only they have.
	put(t, mine, "a.go", "package a\n\nfunc A() {}\n")
	build(t, mine)
	assert.Equal(t, Patched, syncIn(t, client, mine).Action)
	assert.Len(t, h.docs[id].Buildings, 3)

	// They pull, then receive my file: it takes the shared place.
	assert.Equal(t, Pulled, syncIn(t, client, theirs).Action)
	put(t, theirs, "a.go", "package a\n\nfunc A() {}\n")
	put(t, theirs, "mine.go", "package a\n")
	build(t, theirs)
	assert.Contains(t, []Action{UpToDate, Patched}, syncIn(t, client, theirs).Action)
	assert.Equal(t, h.docs[id].Buildings[keyAt(h.docs[id], "mine.go")].Pos, lots(t, theirs)["mine.go"])

	// A file removed here is removed there.
	require.NoError(t, os.Remove(filepath.Join(mine, "mine.go")))
	build(t, mine)
	syncIn(t, client, mine)
	assert.Empty(t, keyAt(h.docs[id], "mine.go"))
	assert.NotEmpty(t, keyAt(h.docs[id], "theirs.go"))
}

func keyAt(d Document, path string) string {
	for key, b := range d.Buildings {
		if deref(b.Path) == path {
			return key
		}
	}
	return ""
}

func TestSyncReportsWhatStopsIt(t *testing.T) {
	h, client := newHub(t)
	ctx := context.Background()
	root := t.TempDir()
	_, err := Sync(ctx, client, root, Options{})
	require.ErrorIs(t, err, os.ErrNotExist)
	put(t, root, "a.go", "package a\n")
	c := build(t, root)
	res, err := Sync(ctx, client, root, Options{DryRun: true})
	require.NoError(t, err)
	assert.Equal(t, Created, res.Action)
	assert.Empty(t, h.took(), "a dry run of a first sync asks nothing")

	id := syncIn(t, client, root).CityID
	put(t, root, "b.go", "package a\n")
	build(t, root)
	h.busy = 99
	_, err = Sync(ctx, client, root, Options{})
	require.ErrorIs(t, err, ErrConflict, "it does not try for ever")

	h.busy, h.status = 0, http.StatusForbidden
	_, err = Sync(ctx, client, root, Options{})
	require.ErrorIs(t, err, ErrForbidden)
	assert.Len(t, h.docs, 1, "a city that is not yours is not copied into a new one")

	h.status, c.CityID = 0, "cty_"+strings.Repeat("f", 24)
	require.NoError(t, citybuild.Write(root, c))
	_, err = Sync(ctx, client, root, Options{})
	require.ErrorIs(t, err, ErrNotFound)
	assert.NotContains(t, err.Error(), id)
}

func TestAFileTwoMachinesFoundApartIsOneLot(t *testing.T) {
	h, client := newHub(t)
	mine := t.TempDir()
	put(t, mine, "a.go", "package a\n")
	build(t, mine)
	id := syncIn(t, client, mine).CityID
	theirs := clone(t, mine)
	syncIn(t, client, theirs)

	// Each first sees new.go with other contents, so gives it another id.
	put(t, theirs, "new.go", "package a // theirs\n")
	build(t, theirs)
	put(t, mine, "new.go", "package a\n\nfunc Mine() {}\n")
	build(t, mine)
	syncIn(t, client, theirs)
	syncIn(t, client, mine)
	count := func() int {
		n := 0
		for _, b := range h.docs[id].Buildings {
			if deref(b.Path) == "new.go" {
				n++
			}
		}
		return n
	}
	require.Equal(t, 1, count())

	// And it stays one as both go on working.
	for _, root := range []string{theirs, mine, theirs, mine} {
		put(t, root, "a.go", "package a\n// "+root+"\n")
		build(t, root)
		syncIn(t, client, root)
		require.Equal(t, 1, count())
	}
	assert.Equal(t, UpToDate, syncIn(t, client, mine).Action)
	assert.Equal(t, h.docs[id].Buildings[keyAt(h.docs[id], "new.go")].Pos, lots(t, mine)["new.go"])
	assert.Equal(t, lots(t, mine)["new.go"], lots(t, theirs)["new.go"])

	// Taking their change must not lead to sending the old value back.
	put(t, theirs, "a.go", "package a\n// theirs again\n// and again\n")
	build(t, theirs)
	syncIn(t, client, theirs)
	assert.Equal(t, Pulled, syncIn(t, client, mine).Action)
	version := h.version[id]
	assert.Equal(t, UpToDate, syncIn(t, client, mine).Action)
	assert.Equal(t, version, h.version[id])
}

func TestTheLayoutsBookkeepingIsNotAChange(t *testing.T) {
	// Every layout run redoes a district's bounds and spare lots its own way.
	h, client := newHub(t)
	refresh := func(root string) Action {
		t.Helper()
		res, err := Sync(context.Background(), client, root, Options{Refresh: true})
		require.NoError(t, err)
		return res.Action
	}
	mine := t.TempDir()
	put(t, mine, "a.go", "package a\n")
	put(t, mine, "b.go", "package a\n")
	build(t, mine)
	require.Equal(t, Created, refresh(mine))
	c, err := citybuild.Load(mine)
	require.NoError(t, err)
	id := c.CityID
	theirs := t.TempDir()
	for _, name := range []string{"a.go", "b.go", ".agentcity/city.json"} {
		content, err := os.ReadFile(filepath.Join(mine, name))
		require.NoError(t, err)
		put(t, theirs, name, string(content))
	}
	refresh(theirs)

	// A file grows there while one is added here, on ground the grown one takes.
	put(t, theirs, "a.go", "package a\n\nfunc add(a, b int) int {\n\treturn a + b\n}\n")
	refresh(theirs)
	put(t, mine, "pay.go", "package a\n\nfunc pay() {\n}\n")
	require.Equal(t, Merged, refresh(mine))

	version := h.version[id]
	for range 3 {
		assert.Equal(t, UpToDate, refresh(mine))
	}
	assert.Equal(t, Pulled, refresh(theirs))
	assert.Equal(t, UpToDate, refresh(theirs))
	assert.Equal(t, version, h.version[id], "nothing was sent")
	// Auto sync watches city.json, so a sync and a rebuild must not take turns
	// rewriting it.
	for _, root := range []string{mine, theirs} {
		read := func() string {
			raw, err := os.ReadFile(filepath.Join(root, ".agentcity", "city.json"))
			require.NoError(t, err)
			return string(raw)
		}
		refresh(root)
		before := read()
		build(t, root)
		assert.Equal(t, before, read(), "a rebuild changed what the sync wrote")
		refresh(root)
		assert.Equal(t, before, read())
	}

	shared := h.docs[id]
	for key, b := range shared.Buildings {
		for _, d := range shared.Districts {
			if d.ID != b.DistrictID {
				continue
			}
			inside := b.Pos.X >= d.Bounds.X && b.Pos.X+float64(b.Footprint.W) <= d.Bounds.X+d.Bounds.W &&
				b.Pos.Z >= d.Bounds.Z && b.Pos.Z+float64(b.Footprint.D) <= d.Bounds.Z+d.Bounds.D
			assert.True(t, inside, "%s at %v is outside %v", key, b.Pos, d.Bounds)
		}
	}
}
