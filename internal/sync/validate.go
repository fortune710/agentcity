package citysync

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/fortune710/agentcity/internal/city"
)

const maxText, maxPath = 200, 1024

var (
	commitPattern   = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	languagePattern = regexp.MustCompile(`^[a-z0-9+#-]{0,32}$`)
	lotIDPattern    = regexp.MustCompile(`^b_[A-Za-z0-9_-]{1,64}$`)
	districtPattern = regexp.MustCompile(`^dst_[a-z0-9_]{1,512}$`)
	keySuffix       = regexp.MustCompile(`\.[0-9a-f]{8}$`)
)

// Validate refuses a document that could not have come from a city. Its errors
// name what is wrong and never quote a path.
func (d Document) Validate() error {
	switch {
	case strings.TrimSpace(d.Name) == "" || !plain(d.Name, maxText):
		return errors.New("the city needs a short name")
	case d.Repo != nil && (len(*d.Repo) > maxPath || deref(NormalizeRemote(*d.Repo)) != *d.Repo):
		return errors.New("repo must be a web address without credentials")
	case d.CommitSHA != nil && !commitPattern.MatchString(*d.CommitSHA):
		return errors.New("commitSha must be a full commit id")
	case !(d.Grid.Unit > 0) || !(d.Grid.RoadWidth >= 1):
		return errors.New("the grid is not valid")
	}
	for key, district := range d.Districts {
		if !districtPattern.MatchString(district.ID) || !keyOf(key, district.ID) {
			return errors.New("a district id is not valid")
		}
		if !relative(district.Path) {
			return errors.New("a district path must be relative")
		}
	}
	for key, b := range d.Buildings {
		if err := b.validate(key); err != nil {
			return fmt.Errorf("a building is not valid: %w", err)
		}
	}
	return validateOverrides(d.Overrides)
}

func (b Building) validate(key string) error {
	fp := b.Footprint
	switch {
	case !lotIDPattern.MatchString(b.ID) || !keyOf(key, b.ID):
		return errors.New("id")
	case b.LotStatus != "occupied" && b.LotStatus != "empty":
		return errors.New("lot status")
	case fp.W < 1 || fp.W > 6 || fp.D < 1 || fp.D > 6:
		return errors.New("footprint")
	case b.Path != nil && (*b.Path == "" || !relative(*b.Path)):
		return errors.New("path must be relative")
	case b.PreviousPath != "" && !relative(b.PreviousPath):
		return errors.New("previous path must be relative")
	case !plain(b.DistrictID, maxPath):
		return errors.New("district")
	case b.Metrics.LOC < 0 || b.Metrics.Bytes < 0:
		return errors.New("counts")
	case !languagePattern.MatchString(b.Metrics.Language) || !languagePattern.MatchString(b.Metrics.Tier):
		return errors.New("language or tier")
	}
	return nil
}

// validateOverrides holds the names an override refers to, which are ids and
// folders, to the same rule as any path: nothing outside the city's folder.
func validateOverrides(o city.Overrides) error {
	names := slices.Concat(o.PinnedBuildings, o.HiddenFolders)
	var texts []string
	for key, l := range o.Landmarks {
		names = append(names, key)
		texts = append(texts, l.Style)
		if !plain(l.Label, maxText) {
			return errors.New("a landmark label is too long or not printable")
		}
	}
	for key, district := range o.Districts {
		names = append(names, key)
		texts = append(texts, district.DisplayName, district.AccentColor)
	}
	if slices.ContainsFunc(names, func(name string) bool { return !relative(name) }) {
		return errors.New("an override names something outside the city's folder")
	}
	if slices.ContainsFunc(texts, func(text string) bool { return !plain(text, maxPath) }) {
		return errors.New("an override holds text that is too long or not printable")
	}
	return nil
}

func keyOf(key, id string) bool { return key == id || keySuffix.ReplaceAllString(key, "") == id }

// plain reports whether s is short and safe to show in a terminal or a log.
func plain(s string, limit int) bool {
	return len(s) <= limit && !strings.ContainsFunc(s, unicode.IsControl)
}

// relative reports whether p names something inside the city's folder. Paths
// are written with forward slashes on every system.
func relative(p string) bool {
	if !plain(p, maxPath) || path.IsAbs(p) || strings.HasPrefix(p, `\`) || (len(p) > 1 && p[1] == ':') {
		return false
	}
	return !slices.Contains(strings.Split(strings.ReplaceAll(p, `\`, "/"), "/"), "..")
}
