package server

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/logging"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

// Limits bound what a signed-in user may store, and how often. Zero values take
// the defaults.
type Limits struct {
	FileLines  int // lines one file may claim
	CityLots   int // lots in one city
	UserCities int // cities one user may own
	UserWrites int // syncs a minute by one user
	CityWrites int // syncs a minute of one city
}

func (l Limits) withDefaults() Limits {
	l.FileLines = cmp.Or(l.FileLines, 2_000_000)
	l.CityLots = cmp.Or(l.CityLots, 50_000)
	l.UserCities = cmp.Or(l.UserCities, 200)
	l.UserWrites = cmp.Or(l.UserWrites, 60)
	l.CityWrites = cmp.Or(l.CityWrites, 120)
	return l
}

// limitsFrom reads the limits that the environment changes.
func limitsFrom(getenv func(string) string) (Limits, error) {
	var l Limits
	for name, field := range map[string]*int{
		"SYNC_MAX_FILE_LINES": &l.FileLines, "SYNC_MAX_CITY_BUILDINGS": &l.CityLots,
		"SYNC_MAX_CITIES_PER_USER": &l.UserCities,
		"SYNC_WRITES_PER_MINUTE":   &l.UserWrites, "SYNC_CITY_WRITES_PER_MINUTE": &l.CityWrites,
	} {
		value := getenv(name)
		if value == "" {
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			return Limits{}, fmt.Errorf("%s must be a number above zero", name)
		}
		*field = n
	}
	return l.withDefaults(), nil
}

// maxCityRecord bounds what of a city is kept in its own database record, which
// MongoDB holds to 16 MB. The rest is left for members and the record's other
// fields.
const maxCityRecord = 8 << 20

// recordSize is how much of the city's record next's layout takes.
func recordSize(next citysync.Document) int {
	raw, err := bson.Marshal(struct {
		Districts map[string]city.District
		Overrides city.Overrides
	}{next.Districts, next.Overrides})
	if err != nil {
		return math.MaxInt
	}
	return len(raw)
}

// reasons says what each rule refuses. A rule's name is safe to log.
var reasons = map[string]string{
	"more_lines_than_bytes": "a file claims more lines than its size can hold",
	"file_too_long":         "a file claims more lines than this server accepts",
	"too_many_buildings":    "the city has more buildings than this server accepts",
	"too_many_cities":       "you own as many cities as this server allows",
	"city_too_large":        "the city's districts and overrides are larger than this server accepts",
}

// broken names the rule that next breaks, or "". The counts come from the
// user's machine and cannot be checked against the files here, only against
// what any file could measure.
func (l Limits) broken(old, next citysync.Document) string {
	// A city over a lowered limit can still change and shrink.
	if n := len(next.Buildings); n > l.CityLots && n > len(old.Buildings) {
		return "too_many_buildings"
	}
	if recordSize(next) > maxCityRecord {
		return "city_too_large"
	}
	for _, b := range next.Buildings {
		m := b.Metrics
		switch {
		// A counted line has a character and, unless it is last, a newline.
		case int64(m.LOC) > m.Bytes/2+m.Bytes%2:
			return "more_lines_than_bytes"
		case m.LOC > l.FileLines:
			return "file_too_long"
		}
	}
	return ""
}

// refused answers 422 and reports true when rule names a broken one.
func refused(w http.ResponseWriter, r *http.Request, u *User, rule string) bool {
	if rule == "" {
		return false
	}
	logging.FromContext(r.Context()).Info("sanity.rejected", zap.String("event", "sanity.rejected"),
		zap.String("user_id", u.ID), zap.String("rule", rule))
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"error": map[string]string{"code": "implausible", "rule": rule, "message": reasons[rule]},
	})
	return true
}

// tooOften answers 429 and reports true when the user, or the city, has synced
// too many times in the last minute.
func (d Deps) tooOften(w http.ResponseWriter, r *http.Request, userID, cityID string) bool {
	if d.Writes != nil && throttled(w, r, d.Writes, "user", "user:"+userID) {
		return true
	}
	return d.CityWrites != nil && cityID != "" && throttled(w, r, d.CityWrites, "city", "city:"+cityID)
}
