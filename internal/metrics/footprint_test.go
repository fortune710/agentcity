package metrics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFootprintClamp(t *testing.T) {
	assert.Equal(t, Footprint{W: 1, D: 1}, FootprintFromFuncs(0))
	assert.Equal(t, Footprint{W: 1, D: 1}, FootprintFromFuncs(1))
	assert.Equal(t, Footprint{W: 3, D: 3}, FootprintFromFuncs(9))
	assert.Equal(t, Footprint{W: 6, D: 6}, FootprintFromFuncs(1000))
}
