//go:build !unix

package watcher

// fileInode is unavailable on non-unix platforms; move pairing falls back to content hash.
func fileInode(path string) uint64 {
	_ = path
	return 0
}
