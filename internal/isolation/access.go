package isolation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
	"github.com/josegonzalez/devcontainer-orbstack/internal/features"
	"github.com/josegonzalez/devcontainer-orbstack/internal/state"
)

// Access is everything a config asks for that reaches macOS.
type Access struct {
	InitializeCommand *config.Command `json:"initializeCommand,omitempty"`
	// InitializeFiles maps repo files initializeCommand names to their hashes.
	InitializeFiles map[string]string `json:"initializeFiles,omitempty"`
	Mounts          []string          `json:"mounts,omitempty"`
	ForwardEnv      []string          `json:"forwardEnv,omitempty"`
	LocalEnv        []string          `json:"localEnv,omitempty"`
	SSHAgent        bool              `json:"sshAgent,omitempty"`
	OtherMachines   bool              `json:"otherMachines,omitempty"`
	NoShims         []string          `json:"noShims,omitempty"`
	Tasks           []json.RawMessage `json:"tasks,omitempty"`
	Extensions      []string          `json:"extensions,omitempty"`
}

// extensionRe matches a marketplace ID. Editors also accept the path of a
// .vsix file, which a machine could replace after it was approved.
var extensionRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*\.[A-Za-z0-9][A-Za-z0-9._-]*(@[A-Za-z0-9.-]+)?$`)

// NewAccess returns what cfg asks for. mounts are the shared folders, starting
// with the workspace itself.
func NewAccess(cfg *config.Config, mounts []Mount) (*Access, error) {
	o := cfg.Customizations.Orbstack
	for _, ext := range cfg.Customizations.VSCode.Extensions {
		if !extensionRe.MatchString(ext) || strings.HasSuffix(strings.ToLower(ext), ".vsix") {
			return nil, fmt.Errorf("extension %q: isolated mode only allows publisher.name IDs", ext)
		}
	}
	for _, f := range cfg.Features {
		if !features.IsLocal(f.ID) {
			continue
		}
		real, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(cfg.Path), f.ID))
		if err != nil {
			return nil, fmt.Errorf("feature %s: %w", f.ID, err)
		}
		if !inside(real, cfg.WorkspaceFolder) {
			return nil, fmt.Errorf("feature %s: isolated mode only allows local features inside the repo", f.ID)
		}
	}
	a := &Access{
		ForwardEnv:    o.ForwardEnv,
		LocalEnv:      cfg.LocalEnv,
		SSHAgent:      o.ForwardSSHAgent,
		OtherMachines: !o.BlocksNetwork(),
		NoShims:       o.NoShims,
		Tasks:         o.Tasks,
		Extensions:    cfg.Customizations.VSCode.Extensions,
	}
	for _, m := range mounts[1:] {
		a.Mounts = append(a.Mounts, m.String())
	}
	if !cfg.InitializeCommand.IsEmpty() {
		raw := cfg.RawInitializeCommand
		a.InitializeCommand = &raw
		for _, p := range state.ReferencedFiles(cfg.WorkspaceFolder, commandWords(cfg.WorkspaceFolder, cfg.InitializeCommand)) {
			body, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(cfg.WorkspaceFolder, p)
			if err != nil {
				return nil, err
			}
			if a.InitializeFiles == nil {
				a.InitializeFiles = map[string]string{}
			}
			sum := sha256.Sum256(body)
			a.InitializeFiles[rel] = hex.EncodeToString(sum[:])
		}
	}
	return a, nil
}

// commandWords splits a command into words that could be file names, making
// paths in the workspace relative to it.
func commandWords(workspace string, c config.Command) []string {
	words := strings.FieldsFunc(c.Shell, func(r rune) bool { return strings.ContainsRune(" \t\r\n;&|<>()`\"'=", r) })
	for _, a := range c.Args {
		// An argument can be a path with spaces or, as in sh -c, a script.
		words = append(words, a)
		words = append(words, commandWords(workspace, config.Command{Shell: a})...)
	}
	for _, p := range c.Parallel {
		words = append(words, commandWords(workspace, p.Command)...)
	}
	for i, w := range words {
		words[i] = strings.TrimPrefix(w, workspace+"/")
	}
	return words
}

// Equal reports whether a and b ask for the same things.
func (a *Access) Equal(b *Access) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

// Summary describes each request on its own line. Values come from the repo,
// so they are quoted to keep escape codes from hiding text.
func (a *Access) Summary() []string {
	var out []string
	add := func(what string, values ...string) {
		if len(values) > 0 {
			out = append(out, what+": "+QuoteAll(values))
		}
	}
	if a.InitializeCommand != nil {
		add("run on macOS (initializeCommand)", describe(*a.InitializeCommand)...)
	}
	var files []string
	for f := range a.InitializeFiles {
		files = append(files, f)
	}
	sort.Strings(files)
	add("files initializeCommand uses", files...)
	add("share folders", a.Mounts...)
	add("pass macOS variables to commands", a.ForwardEnv...)
	add("read macOS variables", a.LocalEnv...)
	if a.SSHAgent {
		out = append(out, "use your SSH agent")
	}
	if a.OtherMachines {
		out = append(out, "reach macOS and your other OrbStack machines and containers over the network")
	}
	add("run these commands on macOS (noShims)", a.NoShims...)
	for _, t := range a.Tasks {
		add("add an editor task", string(t))
	}
	add("install editor extensions on macOS", a.Extensions...)
	return out
}

func describe(c config.Command) []string {
	if c.Shell != "" {
		return []string{c.Shell}
	}
	if len(c.Parallel) == 0 {
		return []string{strings.Join(c.Args, " ")}
	}
	var out []string
	for _, p := range c.Parallel {
		out = append(out, describe(p.Command)...)
	}
	return out
}

// QuoteAll quotes values and joins them with commas.
func QuoteAll(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = strconv.QuoteToASCII(v)
	}
	return strings.Join(quoted, ", ")
}
