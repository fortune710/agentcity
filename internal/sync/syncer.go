package citysync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/pathutil"
)

// Action is what a sync did, or would do.
type Action string

// What a sync can end in.
const (
	Created  Action = "created"    // the city was new to the server
	UpToDate Action = "up_to_date" // neither side had anything for the other
	Patched  Action = "patched"    // this machine's changes were sent
	Pulled   Action = "pulled"     // the server's changes were taken
	Merged   Action = "merged"     // both had changed
)

// Result says what a sync did.
type Result struct {
	CityID    string
	Action    Action
	Version   int64
	Lots      int // lots that are shared
	Changes   int // operations sent
	Uploaded  int // bytes sent, compressed
	Conflicts int
}

const (
	mergeAttempts = 4
	maxStateBytes = 64 << 20
	stateName     = "sync.json"
)

// state is what this machine remembers of its last sync. It is not committed.
type state struct {
	Server  string   `json:"server"`
	CityID  string   `json:"cityId"`
	Version int64    `json:"version"`
	Base    Document `json:"base"` // the server's city at Version
	Seen    Document `json:"seen"` // this folder's city when it was read
}

// Options changes what a sync does.
type Options struct {
	DryRun  bool // say what would happen: write and send nothing
	Refresh bool // lay the city out from its files first
	// StateDir keeps what must not live in the folder: the lock that lets one
	// sync of it run at a time, and the record that Synced reads. Without it
	// there is neither.
	StateDir string
}

// run is one sync of one folder.
type run struct {
	client *Client
	root   string
	state  string // Options.StateDir
	dry    bool
	folder *Folder
	local  Document // the server's city with this folder's changes
	result Result
	start  time.Time
}

// Sync brings the city in root and the server up to date with each other.
func Sync(ctx context.Context, client *Client, root string, options Options) (Result, error) {
	// Two first syncs at once would each make a city.
	if !options.DryRun && options.StateDir != "" {
		unlock, err := lockFolder(ctx, options.StateDir, root)
		if err != nil {
			return Result{}, err
		}
		defer unlock()
	}
	c, err := prepare(root, options)
	if err != nil {
		return Result{}, err
	}
	folder, err := readFolder(root, c)
	if err != nil {
		return Result{}, err
	}
	r := &run{client: client, root: root, state: options.StateDir, dry: options.DryRun, folder: folder, local: folder.Doc, start: time.Now()}
	cover(&r.local)
	r.result = Result{CityID: folder.City.CityID, Lots: len(folder.Doc.Buildings)}
	sent := client.Uploaded
	err = r.sync(ctx)
	r.result.Uploaded = client.Uploaded - sent
	return r.result, err
}

// prepare returns the city to share, brought up to date with its files when
// asked to.
func prepare(root string, options Options) (*city.City, error) {
	stored, err := citybuild.Load(root)
	if err != nil {
		return nil, err
	}
	// Before the files are counted, as it can change .gitignore.
	if !options.DryRun {
		if err := city.EnsureGitignore(root); err != nil {
			return nil, err
		}
	}
	if !options.Refresh {
		return stored, nil
	}
	built, _, _, err := citybuild.Rebuild(root, stored)
	if err != nil {
		return nil, fmt.Errorf("lay out the city: %w", err)
	}
	if options.DryRun {
		return built, nil
	}
	return built, citybuild.Write(root, built)
}

func (r *run) sync(ctx context.Context) error {
	id := r.folder.City.CityID
	// city.json is committed, so a checkout can take the id back out of it.
	recalled := id == ""
	if recalled {
		if id = r.recall(); id == "" {
			return r.create(ctx)
		}
		r.result.CityID = id
	}
	head, err := r.client.Head(ctx, id)
	if recalled && errors.Is(err, ErrNotFound) { // gone, so there is nothing to duplicate
		r.result.CityID = ""
		return r.create(ctx)
	}
	if err != nil {
		return err
	}
	last, known := r.load()
	if known {
		r.local = changedHere(last.Base, sameFiles(last.Seen, last.Base), sameFiles(r.folder.Doc, last.Base))
	}
	if known && head.Version == last.Version {
		ops, err := Diff(last.Base, r.local)
		if err != nil {
			return err
		}
		if len(ops) == 0 { // city.json may still need the shared positions
			return r.finish(r.local, head.Version, UpToDate)
		}
	}
	if head.LayoutHash == r.local.LayoutHash() && head.MetricsHash == r.local.MetricsHash() &&
		deref(head.CommitSHA) == deref(r.local.CommitSHA) {
		return r.finish(r.local, head.Version, UpToDate)
	}
	var base Document // without notes of an earlier sync, nothing is shared history
	if known {
		base = last.Base
		ops, err := Diff(base, r.local)
		if err != nil {
			return err
		}
		if len(ops) > 0 {
			if done, err := r.send(ctx, last.Version, r.local, ops, Patched); done || err != nil {
				return err
			}
		}
	}
	return r.merge(ctx, base)
}

// merge pulls the server's city, combines it with this one and sends the
// result, starting again if the city moves on meanwhile.
func (r *run) merge(ctx context.Context, base Document) error {
	for range mergeAttempts {
		remote, err := r.client.Get(ctx, r.result.CityID)
		if err != nil {
			return err
		}
		merged := Merge(base, r.local, remote.Document)
		cover(&merged)
		ops, err := Diff(remote.Document, merged)
		if err != nil {
			return err
		}
		if len(ops) == 0 {
			return r.finish(merged, remote.Version, Pulled)
		}
		if done, err := r.send(ctx, remote.Version, merged, ops, Merged); done || err != nil {
			return err
		}
	}
	return fmt.Errorf("%w: it keeps changing, so try again", ErrConflict)
}

// send patches the city from version to next. It reports false when the city is
// no longer at version.
func (r *run) send(ctx context.Context, version int64, next Document, ops []Op, action Action) (bool, error) {
	r.result.Changes = len(ops)
	if r.dry {
		r.result.Action, r.result.Version = action, version
		return true, nil
	}
	st, err := r.client.Patch(ctx, r.result.CityID, version, ops)
	if errors.Is(err, ErrConflict) {
		r.result.Conflicts++
		r.log(ctx, "sync.conflict_409", version)
		return false, nil
	}
	if err != nil {
		return false, err
	}
	event := "sync.patch_applied"
	if r.result.Conflicts > 0 {
		event = "sync.conflict_merged"
	}
	r.log(ctx, event, version)
	return true, r.finish(next, st.Version, action)
}

func (r *run) create(ctx context.Context) error {
	r.result.Action = Created
	if r.dry {
		return nil
	}
	st, err := r.client.Create(ctx, r.local)
	if err != nil {
		return err
	}
	r.result.CityID = st.CityID
	r.log(ctx, "sync.initial_completed", 0)
	return r.finish(r.local, st.Version, Created)
}

// finish records the city both sides now agree on: positions and overrides go
// into city.json, and the rest into this machine's notes.
func (r *run) finish(shared Document, version int64, action Action) error {
	r.result.Action, r.result.Version = action, version
	if r.dry {
		return nil
	}
	if err := r.writeCity(shared); err != nil {
		return err
	}
	seen, err := r.adopted(shared)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(state{
		Server: r.client.Host, CityID: r.result.CityID, Version: version, Base: shared, Seen: seen,
	})
	if err != nil {
		return fmt.Errorf("save sync notes: %w", err)
	}
	if err := pathutil.WriteFileAtomic(r.statePath(), raw, 0o600); err != nil {
		return fmt.Errorf("save sync notes: %w", err)
	}
	if r.state == "" {
		return nil
	}
	if err := saveRecord(r.state, r.root, record{Server: r.client.Host, CityID: r.result.CityID}); err != nil {
		return fmt.Errorf("record the sync: %w", err)
	}
	return nil
}

// writeCity puts the shared positions into city.json. It reads the file again,
// as `agentcity up` may have rewritten it while the server was asked.
func (r *run) writeCity(shared Document) error {
	current, err := citybuild.Load(r.root)
	if err != nil {
		return err
	}
	r.take(current, shared)
	return citybuild.Write(r.root, current)
}

// adopted is the folder as it was read, with what has now been taken into it.
// The next sync tells what changed here by comparing with this. Files added
// while the server was asked are left out, so that they count as new then.
func (r *run) adopted(shared Document) (Document, error) {
	was := *r.folder.City
	was.Buildings, was.Districts = slices.Clone(was.Buildings), slices.Clone(was.Districts)
	r.take(&was, shared)
	folder, err := r.folder.from.describe(r.root, &was)
	if err != nil {
		return Document{}, err
	}
	return folder.Doc, nil
}

// take moves into c what others have decided.
func (r *run) take(current *city.City, shared Document) {
	current.CityID = r.result.CityID
	identity := func(b city.Building) string { return b.ID + "\x00" + deref(b.Path) }
	keys := map[string]string{}
	for i, b := range r.folder.City.Buildings {
		if r.folder.Keys[i] != "" {
			keys[identity(b)] = r.folder.Keys[i]
		}
	}
	files := map[string]Building{}
	for _, b := range shared.Buildings {
		if b.Path != nil {
			files[*b.Path] = b
		}
	}
	used := map[string]bool{}
	for i, b := range current.Buildings {
		// A file is found by its path, as the server may know it by another id.
		m, ok := files[deref(b.Path)]
		if b.Path == nil {
			m, ok = shared.Buildings[keys[identity(b)]]
		}
		if ok && keys[identity(b)] != "" {
			current.Buildings[i].DistrictID, current.Buildings[i].Pos = m.DistrictID, m.Pos
			used[m.DistrictID] = true
		}
	}
	// Bounds and spare lots stay as this folder's layout has them, so that a
	// rebuild and a sync do not take turns rewriting them.
	for _, d := range current.Districts {
		delete(used, d.ID)
	}
	added := make([]string, 0, len(used)) // folders only the server had laid out
	for id := range used {
		added = append(added, id)
	}
	slices.Sort(added)
	for _, id := range added {
		if d, ok := shared.Districts[id]; ok {
			current.Districts = append(current.Districts, d)
		}
	}
	for i := range current.Districts {
		for _, b := range current.Buildings {
			if b.DistrictID == current.Districts[i].ID {
				current.Districts[i].Cover(b.Pos, b.Footprint)
			}
		}
	}
	if !reflect.DeepEqual(shared.Overrides, r.folder.Doc.Overrides) {
		current.Overrides = shared.Overrides
	}
}

// changedHere applies to the shared city what this folder changed since it was
// last synced. What it has not touched stays as others left it, so that pulling
// a change does not send the old value back the next time.
func changedHere(shared, was, now Document) Document {
	out := shared
	out.Name = pick(was.Name, now.Name, shared.Name)
	out.Repo = pick(was.Repo, now.Repo, shared.Repo)
	out.CommitSHA = pick(was.CommitSHA, now.CommitSHA, shared.CommitSHA)
	out.Grid = pick(was.Grid, now.Grid, shared.Grid)
	out.Overrides = mergeOverrides(was.Overrides, now.Overrides, shared.Overrides)
	out.Districts = overlay(shared.Districts, was.Districts, now.Districts,
		// Bounds and spare lots are the layout's bookkeeping, redone on each run.
		func(w, n city.District) bool { return w.ID == n.ID && w.Path == n.Path },
		func(n, _ city.District) city.District { return n })
	pinned := func(b Building) bool { return slices.Contains(now.Overrides.PinnedBuildings, b.ID) }
	out.Buildings = overlay(shared.Buildings, was.Buildings, now.Buildings,
		// Where an unpinned building stands is the server's to say.
		func(w, n Building) bool {
			if !pinned(n) {
				w.DistrictID, w.Pos = n.DistrictID, n.Pos
			}
			return reflect.DeepEqual(w, n)
		},
		func(n, theirs Building) Building {
			if !pinned(n) && deref(n.Path) == deref(theirs.Path) {
				n.DistrictID, n.Pos = theirs.DistrictID, theirs.Pos
			}
			return n
		})
	cover(&out)
	return out
}

// cover grows each district to hold the buildings in it.
func cover(d *Document) {
	d.Districts = maps.Clone(d.Districts)
	for _, key := range keysOf(d.Districts) {
		district := d.Districts[key]
		for _, lot := range keysOf(d.Buildings) {
			if b := d.Buildings[lot]; b.DistrictID == district.ID {
				district.Cover(b.Pos, b.Footprint)
			}
		}
		d.Districts[key] = district
	}
}

func overlay[V any](shared, was, now map[string]V, same func(w, n V) bool, replace func(n, theirs V) V) map[string]V {
	out := make(map[string]V, len(shared))
	maps.Copy(out, shared)
	for key, n := range now {
		if w, had := was[key]; had && same(w, n) {
			continue
		}
		if theirs, ok := shared[key]; ok {
			n = replace(n, theirs)
		}
		out[key] = n
	}
	for key := range was {
		if _, still := now[key]; !still {
			delete(out, key)
		}
	}
	return out
}

func (r *run) statePath() string { return filepath.Join(r.root, ".agentcity", stateName) }

// recall is the id of the city this folder was last synced to on this server.
func (r *run) recall() string {
	s, ok := r.notes()
	if !ok || s.Server != r.client.Host {
		return ""
	}
	return s.CityID
}

// load reads the notes of the last sync of this city with this server.
func (r *run) load() (state, bool) {
	s, ok := r.notes()
	return s, ok && s.Server == r.client.Host && s.CityID == r.result.CityID
}

func (r *run) notes() (state, bool) {
	raw, err := pathutil.ReadRegular(r.statePath(), maxStateBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return state{}, false
	}
	var s state
	if err == nil {
		err = json.Unmarshal(raw, &s)
	}
	if err != nil { // the server still has everything, so a merge makes up for it
		logging.L().Warn("sync.notes_unreadable", zap.String("event", "sync.notes_unreadable"), zap.Error(err))
		return state{}, false
	}
	return s, true
}

func (r *run) log(ctx context.Context, event string, baseVersion int64) {
	logging.FromContext(ctx).Info(event, zap.String("event", event), zap.String("city_id", r.result.CityID),
		zap.String("request_id", r.client.Header.Get("X-Request-Id")), zap.Int64("base_version", baseVersion),
		zap.Int("building_count", r.result.Lots), zap.Int64("duration_ms", time.Since(r.start).Milliseconds()))
}
