package metrics

// Tier is the architectural silhouette for a building.
type Tier string

// Architectural tier constants.
const (
	TierHouse   Tier = "house"
	TierMidrise Tier = "midrise"
	TierTower   Tier = "tower"
)

// ResolveTier applies absolute LOC thresholds with hysteresis.
func ResolveTier(loc int, prev Tier) Tier {
	if prev == "" {
		prev = initialTier(loc)
	}
	switch prev {
	case TierHouse:
		if loc >= 165 {
			return TierMidrise
		}
		return TierHouse
	case TierMidrise:
		if loc >= 540 {
			return TierTower
		}
		if loc <= 135 {
			return TierHouse
		}
		return TierMidrise
	case TierTower:
		if loc <= 460 {
			return TierMidrise
		}
		return TierTower
	default:
		return initialTier(loc)
	}
}

func initialTier(loc int) Tier {
	switch {
	case loc >= 500:
		return TierTower
	case loc >= 150:
		return TierMidrise
	default:
		return TierHouse
	}
}

// IsSupertall reports crown detailing eligibility.
func IsSupertall(loc int) bool {
	return loc >= 1500
}
