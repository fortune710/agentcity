package metrics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInitialTierAndEstimate(t *testing.T) {
	assert.Equal(t, TierHouse, ResolveTier(10, ""))
	assert.Equal(t, TierMidrise, ResolveTier(200, ""))
	assert.Equal(t, TierTower, ResolveTier(600, ""))
	assert.Equal(t, TierHouse, ResolveTier(1, Tier("nope")))

	n := EstimateFuncCount([]byte("func A() {}\nfunc B() {}\ndef c():\n"))
	assert.GreaterOrEqual(t, n, 2)
	fp := FootprintFromFuncs(n)
	assert.GreaterOrEqual(t, fp.W, 1)
	assert.LessOrEqual(t, fp.W, 6)
}

func TestCountLOCYAMLJSON(t *testing.T) {
	assert.Equal(t, 1, CountLOC("a.yaml", []byte("# c\nkey: 1\n")))
	assert.Equal(t, 2, CountLOC("a.json", []byte("{\n}\n")))
}

