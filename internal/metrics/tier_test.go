package metrics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveTierHysteresis(t *testing.T) {
	assert.Equal(t, TierHouse, ResolveTier(149, TierHouse))
	assert.Equal(t, TierHouse, ResolveTier(164, TierHouse))
	assert.Equal(t, TierMidrise, ResolveTier(165, TierHouse))
	assert.Equal(t, TierMidrise, ResolveTier(136, TierMidrise))
	assert.Equal(t, TierHouse, ResolveTier(135, TierMidrise))

	assert.Equal(t, TierMidrise, ResolveTier(539, TierMidrise))
	assert.Equal(t, TierTower, ResolveTier(540, TierMidrise))
	assert.Equal(t, TierTower, ResolveTier(461, TierTower))
	assert.Equal(t, TierMidrise, ResolveTier(460, TierTower))

	assert.Equal(t, TierTower, ResolveTier(1500, TierTower))
	assert.True(t, IsSupertall(1500))
	assert.False(t, IsSupertall(1499))
}
