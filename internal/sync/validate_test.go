package citysync

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

func TestValidate(t *testing.T) {
	good := func() Document {
		d := aDocument(lot("b_1", "core/a.go", 1, 1), lot("b_2", "", 3, 3))
		d.Repo, d.CommitSHA = ptr("https://github.com/org/repo"), ptr(strings.Repeat("a1", 20))
		return d
	}
	require.NoError(t, good().Validate())
	require.NoError(t, aDocument().Validate())

	for name, spoil := range map[string]func(*Document){
		"no name":            func(d *Document) { d.Name = " " },
		"long name":          func(d *Document) { d.Name = strings.Repeat("n", 300) },
		"control characters": func(d *Document) { d.Name = "a\x1b[2J" },
		"credentials":        func(d *Document) { d.Repo = ptr("https://u:p@github.com/org/repo") },
		"local repo":         func(d *Document) { d.Repo = ptr("/home/me/repo") },
		"commit":             func(d *Document) { d.CommitSHA = ptr("HEAD") },
		"grid":               func(d *Document) { d.Grid.Unit = 0 },
		"building key":       func(d *Document) { d.Buildings["../x"] = d.Buildings["b_1"] },
		"key of another":     func(d *Document) { d.Buildings["b_9"] = d.Buildings["b_1"] },
		"district key":       func(d *Document) { d.Districts["core"] = d.Districts["dst_core"] },
		"lot status":         func(d *Document) { editLot(d, func(b *Building) { b.LotStatus = "gone" }) },
		"footprint":          func(d *Document) { editLot(d, func(b *Building) { b.Footprint.W = 7 }) },
		"negative lines":     func(d *Document) { editLot(d, func(b *Building) { b.Metrics.LOC = -1 }) },
		"language":           func(d *Document) { editLot(d, func(b *Building) { b.Metrics.Language = "<b>" }) },
		"parent path":        func(d *Document) { editLot(d, func(b *Building) { b.Path = ptr("a/../../etc/passwd") }) },
		"absolute path":      func(d *Document) { editLot(d, func(b *Building) { b.Path = ptr("/etc/passwd") }) },
		"drive letter":       func(d *Document) { editLot(d, func(b *Building) { b.Path = ptr("C:/x") }) },
		"nul in path":        func(d *Document) { editLot(d, func(b *Building) { b.Path = ptr("a\x00b") }) },
		"empty path":         func(d *Document) { editLot(d, func(b *Building) { b.Path = ptr("") }) },
		"previous path":      func(d *Document) { editLot(d, func(b *Building) { b.PreviousPath = "../x" }) },
		"district path": func(d *Document) {
			x := d.Districts["dst_core"]
			x.Path = "../out"
			d.Districts["dst_core"] = x
		},
		"override text": func(d *Document) { d.Overrides.HiddenFolders = []string{"a\nb"} },
		"hidden folder elsewhere": func(d *Document) {
			d.Overrides.HiddenFolders = []string{"/home/alice/clients/etc/passwd"}
		},
		"pin elsewhere": func(d *Document) { d.Overrides.PinnedBuildings = []string{"../../.ssh"} },
		"landmark elsewhere": func(d *Document) {
			d.Overrides.Landmarks = map[string]city.LandmarkOverride{`C:\etc`: {}}
		},
		"district elsewhere": func(d *Document) {
			d.Overrides.Districts = map[string]city.DistrictOverride{"/etc/passwd": {}}
		},
		"landmark": func(d *Document) {
			d.Overrides.Landmarks = map[string]city.LandmarkOverride{"b_1": {Label: strings.Repeat("x", 300)}}
		},
	} {
		d := good()
		spoil(&d)
		err := d.Validate()
		if assert.Error(t, err, name) {
			assert.NotContains(t, err.Error(), "etc/passwd", "paths stay out of errors")
		}
	}
}

func editLot(d *Document, change func(*Building)) {
	b := d.Buildings["b_1"]
	change(&b)
	d.Buildings["b_1"] = b
}
