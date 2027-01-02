package server

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/logging"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

// allBuildings is how many buildings are read at a time when all are wanted.
const allBuildings = 5000

// documentBody is what the routes that take a whole city, or a change to one,
// accept. Only a signed-in writer gets this far.
var documentBody = bodyLimit{sent: 4 << 20, decoded: 16 << 20}

// SyncStore keeps synced cities.
type SyncStore interface {
	CreateCity(ctx context.Context, c *City) error
	CountCities(ctx context.Context, ownerID string) (int, error)
	LockCity(ctx context.Context, id string, version int64) (token string, err error)
	UnlockCity(ctx context.Context, id, token string)
	CommitCity(ctx context.Context, c *City, token string) error
	Buildings(ctx context.Context, cityID, rev, after string, limit int) ([]BuildingDoc, error)
	PutBuildings(ctx context.Context, docs []BuildingDoc) error
	PruneBuildings(ctx context.Context, cityID string, below int64) error
	DiscardBuildings(ctx context.Context, cityID, rev string) error
	RecordMetrics(ctx context.Context, metrics []Metric) error
	AppendVersion(ctx context.Context, v CityVersion) error
}

// createCity stores a city on its first sync. It belongs to whoever sent it.
func createCity(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		user, err := d.signedIn(r)
		switch {
		case err != nil:
			failSignIn(w, r, err)
			return
		case user == nil:
			unauthorized(w)
			return
		}
		infoOf(r.Context()).userID = user.ID
		if d.tooOften(w, r, user.ID, "") {
			return
		}
		release, ok := d.admit(w, r, user)
		if !ok {
			return
		}
		defer release()
		var raw json.RawMessage
		if !readBody(w, r, &raw, documentBody) {
			return
		}
		doc, err := parseDocument(raw)
		if err != nil {
			unprocessable(w, err)
			return
		}
		owned, err := d.Sync.CountCities(r.Context(), user.ID)
		if err != nil {
			serverError(w, r, err)
			return
		}
		rule := d.Limits.broken(citysync.Document{}, doc)
		if rule == "" && owned >= d.Limits.UserCities {
			rule = "too_many_cities"
		}
		if refused(w, r, user, rule) {
			return
		}
		c := &City{ID: newID("cty_"), OwnerID: user.ID, Rev: newID("")}
		describe(c, doc)
		r = r.WithContext(logging.WithCityID(r.Context(), c.ID))
		// The buildings first: without its city nobody can read them.
		err = d.writeBuildings(r.Context(), c, 1, doc)
		if err == nil {
			err = d.Sync.CreateCity(r.Context(), c)
		}
		if err != nil {
			d.discard(r.Context(), c)
			serverError(w, r, err)
			return
		}
		infoOf(r.Context()).cityID = c.ID
		d.recordMetrics(r.Context(), c, citysync.Document{}, doc)
		d.recordVersion(r.Context(), c, user)
		logSync(r.Context(), "sync.initial_completed", c, user, 0, start)
		writeJSON(w, http.StatusCreated, syncState(c))
	}
}

// getCity sends the whole city, as the next change must be made from it. With
// buildings=none it leaves the buildings out, for the city page, which reads
// them a page at a time.
func getCity(d Deps) cityHandler {
	return func(w http.ResponseWriter, r *http.Request, c *City, u *User) {
		start := time.Now()
		page := r.URL.Query().Get("buildings") == "none"
		var doc citysync.Document
		if page {
			doc = outline(c)
		} else {
			release, ok := d.admitRead(w, u)
			if !ok {
				return
			}
			defer release()
			var err error
			if c, doc, err = d.snapshot(r.Context(), c); err != nil {
				serverError(w, r, err)
				return
			}
		}
		answer := syncState(c)
		answer["visibility"], answer["verification"], answer["document"] = c.Visibility, c.Verification, doc
		answer["name"], answer["lots"], answer["role"] = c.Name, c.Lots, roleOf(c, u)
		if page {
			fields := []zap.Field{
				zap.String("event", "city_page.fetched"), zap.String("visibility", c.Visibility),
				zap.Int64("duration_ms", time.Since(start).Milliseconds()),
			}
			if u != nil {
				fields = append(fields, zap.String("user_id", u.ID))
			}
			logging.FromContext(r.Context()).Info("city_page.fetched", fields...)
		}
		writeCompressed(w, r, answer)
	}
}

// patchCity applies a change made from baseVersion, or answers 409 when the city
// has moved on.
func patchCity(d Deps) cityHandler {
	return func(w http.ResponseWriter, r *http.Request, c *City, u *User) {
		start := time.Now()
		if d.tooOften(w, r, u.ID, c.ID) {
			return
		}
		release, ok := d.admit(w, r, u)
		if !ok {
			return
		}
		defer release()
		var body struct {
			BaseVersion int64  `json:"baseVersion"`
			Ops         opList `json:"ops"`
		}
		if !readBody(w, r, &body, documentBody) {
			return
		}
		if body.Ops.tooMany {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "too many changes in one request")
			return
		}
		if len(body.Ops.ops) == 0 {
			unprocessable(w, errors.New("there is nothing to change"))
			return
		}
		base := body.BaseVersion
		token, err := d.Sync.LockCity(r.Context(), c.ID, base)
		if errors.Is(err, ErrConflict) {
			conflict(w, r, d.current(r.Context(), c), u, base, start)
			return
		}
		if err != nil {
			serverError(w, r, err)
			return
		}
		// Committing removes the lock; anything else gives it back here.
		defer d.Sync.UnlockCity(r.Context(), c.ID, token)

		// Another writer may have finished since c was read, so read it again now
		// that none can.
		c, err = d.Cities.City(r.Context(), c.ID)
		if err != nil {
			serverError(w, r, err)
			return
		}
		// A body can take a while to arrive, and the sender may since have lost
		// the right to change this city.
		if reason := refusal(c, u, writeAccess); reason != "" {
			deny(w, r, u, reason)
			return
		}
		old, err := d.document(r.Context(), c)
		if err != nil {
			serverError(w, r, err)
			return
		}
		if len(old.Buildings) != c.Lots {
			serverError(w, r, errors.New("the stored city is incomplete"))
			return
		}
		next, err := citysync.Apply(old, body.Ops.ops)
		if err == nil {
			err = next.Validate()
		}
		switch {
		case errors.Is(err, citysync.ErrStalePatch):
			conflict(w, r, c, u, base, start)
			return
		case err != nil:
			unprocessable(w, err)
			return
		}
		if refused(w, r, u, d.Limits.broken(old, next)) {
			return
		}
		// Sets from before the previous version are no longer read. Failing to
		// clear them only leaves them for the next change.
		if err := d.Sync.PruneBuildings(r.Context(), c.ID, c.Version-1); err != nil {
			logging.FromContext(r.Context()).Warn("sync.prune_failed",
				zap.String("event", "sync.prune_failed"), zap.Error(err))
		}
		c.Rev = token // unique to this write, so nothing else writes into it
		describe(c, next)
		if err := d.writeBuildings(r.Context(), c, c.Version+1, next); err != nil {
			d.discard(r.Context(), c)
			serverError(w, r, err)
			return
		}
		switch err := d.Sync.CommitCity(r.Context(), c, token); {
		case errors.Is(err, ErrConflict):
			d.discard(r.Context(), c)
			conflict(w, r, d.current(r.Context(), c), u, base, start)
			return
		case err != nil:
			d.discardUnlessCommitted(r.Context(), c, token)
			serverError(w, r, err)
			return
		}
		d.recordMetrics(r.Context(), c, old, next)
		d.recordVersion(r.Context(), c, u)
		logSync(r.Context(), "sync.patch_applied", c, u, base, start)
		writeJSON(w, http.StatusOK, syncState(c))
	}
}

// current reads c again, to tell a late writer where the city is now: c was
// read before the writer who got in first had finished.
func (d Deps) current(ctx context.Context, c *City) *City {
	now, err := d.Cities.City(ctx, c.ID)
	if err != nil {
		return c
	}
	return now
}

// parseDocument reads a city as a client sends it, refusing unknown fields.
func parseDocument(raw json.RawMessage) (citysync.Document, error) {
	var doc citysync.Document
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return doc, errors.New("the body is not a city")
	}
	return doc, doc.Validate()
}

// describe copies what a document says about the city itself into c.
func describe(c *City, doc citysync.Document) {
	c.Name, c.Repo, c.CommitSHA = doc.Name, doc.Repo, doc.CommitSHA
	c.Grid, c.Overrides = doc.Grid, doc.Overrides
	// A stored city reads back with a map of districts even when it has none, so
	// null has to hash as {} does.
	if doc.Districts == nil {
		doc.Districts = map[string]city.District{}
	}
	c.Districts = make([]District, 0, len(doc.Districts))
	for key, district := range doc.Districts {
		c.Districts = append(c.Districts, District{Key: key, District: district})
	}
	slices.SortFunc(c.Districts, func(a, b District) int { return strings.Compare(a.Key, b.Key) })
	c.LayoutHash, c.MetricsHash = doc.LayoutHash(), doc.MetricsHash()
	c.BuildingCount, c.Lots = 0, len(doc.Buildings)
	for _, b := range doc.Buildings {
		if b.Path != nil {
			c.BuildingCount++
		}
	}
}

// snapshot reads a city as it was at one version. A set of buildings is only
// removed two changes after it was replaced; a read that slow starts again.
func (d Deps) snapshot(ctx context.Context, c *City) (*City, citysync.Document, error) {
	for attempt := 1; ; attempt++ {
		doc, err := d.document(ctx, c)
		if err != nil || len(doc.Buildings) == c.Lots {
			return c, doc, err
		}
		if attempt == 3 {
			return c, doc, errors.New("the city could not be read whole")
		}
		if c, err = d.Cities.City(ctx, c.ID); err != nil {
			return c, doc, err
		}
	}
}

// outline is a stored city without its buildings.
func outline(c *City) citysync.Document {
	doc := citysync.Document{
		Name: c.Name, Repo: c.Repo, CommitSHA: c.CommitSHA, Grid: c.Grid, Overrides: c.Overrides,
		Districts: make(map[string]city.District, len(c.Districts)),
	}
	for _, district := range c.Districts {
		doc.Districts[district.Key] = district.District
	}
	return doc
}

// document puts a stored city back together.
func (d Deps) document(ctx context.Context, c *City) (citysync.Document, error) {
	doc := outline(c)
	doc.Buildings = make(map[string]citysync.Building, c.Lots)
	for after := ""; ; {
		docs, err := d.Sync.Buildings(ctx, c.ID, c.Rev, after, allBuildings)
		if err != nil {
			return doc, fmt.Errorf("load city: %w", err)
		}
		for _, b := range docs {
			doc.Buildings[b.BuildingID] = citysync.Building{Building: b.Building, Metrics: citysync.Metrics(b.Metrics)}
			after = b.BuildingID
		}
		if len(docs) < allBuildings {
			return doc, nil
		}
	}
}

// writeBuildings writes the whole of doc as the set c.Rev, for version gen.
func (d Deps) writeBuildings(ctx context.Context, c *City, gen int64, doc citysync.Document) error {
	set := make([]BuildingDoc, 0, len(doc.Buildings))
	for key, b := range doc.Buildings {
		set = append(set, BuildingDoc{
			CityID: c.ID, Rev: c.Rev, Gen: gen, BuildingID: key, Building: b.Building, Metrics: BuildingMetrics(b.Metrics),
		})
	}
	return d.Sync.PutBuildings(ctx, set)
}

// discard removes a set that no city will point at, even for a client that has
// gone.
func (d Deps) discard(ctx context.Context, c *City) {
	if err := d.Sync.DiscardBuildings(context.WithoutCancel(ctx), c.ID, c.Rev); err != nil {
		logging.FromContext(ctx).Warn("sync.prune_failed", zap.String("event", "sync.prune_failed"), zap.Error(err))
	}
}

// discardUnlessCommitted removes the set of a commit that failed, unless the
// city points at it after all: an answer can be lost once a write is made.
func (d Deps) discardUnlessCommitted(ctx context.Context, c *City, token string) {
	ctx = context.WithoutCancel(ctx)
	// Without its lock, a commit still on its way can no longer take effect.
	d.Sync.UnlockCity(ctx, c.ID, token)
	if stored, err := d.Cities.City(ctx, c.ID); err == nil && stored.Rev != c.Rev {
		d.discard(ctx, c)
	}
}

// recordMetrics adds what a committed change measured to the history. The
// change is already stored, so a failure is logged rather than reported.
func (d Deps) recordMetrics(ctx context.Context, c *City, old, next citysync.Document) {
	var counts []Metric
	for key, b := range next.Buildings {
		if was, ok := old.Buildings[key]; ok && was.Metrics == b.Metrics {
			continue
		}
		if b.Path != nil {
			counts = append(counts, Metric{
				CityID: c.ID, CommitSHA: c.CommitSHA, BuildingID: key, Values: BuildingMetrics(b.Metrics),
			})
		}
	}
	if err := d.Sync.RecordMetrics(context.WithoutCancel(ctx), counts); err != nil {
		logging.FromContext(ctx).Error("sync.history_not_recorded",
			zap.String("event", "sync.history_not_recorded"), zap.Error(err))
	}
}

// recordVersion adds to the city's history. The change is already stored, so a
// failure is logged rather than reported as one.
func (d Deps) recordVersion(ctx context.Context, c *City, u *User) {
	err := d.Sync.AppendVersion(ctx, CityVersion{
		CityID: c.ID, Version: c.Version, CommitSHA: c.CommitSHA, LayoutHash: c.LayoutHash,
		AuthorID: u.ID, BuildingCount: c.BuildingCount,
	})
	if err != nil {
		logging.FromContext(ctx).Error("sync.history_not_recorded",
			zap.String("event", "sync.history_not_recorded"), zap.Error(err))
	}
}

func syncState(c *City) map[string]any {
	return map[string]any{
		"cityId": c.ID, "version": c.Version, "layoutHash": c.LayoutHash, "metricsHash": c.MetricsHash,
		"commitSha": c.CommitSHA,
	}
}

// logSync records a sync. The request's logger already names the city.
func logSync(ctx context.Context, event string, c *City, u *User, base int64, start time.Time) {
	logging.FromContext(ctx).Info(event, zap.String("event", event), zap.String("user_id", u.ID),
		zap.Int64("base_version", base), zap.Int64("version", c.Version),
		zap.Int("building_count", c.BuildingCount), zap.Int64("duration_ms", time.Since(start).Milliseconds()))
}

// conflict tells a client that it must start again from the current city.
func conflict(w http.ResponseWriter, r *http.Request, c *City, u *User, base int64, start time.Time) {
	logSync(r.Context(), "sync.conflict_409", c, u, base, start)
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":   map[string]string{"code": "conflict", "message": "the city changed since that version"},
		"version": c.Version,
	})
}

func unprocessable(w http.ResponseWriter, err error) {
	writeError(w, http.StatusUnprocessableEntity, "invalid_city", err.Error())
}

// writeCompressed sends v gzipped to clients that accept it.
func writeCompressed(w http.ResponseWriter, r *http.Request, v any) {
	if !acceptsGzip(r.Header.Get("Accept-Encoding")) {
		writeJSON(w, http.StatusOK, v)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Encoding", "gzip")
	zw := gzip.NewWriter(w)
	_ = json.NewEncoder(zw).Encode(v) // a client that has gone away is not an error
	_ = zw.Close()
}

// acceptsGzip reports whether a client offers to take gzip. A quality of zero
// is a refusal.
func acceptsGzip(header string) bool {
	for _, offer := range strings.Split(header, ",") {
		coding, params, _ := strings.Cut(offer, ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		_, weight, _ := strings.Cut(params, "=")
		q, err := strconv.ParseFloat(strings.TrimSpace(weight), 64)
		return err != nil || q > 0
	}
	return false
}
