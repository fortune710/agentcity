// Package daemon keeps every city on this machine tracked by one background process.
package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Source records how a city entered the registry.
type Source string

// Registry sources. Init and up are explicit requests by the user.
const (
	SourceInit      Source = "init"
	SourceUp        Source = "up"
	SourceDiscovery Source = "discovery"
)

const (
	registryFile    = "registry.json"
	registryVersion = 1
	cityIDPrefix    = "cty_"
)

// City is one tracked folder.
type City struct {
	Path    string    `json:"path"`
	CityID  string    `json:"cityId,omitempty"`
	Source  Source    `json:"source"`
	AddedAt time.Time `json:"addedAt"`
}

type registryDoc struct {
	Version   int      `json:"version"`
	Cities    []City   `json:"cities"`
	Untracked []string `json:"untracked,omitempty"`
}

// Registry is the per-user list of tracked cities. It is safe to use from
// several processes: every change re-reads the file under a lock.
type Registry struct {
	dir string
	now func() time.Time
}

// DefaultDir is $AGENTCITY_HOME, else ~/.agentcity, else the OS config dir.
func DefaultDir() (string, error) {
	if dir := os.Getenv("AGENTCITY_HOME"); dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", fmt.Errorf("resolve AGENTCITY_HOME: %w", err)
		}
		return abs, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".agentcity"), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve agentcity dir: %w", err)
	}
	return filepath.Join(base, "agentcity"), nil
}

// Open returns the registry stored in dir. Nothing is read or created yet.
func Open(dir string) *Registry { return &Registry{dir: dir, now: time.Now} }

// Path is the registry file.
func (r *Registry) Path() string { return filepath.Join(r.dir, registryFile) }

// List returns the tracked cities.
func (r *Registry) List() ([]City, error) {
	doc, err := r.read()
	if err != nil {
		return nil, err
	}
	return doc.Cities, nil
}

// Register tracks cityPath and reports whether it was newly added. Discovery
// never revives a folder the user untracked; init and up do.
func (r *Registry) Register(cityPath, cityID string, source Source) (bool, error) {
	path, err := canonicalPath(cityPath)
	if err != nil {
		return false, err
	}
	added := false
	err = r.update(func(doc *registryDoc) bool {
		blocked := slices.IndexFunc(doc.Untracked, func(p string) bool { return samePath(p, path) })
		if blocked >= 0 {
			if source == SourceDiscovery {
				return false
			}
			doc.Untracked = slices.Delete(doc.Untracked, blocked, blocked+1)
		}
		for i := range doc.Cities {
			if !samePath(doc.Cities[i].Path, path) {
				continue
			}
			return refresh(&doc.Cities[i], cityID, source) || blocked >= 0
		}
		doc.Cities = append(doc.Cities, City{Path: path, CityID: cityID, Source: source, AddedAt: r.now().UTC()})
		added = true
		return true
	})
	return added, err
}

// refresh applies what a repeat registration knows and reports a change.
func refresh(c *City, cityID string, source Source) bool {
	changed := false
	if cityID != "" && c.CityID != cityID {
		c.CityID, changed = cityID, true
	}
	if c.Source == SourceDiscovery && source != SourceDiscovery {
		c.Source, changed = source, true
	}
	return changed
}

// Untrack removes a city by folder or cityId and remembers the folder so that
// discovery does not add it again.
func (r *Registry) Untrack(pathOrID string) ([]City, error) {
	// A folder can be named like an id.
	info, statErr := os.Stat(pathOrID)
	byID := strings.HasPrefix(pathOrID, cityIDPrefix) && (statErr != nil || !info.IsDir())
	path := ""
	if !byID {
		var err error
		if path, err = canonicalPath(pathOrID); err != nil {
			return nil, err
		}
	}
	var removed []City
	err := r.update(func(doc *registryDoc) bool {
		doc.Cities = slices.DeleteFunc(doc.Cities, func(c City) bool {
			match := (byID && c.CityID == pathOrID) || (!byID && samePath(c.Path, path))
			if match {
				removed = append(removed, c)
			}
			return match
		})
		block := make([]string, 0, len(removed)+1)
		for _, c := range removed {
			block = append(block, c.Path)
		}
		if !byID && len(block) == 0 {
			block = append(block, path)
		}
		for _, p := range block {
			if !slices.ContainsFunc(doc.Untracked, func(u string) bool { return samePath(u, p) }) {
				doc.Untracked = append(doc.Untracked, p)
			}
		}
		return len(block) > 0
	})
	if err == nil && byID && len(removed) == 0 {
		return nil, fmt.Errorf("no tracked city has id %s", pathOrID)
	}
	return removed, err
}

// PruneMissing forgets discovered cities whose city.json is gone, which
// discovery finds again if it returns. Cities the user added are kept.
func (r *Registry) PruneMissing() ([]City, error) {
	var removed []City
	err := r.update(func(doc *registryDoc) bool {
		doc.Cities = slices.DeleteFunc(doc.Cities, func(c City) bool {
			_, err := os.Stat(cityFile(c.Path))
			gone := c.Source == SourceDiscovery && errors.Is(err, fs.ErrNotExist)
			if gone {
				removed = append(removed, c)
			}
			return gone
		})
		return len(removed) > 0
	})
	return removed, err
}

// Watch signals when the registry file changes, whichever process wrote it.
// Polling backs up filesystem events. The channel closes when ctx ends.
func (r *Registry) Watch(ctx context.Context, poll time.Duration) (<-chan struct{}, error) {
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return nil, fmt.Errorf("create agentcity dir: %w", err)
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("watch registry: %w", err)
	}
	if err := watcher.Add(r.dir); err != nil {
		_ = watcher.Close()
		return nil, fmt.Errorf("watch registry: %w", err)
	}
	out := make(chan struct{}, 1)
	last := r.stamp()
	go func() {
		defer close(out)
		defer func() { _ = watcher.Close() }()
		ticker := time.NewTicker(poll)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-watcher.Events:
			case <-watcher.Errors:
			case <-ticker.C:
			}
			if now := r.stamp(); now != last {
				last = now
				select {
				case out <- struct{}{}:
				default:
				}
			}
		}
	}()
	return out, nil
}

func (r *Registry) stamp() string {
	info, err := os.Stat(r.Path())
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d/%d", info.ModTime().UnixNano(), info.Size())
}

func (r *Registry) read() (registryDoc, error) {
	doc := registryDoc{Version: registryVersion}
	data, err := os.ReadFile(r.Path())
	// Windows can refuse a read while another process replaces the file.
	for attempt := 0; err != nil && !errors.Is(err, fs.ErrNotExist) && runtime.GOOS == "windows" && attempt < 50; attempt++ {
		time.Sleep(10 * time.Millisecond)
		data, err = os.ReadFile(r.Path())
	}
	if errors.Is(err, fs.ErrNotExist) {
		return doc, nil
	}
	if err != nil {
		return doc, fmt.Errorf("read registry: %w", err)
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, fmt.Errorf("parse %s: %w", r.Path(), err)
	}
	return doc, nil
}

// update applies change under the cross-process lock and writes the result
// atomically when change reports one.
func (r *Registry) update(change func(*registryDoc) bool) error {
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return fmt.Errorf("create agentcity dir: %w", err)
	}
	unlock, err := lockFile(filepath.Join(r.dir, registryFile+".lock"), true)
	if err != nil {
		return fmt.Errorf("lock registry: %w", err)
	}
	defer unlock()
	doc, err := r.read()
	if err != nil {
		return err
	}
	if doc.Version > registryVersion {
		return fmt.Errorf("%s was written by a newer agentcity (version %d); update this one", r.Path(), doc.Version)
	}
	if !change(&doc) {
		return nil
	}
	doc.Version = registryVersion
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode registry: %w", err)
	}
	return writeFileAtomic(r.Path(), append(data, '\n'), 0o600)
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync() // or a power cut can leave an empty file behind
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), mode)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	// Windows refuses the rename while another process has the target open.
	for attempt := 0; ; attempt++ {
		err = os.Rename(tmp.Name(), path)
		if err == nil || attempt >= 50 || runtime.GOOS != "windows" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// canonicalPath is the absolute path with symlinks resolved, as far as the
// path still exists, so that a deleted folder keeps the name it was stored by.
func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", path, err)
	}
	return resolveExisting(abs), nil
}

func resolveExisting(abs string) string {
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	parent := filepath.Dir(abs)
	if parent == abs {
		return abs
	}
	return filepath.Join(resolveExisting(parent), filepath.Base(abs))
}

// foldCase is set where the default filesystem ignores letter case.
var foldCase = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// samePath reports whether two resolved paths name one folder. Spellings that
// differ only in case are checked on disk, because a volume can be
// case-sensitive; when either is gone they count as the same.
func samePath(a, b string) bool {
	if a == b {
		return true
	}
	if !foldCase || !strings.EqualFold(a, b) {
		return false
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA != nil || errB != nil || os.SameFile(infoA, infoB)
}

func cityFile(root string) string { return filepath.Join(root, ".agentcity", "city.json") }
