package server

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/fortune710/agentcity/internal/city"
)

// Values of City.Visibility, City.Verification and Member.Role.
const (
	VisibilityPrivate        = "private"
	VisibilityPublic         = "public"
	VerificationSelfReported = "self_reported"
	RoleEditor               = "editor"
	RoleViewer               = "viewer"
	roleOwner                = "owner" // never stored: City.OwnerID says who
)

// GitHubProfile is what GitHub says about a user.
type GitHubProfile struct {
	ID        int64
	Username  string
	AvatarURL string
}

// User is a person who signed in with GitHub.
type User struct {
	ID           string        `bson:"_id"`
	GitHubID     int64         `bson:"githubId"`
	Username     string        `bson:"username"`
	AvatarURL    string        `bson:"avatarUrl"`
	DeviceTokens []DeviceToken `bson:"deviceTokens"`
	WebSessions  []WebSession  `bson:"webSessions,omitempty"`
	CreatedAt    time.Time     `bson:"createdAt"`
	UpdatedAt    time.Time     `bson:"updatedAt"`
}

// DeviceToken is a signed-in device. Only a hash of its token is kept.
type DeviceToken struct {
	Hash      string    `bson:"hash"`
	CreatedAt time.Time `bson:"createdAt"`
}

// WebSession is a signed-in browser. Unlike a device, it ends by itself.
type WebSession struct {
	Hash      string    `bson:"hash"`
	ExpiresAt time.Time `bson:"expiresAt"`
}

// Member is a teammate invited to a city.
type Member struct {
	UserID string `bson:"userId"`
	Role   string `bson:"role"`
}

// City is a synced city. Its buildings are documents of their own, because a
// large city would not fit in MongoDB's 16 MB document limit.
type City struct {
	ID            string         `bson:"_id"`
	OwnerID       string         `bson:"ownerId"`
	Name          string         `bson:"name"`
	Repo          *string        `bson:"repo"`      // null without git
	CommitSHA     *string        `bson:"commitSha"` // null without git
	Visibility    string         `bson:"visibility"`
	Verification  string         `bson:"verification"`
	Members       []Member       `bson:"members"`
	Grid          city.Grid      `bson:"grid"`
	Districts     []District     `bson:"districts"`
	Overrides     city.Overrides `bson:"overrides"`
	LayoutHash    string         `bson:"layoutHash"`
	MetricsHash   string         `bson:"metricsHash"`
	Version       int64          `bson:"version"`
	BuildingCount int            `bson:"buildingCount"`
	// Rev names the set of buildings that is current, and Lots is its size.
	// Every change writes a whole new set and then points the city at it.
	Rev       string    `bson:"rev"`
	Lots      int       `bson:"lots"`
	CreatedAt time.Time `bson:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt"`
}

// District is a district under its document key.
type District struct {
	Key      string        `bson:"key"`
	District city.District `bson:"district"`
}

// BuildingMetrics are the counts for one file. No content is ever stored.
type BuildingMetrics struct {
	LOC      int    `bson:"loc"`
	Bytes    int64  `bson:"bytes"`
	Language string `bson:"language"`
	Tier     string `bson:"tier"`
}

// BuildingDoc is one building of a city with its current metrics.
type BuildingDoc struct {
	CityID     string          `bson:"cityId"`
	Rev        string          `bson:"rev"` // the set it belongs to
	Gen        int64           `bson:"gen"` // the city version that set was written for
	BuildingID string          `bson:"buildingId"`
	Building   city.Building   `bson:"building"`
	Metrics    BuildingMetrics `bson:"metrics"`
}

// Metric records what a building measured at a commit.
type Metric struct {
	CityID     string          `bson:"cityId"`
	CommitSHA  *string         `bson:"commitSha"`
	BuildingID string          `bson:"buildingId"`
	Values     BuildingMetrics `bson:"values"`
	RecordedAt time.Time       `bson:"recordedAt"`
}

// CityVersion records one accepted change to a city.
type CityVersion struct {
	CityID        string    `bson:"cityId"`
	Version       int64     `bson:"version"`
	CommitSHA     *string   `bson:"commitSha"`
	LayoutHash    string    `bson:"layoutHash"`
	AuthorID      string    `bson:"authorId"`
	BuildingCount int       `bson:"buildingCount"`
	CreatedAt     time.Time `bson:"createdAt"`
}

// newID returns prefix followed by 96 random bits in hex.
func newID(prefix string) string {
	var b [12]byte
	_, _ = rand.Read(b[:]) // documented never to fail on supported systems
	return prefix + hex.EncodeToString(b[:])
}
