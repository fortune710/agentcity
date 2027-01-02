package scanner

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/gitutil"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/pathutil"
)

// File is a discovered code/text file.
type File struct {
	RelPath string
	AbsPath string
	Hash    string
}

// Scan discovers code/text files under root (git-enhanced when available).
func Scan(root string) ([]File, error) {
	start := time.Now()
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("abs: %w", err)
	}
	ignorer, err := NewIgnoreMatcher(abs)
	if err != nil {
		return nil, err
	}

	var candidates []string
	if gitutil.IsRepo(abs) && gitutil.GitAvailable() {
		listed, err := gitutil.LSFiles(abs)
		if err == nil {
			candidates = underFolders(abs, listed)
		}
	}
	if candidates == nil {
		candidates, err = walkFS(abs, ignorer)
		if err != nil {
			return nil, err
		}
	}

	filtered := make([]string, 0, len(candidates))
	for _, rel := range candidates {
		rel = filepath.ToSlash(rel)
		if ignorer.Match(rel) || IsSkippedByExtension(rel) {
			continue
		}
		absPath := filepath.Join(abs, filepath.FromSlash(rel))
		info, err := os.Lstat(absPath)
		if err != nil {
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if IsBinaryFile(absPath) {
			continue
		}
		filtered = append(filtered, rel)
	}
	sort.Strings(filtered)

	files, err := hashParallel(abs, filtered)
	if err != nil {
		return nil, err
	}
	logging.L().Info("scanner.completed",
		zap.String("event", "scanner.completed"),
		zap.Int("file_count", len(files)),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return files, nil
}

// underFolders drops listed files whose folder is no longer inside root. Git's
// index still names a file after a folder above it has become a link elsewhere.
// walkFS needs no such check: it never goes through a link.
func underFolders(root string, rels []string) []string {
	real := pathutil.Resolve(root)
	inside := map[string]bool{}
	kept := rels[:0]
	for _, rel := range rels {
		dir := filepath.Dir(filepath.Join(root, filepath.FromSlash(rel)))
		ok, seen := inside[dir]
		if !seen {
			_, ok = pathutil.Within(real, pathutil.Resolve(dir))
			inside[dir] = ok
		}
		if ok {
			kept = append(kept, rel)
		}
	}
	return kept
}

func walkFS(root string, ignorer *IgnoreMatcher) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if ignorer.MatchPath(rel, true) {
				return filepath.SkipDir
			}
			// Avoid symlink loops
			if d.Type()&fs.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if ignorer.MatchPath(rel, false) || IsSkippedByExtension(rel) {
			return nil
		}
		out = append(out, rel)
		return nil
	})
	return out, err
}

func hashParallel(root string, rels []string) ([]File, error) {
	type result struct {
		idx  int
		file File
		err  error
	}
	workers := runtime.NumCPU()
	if workers < 2 {
		workers = 2
	}
	if workers > len(rels) && len(rels) > 0 {
		workers = len(rels)
	}
	jobs := make(chan int, len(rels))
	results := make(chan result, len(rels))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				rel := rels[i]
				abs := filepath.Join(root, filepath.FromSlash(rel))
				h, err := HashFile(abs)
				if err != nil {
					results <- result{idx: i, err: err}
					continue
				}
				results <- result{idx: i, file: File{RelPath: rel, AbsPath: abs, Hash: h}}
			}
		}()
	}
	for i := range rels {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	close(results)

	files := make([]File, len(rels))
	for r := range results {
		if r.err != nil {
			return nil, r.err
		}
		files[r.idx] = r.file
	}
	return files, nil
}
