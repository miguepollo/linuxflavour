package modules

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// StateModule is one row in the enabled-module file.
type StateModule struct {
	ID     string `toml:"id"`
	Origin string `toml:"origin"`
}

// State is /var/lib/flavour/state.toml.
type State struct {
	Modules []StateModule `toml:"modules"`
}

// EnabledIDs returns module ids recorded as enabled.
func (s State) EnabledIDs() []string {
	ids := make([]string, 0, len(s.Modules))
	for _, module := range s.Modules {
		ids = append(ids, module.ID)
	}
	return ids
}

// Has reports whether id is recorded.
func (s State) Has(id string) bool {
	for _, module := range s.Modules {
		if module.ID == id {
			return true
		}
	}
	return false
}

// Add records id as enabled by flavour. It does not duplicate an existing row.
func (s *State) Add(id string) {
	if s.Has(id) {
		return
	}
	s.Modules = append(s.Modules, StateModule{ID: id, Origin: "flavour"})
}

// Remove drops id from the state file.
func (s *State) Remove(id string) {
	next := s.Modules[:0]
	for _, module := range s.Modules {
		if module.ID != id {
			next = append(next, module)
		}
	}
	s.Modules = next
}

// LoadState reads path. A missing file is an empty state.
func LoadState(path string) (State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, nil
		}
		return State{}, err
	}
	var state State
	if err := toml.Unmarshal(data, &state); err != nil {
		return State{}, err
	}
	return state, nil
}

// SaveState writes path, creating the parent directory.
func SaveState(path string, state State) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := toml.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
