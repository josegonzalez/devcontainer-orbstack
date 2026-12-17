// Package isolation decides whether a workspace's machine is isolated from
// macOS, and checks what its config may reach there. Code in an isolated
// machine can edit the repo, including its config, so every decision is kept
// in isolation.json in the cache root, which isolated machines never see.
package isolation

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/josegonzalez/devcontainer-orbstack/internal/state"
)

// FileName is the store's name in the cache root.
const FileName = "isolation.json"

// Entry is what is remembered about a workspace. An entry exists once the
// workspace has been isolated or the user has chosen a mode.
type Entry struct {
	Isolated bool `json:"isolated"`
	// Folders are the macOS folders the machine can write to.
	Folders []string `json:"folders,omitempty"`
	// Access is what the user last approved.
	Access *Access `json:"access,omitempty"`
	// Shims are the approved shim names.
	Shims []string `json:"shims,omitempty"`
}

// Store maps workspace paths to entries.
type Store map[string]*Entry

// Load reads isolation.json. A missing file returns an empty store.
func Load(root string) (Store, error) {
	path := filepath.Join(root, FileName)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Store{}, nil
	}
	if err != nil {
		return nil, err
	}
	s := Store{}
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Save writes isolation.json.
func Save(root string, s Store) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	return state.WriteJSON(filepath.Join(root, FileName), s)
}

// Resolve picks the mode: the flag, then the saved choice, then an existing
// machine that is isolated, then the config. A config edit therefore can't
// turn isolation off.
func Resolve(flag *bool, saved *Entry, machineIsolated bool, configured *bool) bool {
	switch {
	case flag != nil:
		return *flag
	case saved != nil:
		return saved.Isolated
	case machineIsolated:
		return true
	default:
		return configured != nil && *configured
	}
}
