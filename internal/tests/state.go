package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Status is a building's runtime test status.
type Status string

// Runtime test status values persisted in state.json.
const (
	StatusPass    Status = "pass"
	StatusFail    Status = "fail"
	StatusUnknown Status = "unknown"
)

// TestInfo is the per-building runtime test state stored in state.json.
type TestInfo struct {
	Status         Status    `json:"status"`
	Previous       Status    `json:"previous"`
	Failing        []string  `json:"failing"`
	LastRunAt      time.Time `json:"lastRunAt"`
	Source         string    `json:"source"`
	StaleSinceEdit bool      `json:"staleSinceEdit"`
}

// BuildingRuntime is the runtime payload for one building.
type BuildingRuntime struct {
	Test TestInfo `json:"test"`
}

// State is the git-ignored .agentcity/state.json document.
type State struct {
	Version   int                        `json:"version"`
	Buildings map[string]BuildingRuntime `json:"buildings"`
}

// Transition is emitted as building.test {id, status, previous}.
type Transition struct {
	ID       string `json:"id"`
	Status   Status `json:"status"`
	Previous Status `json:"previous"`
}

// Case is one parsed test result.
type Case struct {
	Name      string
	File      string
	ClassName string
	Status    string
}

// Report is a normalized Vitest/Jest/JUnit run.
type Report struct {
	Source string
	Cases  []Case
}

// Normalized per-case statuses used by report parsers.
const (
	CasePass = "pass"
	CaseFail = "fail"
	CaseSkip = "skip"
)

// NewState returns an empty v1 state document.
func NewState() *State {
	return &State{Version: 1, Buildings: map[string]BuildingRuntime{}}
}

// StatePath returns <cityRoot>/.agentcity/state.json.
func StatePath(cityRoot string) string {
	return filepath.Join(cityRoot, ".agentcity", "state.json")
}

// LoadState reads state.json. A missing file yields an empty state.
func LoadState(cityRoot string) (*State, error) {
	data, err := os.ReadFile(StatePath(cityRoot))
	if err != nil {
		if os.IsNotExist(err) {
			return NewState(), nil
		}
		return nil, fmt.Errorf("read state.json: %w", err)
	}
	st := NewState()
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("parse state.json: %w", err)
	}
	if st.Buildings == nil {
		st.Buildings = map[string]BuildingRuntime{}
	}
	return st, nil
}

// SaveState atomically writes state.json and never touches city.json.
func SaveState(cityRoot string, st *State) error {
	if st == nil {
		st = NewState()
	}
	if st.Buildings == nil {
		st.Buildings = map[string]BuildingRuntime{}
	}
	for id, b := range st.Buildings {
		if b.Test.Failing == nil {
			b.Test.Failing = []string{}
			st.Buildings[id] = b
		}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state.json: %w", err)
	}
	return atomicWrite(StatePath(cityRoot), append(data, '\n'))
}

// Merge applies a partial run: only buildings in updates are rewritten.
func (s *State) Merge(updates map[string]BuildingUpdate, runAt time.Time, source string) []Transition {
	if s.Buildings == nil {
		s.Buildings = map[string]BuildingRuntime{}
	}
	var transitions []Transition
	for id, upd := range updates {
		prev := StatusUnknown
		if existing, ok := s.Buildings[id]; ok && existing.Test.Status != "" {
			prev = existing.Test.Status
		}
		failing := upd.Failing
		if failing == nil {
			failing = []string{}
		}
		s.Buildings[id] = BuildingRuntime{Test: TestInfo{
			Status: upd.Status, Previous: prev, Failing: failing,
			LastRunAt: runAt, Source: source, StaleSinceEdit: false,
		}}
		transitions = append(transitions, Transition{ID: id, Status: upd.Status, Previous: prev})
	}
	return transitions
}

// MarkStale sets staleSinceEdit when editTime is after lastRunAt.
func (s *State) MarkStale(buildingID string, editTime time.Time) bool {
	b, ok := s.Buildings[buildingID]
	if !ok || !editTime.After(b.Test.LastRunAt) {
		return false
	}
	b.Test.StaleSinceEdit = true
	s.Buildings[buildingID] = b
	return true
}

func atomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
