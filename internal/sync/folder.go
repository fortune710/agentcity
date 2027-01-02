package citysync

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/gitutil"
	"github.com/fortune710/agentcity/internal/metrics"
	"github.com/fortune710/agentcity/internal/pathutil"
	"github.com/fortune710/agentcity/internal/scanner"
)

// maxFileBytes bounds how much of one file is read to count it.
const maxFileBytes = 64 << 20

// Folder is a city on this machine and what of it a sync shares.
type Folder struct {
	Doc  Document
	City *city.City // as stored in city.json
	Keys []string   // Keys[i] names City.Buildings[i] in Doc, or is "" when it is not shared
	from source
}

// source is what reading the folder's files found.
type source struct {
	isRepo       bool
	repo, commit *string
	counts       map[string]Metrics
}

// ReadFolder describes the city in root. In a git repository, or a folder of
// one, only committed files are shared, counted as committed; elsewhere, the
// files a scan finds.
func ReadFolder(root string) (*Folder, error) {
	stored, err := citybuild.Load(root)
	if err != nil {
		return nil, err
	}
	return readFolder(root, stored)
}

// readFolder describes stored, the city of root.
func readFolder(root string, stored *city.City) (*Folder, error) {
	var err error
	wanted := map[string]bool{}
	for _, b := range stored.Buildings {
		if b.Path != nil {
			wanted[*b.Path] = true
		}
	}
	from := source{isRepo: gitutil.IsRepo(root) || gitutil.Enclosing(root)}
	if from.isRepo {
		var head string
		if head, from.counts, err = committed(root, wanted); err != nil {
			return nil, err
		}
		from.commit, from.repo = &head, NormalizeRemote(gitutil.RemoteURL(root))
	} else if from.counts, err = scanned(root, wanted); err != nil {
		return nil, err
	}
	return from.describe(root, stored)
}

// describe is what a sync shares of stored, given what the files of root hold.
func (from source) describe(root string, stored *city.City) (*Folder, error) {
	var err error
	shared := *stored
	if shared.Overrides, err = city.LoadAndMergeOverrides(root, stored.Overrides); err != nil {
		return nil, err
	}
	counts := from.counts
	used := map[string]bool{}
	for _, b := range stored.Buildings {
		if b.Path != nil && counts[*b.Path].Language != "" {
			used[b.DistrictID] = true
		}
	}
	var at []int // where each shared lot is in city.json
	shared.Buildings = nil
	for i, b := range stored.Buildings {
		// An empty lot in a folder with nothing committed could name what is private.
		include := b.Path != nil && counts[*b.Path].Language != "" || b.Path == nil && (!from.isRepo || used[b.DistrictID])
		if !include {
			continue
		}
		used[b.DistrictID] = true
		if from.isRepo {
			b.PreviousPath = "" // it may name a file that was never committed
		}
		at, shared.Buildings = append(at, i), append(shared.Buildings, b)
	}
	shared.Districts = slices.DeleteFunc(slices.Clone(stored.Districts), func(d city.District) bool {
		return !used[d.ID]
	})
	folder := &Folder{
		Doc: NewDocument(&shared, counts), City: stored, Keys: make([]string, len(stored.Buildings)), from: from,
	}
	folder.Doc.Repo, folder.Doc.CommitSHA = from.repo, from.commit
	for n, key := range lotKeys(shared.Buildings) {
		folder.Keys[at[n]] = key
	}
	return folder, nil
}

// committed counts the wanted files as they are in the checked out commit.
func committed(root string, wanted map[string]bool) (string, map[string]Metrics, error) {
	if !gitutil.GitAvailable() {
		return "", nil, errors.New("git is needed to sync a git repository")
	}
	head, err := gitutil.Head(root)
	if err != nil {
		return "", nil, err
	}
	if head == "" {
		return "", nil, errors.New("nothing is committed yet: commit before syncing")
	}
	counts := map[string]Metrics{}
	err = gitutil.ReadCommitted(root, head, wanted, maxFileBytes, func(path string, content []byte) {
		counts[path] = measure(path, content)
	})
	return head, counts, err
}

// scanned counts the wanted files among those a scan of root finds, so that
// city.json cannot name a file outside the folder.
func scanned(root string, wanted map[string]bool) (map[string]Metrics, error) {
	files, err := scanner.Scan(root)
	if err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}
	counts := map[string]Metrics{}
	for _, f := range files {
		if !wanted[filepath.ToSlash(f.RelPath)] {
			continue
		}
		content, err := pathutil.ReadRegular(f.AbsPath, maxFileBytes)
		if err != nil {
			continue // gone, changed or too large since the scan: not shared
		}
		counts[filepath.ToSlash(f.RelPath)] = measure(f.RelPath, content)
	}
	return counts, nil
}

func measure(path string, content []byte) Metrics {
	loc := metrics.CountLOC(path, content)
	return Metrics{
		LOC: loc, Bytes: int64(len(content)),
		Language: metrics.DetectLanguage(path), Tier: string(metrics.ResolveTier(loc, "")),
	}
}
