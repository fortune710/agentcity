package cache

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // SQLite driver registration for database/sql

	"github.com/fortune710/agentcity/internal/tests"
)

// DefaultThreshold is the building count above which SQLite is used.
const DefaultThreshold = 10000

// ShouldUse reports whether a city is large enough for the SQLite cache.
func ShouldUse(buildingCount int) bool { return buildingCount > DefaultThreshold }

// Store persists runtime test state in .agentcity/cache.db.
type Store struct{ db *sql.DB }

// Open creates or opens a SQLite cache at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("mkdir cache dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS building_state (id TEXT PRIMARY KEY, payload TEXT NOT NULL)`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init sqlite schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// SaveState replaces cached building rows with st.
func (s *Store) SaveState(st *tests.State) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM building_state`); err != nil {
		return err
	}
	for id, b := range st.Buildings {
		if err := upsertBuilding(tx, id, b); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveBuilding upserts one building without touching the others.
func (s *Store) SaveBuilding(id string, b tests.BuildingRuntime) error {
	return upsertBuilding(s.db, id, b)
}

// LoadState reconstructs state.json contents from SQLite.
func (s *Store) LoadState() (*tests.State, error) {
	rows, err := s.db.Query(`SELECT id, payload FROM building_state`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	st := tests.NewState()
	for rows.Next() {
		var id, payload string
		if err := rows.Scan(&id, &payload); err != nil {
			return nil, err
		}
		var b tests.BuildingRuntime
		if err := json.Unmarshal([]byte(payload), &b); err != nil {
			return nil, err
		}
		st.Buildings[id] = b
	}
	return st, rows.Err()
}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func upsertBuilding(db execer, id string, b tests.BuildingRuntime) error {
	if b.Test.Failing == nil {
		b.Test.Failing = []string{}
	}
	payload, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO building_state(id, payload) VALUES(?, ?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`, id, string(payload))
	return err
}
