package layout

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStyleHashStable(t *testing.T) {
	a := StyleSeed("b_7f3a9c")
	b := StyleSeed("b_7f3a9c")
	assert.Equal(t, a, b)
	assert.NotEqual(t, StyleSeed("b_aaaaaa"), a)
}
