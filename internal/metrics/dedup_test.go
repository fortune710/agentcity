package metrics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExactDuplicates(t *testing.T) {
	files := []FileInput{
		{Path: "a.go", Hash: "h1", LOC: 10},
		{Path: "b.go", Hash: "h1", LOC: 10},
		{Path: "c.go", Hash: "h2", LOC: 5},
	}
	res := Dedup(files)
	assert.Equal(t, 15, res.TotalLOC) // first of h1 + h2
	assert.Equal(t, []string{"b.go"}, res.DuplicatePaths)
}
