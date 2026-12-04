// Package state manages machine names, the per-machine cache directory,
// state.json, index.json and the config hash.
package state

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
)

// Prefix marks machines this tool manages.
const Prefix = "dco-"

// BaseSuffix is appended to a machine name for its base clone.
const BaseSuffix = "-base"

const maxLabel = 63

var nonLabel = regexp.MustCompile(`[^a-z0-9-]+`)

// MachineName returns the machine name for a workspace path. The result is a
// valid DNS label even with the base suffix added.
func MachineName(workspace string) string {
	sum := sha256.Sum256([]byte(workspace))
	hash := hex.EncodeToString(sum[:])[:6]
	base := strings.ToLower(filepath.Base(workspace))
	base = nonLabel.ReplaceAllString(base, "-")
	base = strings.Trim(base, "-")
	if base == "" {
		base = "workspace"
	}
	room := maxLabel - len(Prefix) - len("-") - len(hash) - len(BaseSuffix)
	if len(base) > room {
		base = strings.TrimRight(base[:room], "-")
	}
	return Prefix + base + "-" + hash
}

// BaseName returns the base clone's name for a machine.
func BaseName(machine string) string { return machine + BaseSuffix }

// Root returns ~/.cache/devcontainer-orbstack, or $DCO_CACHE_DIR if set.
func Root() (string, error) {
	if d := os.Getenv("DCO_CACHE_DIR"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "devcontainer-orbstack"), nil
}

// Dir is a machine's state directory.
type Dir struct {
	Path    string
	Machine string
}

// ForMachine returns the state directory for a machine.
func ForMachine(root, machine string) Dir {
	return Dir{Path: filepath.Join(root, machine), Machine: machine}
}

// BinDir holds the shims.
func (d Dir) BinDir() string { return filepath.Join(d.Path, "bin") }

// WorkspaceFile is the generated .code-workspace.
func (d Dir) WorkspaceFile() string { return filepath.Join(d.Path, d.Machine+".code-workspace") }

// FeaturesDir holds downloaded feature contents while they install.
func (d Dir) FeaturesDir() string { return filepath.Join(d.Path, "features") }

func (d Dir) stateFile() string { return filepath.Join(d.Path, "state.json") }

// Exists reports whether the state directory exists.
func (d Dir) Exists() bool {
	_, err := os.Stat(d.Path)
	return err == nil
}

// FeatureEnv is the containerEnv one feature declared.
type FeatureEnv struct {
	ID  string            `json:"id"`
	Env config.OrderedEnv `json:"env"`
}

// State is the content of state.json.
type State struct {
	Workspace      string       `json:"workspace"`
	ConfigPath     string       `json:"configPath"`
	ConfigHash     string       `json:"configHash,omitempty"`
	PostCreateDone bool         `json:"postCreateDone"`
	BaseHash       string       `json:"baseHash,omitempty"`
	FeatureEnv     []FeatureEnv `json:"featureEnv,omitempty"`
}

// Load reads state.json. A missing file returns an empty state.
func (d Dir) Load() (*State, error) {
	raw, err := os.ReadFile(d.stateFile())
	if errors.Is(err, fs.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", d.stateFile(), err)
	}
	return &s, nil
}

// Save writes state.json.
func (d Dir) Save(s *State) error {
	if err := os.MkdirAll(d.Path, 0o755); err != nil {
		return err
	}
	return WriteJSON(d.stateFile(), s)
}

// Index maps workspace paths to machine names.
type Index map[string]string

func indexFile(root string) string { return filepath.Join(root, "index.json") }

// LoadIndex reads index.json. A missing file returns an empty index.
func LoadIndex(root string) (Index, error) {
	raw, err := os.ReadFile(indexFile(root))
	if errors.Is(err, fs.ErrNotExist) {
		return Index{}, nil
	}
	if err != nil {
		return nil, err
	}
	idx := Index{}
	if err := json.Unmarshal(raw, &idx); err != nil {
		return nil, fmt.Errorf("%s: %w", indexFile(root), err)
	}
	return idx, nil
}

// SaveIndex writes index.json.
func SaveIndex(root string, idx Index) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	return WriteJSON(indexFile(root), idx)
}

// WriteJSON writes indented JSON without HTML escaping, one key per line, so
// the zsh hook can read index.json without jq.
func WriteJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// HashInputs returns the files the config hash covers: the config file, the
// other files in its directory (not subdirectories), and every existing file
// whose repo-relative path appears as a whitespace-separated token in
// onCreateCommand.
func HashInputs(cfg *config.Config) ([]string, error) {
	seen := map[string]bool{}
	add := func(p string) {
		seen[filepath.Clean(p)] = true
	}
	add(cfg.Path)
	entries, err := os.ReadDir(filepath.Dir(cfg.Path))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			add(filepath.Join(filepath.Dir(cfg.Path), e.Name()))
		}
	}
	var tokens []string
	collect := func(c config.Command) {
		tokens = append(tokens, strings.Fields(c.Shell)...)
		tokens = append(tokens, c.Args...)
	}
	collect(cfg.OnCreateCommand)
	for _, p := range cfg.OnCreateCommand.Parallel {
		collect(p.Command)
	}
	for _, p := range ReferencedFiles(cfg.WorkspaceFolder, tokens) {
		add(p)
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// ReferencedFiles returns the existing regular files that repo-relative
// command tokens name.
func ReferencedFiles(workspace string, tokens []string) []string {
	var out []string
	for _, tok := range tokens {
		tok = strings.Trim(tok, `"'`)
		if tok == "" || filepath.IsAbs(tok) {
			continue
		}
		p := filepath.Join(workspace, tok)
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			out = append(out, p)
		}
	}
	return out
}

// Hash returns the config hash.
func Hash(cfg *config.Config) (string, error) {
	files, err := HashInputs(cfg)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		rel, _ := filepath.Rel(cfg.WorkspaceFolder, f)
		fmt.Fprintf(h, "%s\x00%d\x00", rel, len(raw))
		h.Write(raw)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
