package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/logging"
)

const (
	maxCityFileBytes    = 64 << 20
	defaultMaxDepth     = 5
	defaultDirsPerPause = 200
	defaultPause        = 50 * time.Millisecond
)

var (
	defaultRootNames = []string{"code", "projects", "dev", "src", "workspace"}
	// personalFolders are skipped directly under the home folder.
	personalFolders = []string{
		"AppData", "Desktop", "Documents", "Downloads", "Library",
		"Movies", "Music", "Pictures", "Videos",
	}
	// heavyFolders are skipped at any depth.
	heavyFolders = []string{"node_modules", "vendor", "dist"}
)

// Found is a city seen by discovery.
type Found struct {
	Path   string
	CityID string
}

// DiscoveryOptions bounds a scan. Zero values take the defaults.
type DiscoveryOptions struct {
	Home         string
	Roots        []string // explicit roots are scanned even inside personal folders
	SkipPersonal []string // extra folder names to skip under Home
	MaxDepth     int
	DirsPerPause int
	Pause        time.Duration
	Sleep        func(context.Context, time.Duration) error
}

func (o DiscoveryOptions) withDefaults() DiscoveryOptions {
	if len(o.Roots) == 0 {
		for _, name := range defaultRootNames {
			o.Roots = append(o.Roots, filepath.Join(o.Home, name))
		}
	}
	o.SkipPersonal = append(slices.Clone(personalFolders), o.SkipPersonal...)
	if o.MaxDepth <= 0 {
		o.MaxDepth = defaultMaxDepth
	}
	if o.DirsPerPause <= 0 {
		o.DirsPerPause = defaultDirsPerPause
	}
	if o.Pause <= 0 {
		o.Pause = defaultPause
	}
	if o.Sleep == nil {
		o.Sleep = sleep
	}
	return o
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

type scan struct {
	log     *zap.Logger
	opts    DiscoveryOptions
	home    string
	visited int
	found   []Found
}

// Discover looks for .agentcity/city.json under the roots, pausing between
// batches of folders so that it stays in the background.
func Discover(ctx context.Context, opts DiscoveryOptions) ([]Found, error) {
	start := time.Now()
	if opts.Home == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("discover: resolve home dir: %w", err)
		}
		opts.Home = home
	}
	s := &scan{log: logging.FromContext(ctx), opts: opts.withDefaults()}
	home, err := canonicalPath(s.opts.Home)
	if err != nil {
		return nil, err
	}
	s.home = home
	for _, root := range s.opts.Roots {
		resolved, err := canonicalPath(root)
		if err != nil {
			return nil, err
		}
		if err := s.walk(ctx, resolved); err != nil {
			return nil, fmt.Errorf("discover %s: %w", resolved, err)
		}
	}
	logging.FromContext(ctx).Info("daemon.discovery_completed",
		zap.String("event", "daemon.discovery_completed"),
		zap.Int("cities_count", len(s.found)),
		zap.Int("folders_visited", s.visited),
		zap.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
	)
	return s.found, nil
}

func (s *scan) walk(ctx context.Context, root string) error {
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			// Unreadable folders are skipped, not fatal.
			return nil //nolint:nilerr
		}
		if path != root && s.skip(path, d.Name()) {
			return filepath.SkipDir
		}
		if err := s.throttle(ctx); err != nil {
			return err
		}
		if s.add(path) {
			return filepath.SkipDir
		}
		if depth(root, path) >= s.opts.MaxDepth {
			return filepath.SkipDir
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (s *scan) skip(path, name string) bool {
	if strings.HasPrefix(name, ".") || slices.Contains(heavyFolders, name) {
		return true
	}
	return samePath(filepath.Dir(path), s.home) &&
		slices.ContainsFunc(s.opts.SkipPersonal, func(p string) bool { return strings.EqualFold(p, name) })
}

func (s *scan) throttle(ctx context.Context) error {
	s.visited++
	if s.visited%s.opts.DirsPerPause != 0 {
		return ctx.Err()
	}
	return s.opts.Sleep(ctx, s.opts.Pause)
}

// readCityFile reads a city.json that a scanned folder offers. It refuses
// pipes, devices and huge files, which could stall or exhaust the daemon.
func readCityFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat city.json: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("city.json is not a regular file")
	}
	f, err := os.Open(path) // #nosec G304 -- a city.json under a scan root
	if err != nil {
		return nil, fmt.Errorf("open city.json: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxCityFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read city.json: %w", err)
	}
	if len(data) > maxCityFileBytes {
		return nil, errors.New("city.json is too large")
	}
	return data, nil
}

// add records path when it holds a readable city.
func (s *scan) add(path string) bool {
	data, err := readCityFile(cityFile(path))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	var doc *city.City
	if err == nil {
		doc, err = city.ParseCityJSON(data)
	}
	if err != nil {
		s.log.Warn("daemon.city_skipped",
			zap.String("event", "daemon.city_skipped"),
			zap.String("path", path), zap.Error(err))
		return false
	}
	if !slices.ContainsFunc(s.found, func(f Found) bool { return samePath(f.Path, path) }) {
		s.found = append(s.found, Found{Path: path, CityID: doc.CityID})
	}
	return true
}

func depth(root, path string) int {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." {
		return 0
	}
	return strings.Count(filepath.ToSlash(rel), "/") + 1
}
