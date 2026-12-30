package metrics

// FileInput is a hashed file with LOC for dedup.
type FileInput struct {
	Path string
	Hash string
	LOC  int
}

// DedupResult excludes exact duplicates from total LOC.
type DedupResult struct {
	TotalLOC       int
	DuplicatePaths []string
}

// Dedup keeps the first file per content hash and flags later duplicates.
func Dedup(files []FileInput) DedupResult {
	seen := map[string]string{}
	res := DedupResult{}
	for _, f := range files {
		if prev, ok := seen[f.Hash]; ok {
			res.DuplicatePaths = append(res.DuplicatePaths, f.Path)
			_ = prev
			continue
		}
		seen[f.Hash] = f.Path
		res.TotalLOC += f.LOC
	}
	return res
}

// FileMetrics is the computed metric bundle for one file.
type FileMetrics struct {
	LOC       int
	Language  string
	Tier      Tier
	Footprint Footprint
	Hash      string
}
