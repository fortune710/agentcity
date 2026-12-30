package layout

import "hash/fnv"

// StyleSeed returns fnv1a64(building.id) for deterministic facade selection.
func StyleSeed(buildingID string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(buildingID))
	return h.Sum64()
}
