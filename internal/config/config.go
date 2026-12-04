// Package config loads and validates devcontainer.json files for the
// OrbStack runner.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tailscale/hujson"
)

// DefaultShimDirs are scanned for commands to shim when the config doesn't
// set customizations.orbstack.shimDirs. "~" is the remote user's home.
var DefaultShimDirs = []string{"/usr/local/bin", "/usr/local/go/bin", "~/go/bin", "~/.cargo/bin", "~/.local/bin"}

// IgnoredKeys are container-only keys that have no meaning in a machine.
var IgnoredKeys = []string{
	"image", "build", "dockerFile", "runArgs", "mounts", "workspaceMount",
	"workspaceFolder", "overrideCommand", "appPort", "dockerComposeFile",
}

// Orbstack holds customizations.orbstack.
type Orbstack struct {
	Distro     string            `json:"distro"`
	Arch       string            `json:"arch"`
	CPUs       json.Number       `json:"cpus"`
	Memory     string            `json:"memory"`
	Disk       string            `json:"disk"`
	HTTPPort   json.Number       `json:"httpPort"`
	HTTPSPort  json.Number       `json:"httpsPort"`
	ShimDirs   []string          `json:"shimDirs"`
	Shims      []string          `json:"shims"`
	NoShims    []string          `json:"noShims"`
	ForwardEnv []string          `json:"forwardEnv"`
	Tasks      []json.RawMessage `json:"tasks"`
	Editor     string            `json:"editor"`

	// Isolated asks for a machine that only sees the repo and Mounts. It's nil
	// when the config doesn't say.
	Isolated *bool `json:"isolated"`
	// IsolateNetwork blocks other machines and containers. Default: true.
	IsolateNetwork *bool `json:"isolateNetwork"`
	// ForwardSSHAgent makes the macOS SSH agent available.
	ForwardSSHAgent bool `json:"forwardSSHAgent"`
	// Mounts are extra folders to share, as SOURCE[:DEST].
	Mounts []string `json:"mounts"`
}

// BlocksNetwork reports whether an isolated machine is cut off from other
// machines and containers.
func (o Orbstack) BlocksNetwork() bool { return o.IsolateNetwork == nil || *o.IsolateNetwork }

// VSCode holds customizations.vscode.
type VSCode struct {
	Extensions []string `json:"extensions"`
}

// Customizations holds the customizations block.
type Customizations struct {
	Orbstack Orbstack `json:"orbstack"`
	VSCode   VSCode   `json:"vscode"`
}

// Feature is one entry of the features map.
type Feature struct {
	ID      string
	Options map[string]any
}

// Config is a parsed devcontainer.json.
type Config struct {
	// Path is the absolute path of the config file.
	Path string `json:"-"`
	// WorkspaceFolder is the absolute path of the repo on macOS.
	WorkspaceFolder string `json:"-"`
	// Features in the order they were written.
	Features []Feature `json:"-"`
	// Warnings collected while loading.
	Warnings []string `json:"-"`
	// LocalEnv names the macOS variables that ${localEnv:NAME} read.
	LocalEnv []string `json:"-"`
	// RawInitializeCommand is initializeCommand before substitution, so it can
	// be saved without writing macOS variable values to disk.
	RawInitializeCommand Command `json:"-"`

	Name                 string         `json:"name"`
	ContainerEnv         OrderedEnv     `json:"containerEnv"`
	RemoteEnv            OrderedEnv     `json:"remoteEnv"`
	RemoteUser           string         `json:"remoteUser"`
	InitializeCommand    Command        `json:"initializeCommand"`
	OnCreateCommand      Command        `json:"onCreateCommand"`
	UpdateContentCommand Command        `json:"updateContentCommand"`
	PostCreateCommand    Command        `json:"postCreateCommand"`
	PostStartCommand     Command        `json:"postStartCommand"`
	PostAttachCommand    Command        `json:"postAttachCommand"`
	ForwardPorts         []any          `json:"forwardPorts"`
	Customizations       Customizations `json:"customizations"`
}

// OrbstackConfig is the preferred config location. It is deliberately not
// named devcontainer.json: Dev Containers tooling (VS Code, Cursor) treats
// every .devcontainer/<folder>/devcontainer.json as a container config and
// fails on one without an image.
var OrbstackConfig = filepath.Join(".devcontainer", "orbstack", "orbstack.json")

// Find returns the config file to use for a workspace, following the lookup
// order: an explicit path, then .devcontainer/orbstack/orbstack.json, then
// .devcontainer/devcontainer.json.
func Find(workspace, explicit string) (string, error) {
	if explicit != "" {
		p := explicit
		if !filepath.IsAbs(p) {
			p = filepath.Join(workspace, p)
		}
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("config %s: %w", p, err)
		}
		return p, nil
	}
	for _, rel := range []string{
		OrbstackConfig,
		filepath.Join(".devcontainer", "devcontainer.json"),
	} {
		p := filepath.Join(workspace, rel)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("no config found in %s (looked for %s and .devcontainer/devcontainer.json)", workspace, OrbstackConfig)
}

// Load reads, parses, substitutes and validates a config file.
func Load(workspace, path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(workspace, path, raw, os.LookupEnv)
}

// Parse parses config bytes. lookupEnv resolves ${localEnv:X}.
func Parse(workspace, path string, raw []byte, lookupEnv func(string) (string, bool)) (*Config, error) {
	std, err := hujson.Standardize(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	cfg := &Config{Path: path, WorkspaceFolder: workspace}
	if err := json.Unmarshal(std, cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal(std, &top); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, k := range IgnoredKeys {
		if _, ok := top[k]; ok {
			cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("%q is not supported in OrbStack machines and is ignored", k))
		}
	}
	if rawFeatures, ok := top["features"]; ok {
		features, err := parseFeatures(rawFeatures)
		if err != nil {
			return nil, fmt.Errorf("%s: features: %w", path, err)
		}
		cfg.Features = features
	}

	cfg.substitute(lookupEnv)
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func parseFeatures(data []byte) ([]Feature, error) {
	keys, err := orderedKeys(data)
	if err != nil {
		return nil, err
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	var out []Feature
	for _, id := range keys {
		f := Feature{ID: id, Options: map[string]any{}}
		v := obj[id]
		var s string
		var b bool
		switch {
		case json.Unmarshal(v, &f.Options) == nil:
		case json.Unmarshal(v, &s) == nil:
			f.Options = map[string]any{"version": s}
		case json.Unmarshal(v, &b) == nil:
		default:
			return nil, fmt.Errorf("%s: options must be an object, string or boolean", id)
		}
		if f.Options == nil {
			f.Options = map[string]any{}
		}
		out = append(out, f)
	}
	return out, nil
}

func (c *Config) validate() error {
	var errs []error
	if c.Customizations.Orbstack.Distro == "" {
		errs = append(errs, fmt.Errorf(
			"%s: customizations.orbstack.distro is required (e.g. \"ubuntu:noble\"); "+
				"put OrbStack settings in %s", c.Path, OrbstackConfig))
	} else if strings.HasPrefix(c.Customizations.Orbstack.Distro, "-") {
		errs = append(errs, fmt.Errorf("%s: invalid distro %q", c.Path, c.Customizations.Orbstack.Distro))
	}
	for _, name := range c.Customizations.Orbstack.ForwardEnv {
		if _, ok := c.ContainerEnv.Get(name); ok {
			errs = append(errs, fmt.Errorf("%s: %q is in both forwardEnv and containerEnv", c.Path, name))
		}
		if _, ok := c.RemoteEnv.Get(name); ok {
			errs = append(errs, fmt.Errorf("%s: %q is in both forwardEnv and remoteEnv", c.Path, name))
		}
	}
	return errors.Join(errs...)
}

var localVarRe = regexp.MustCompile(`\$\{(localWorkspaceFolder|localWorkspaceFolderBasename|localEnv:[^}]*)\}`)

// SubstituteLocal replaces ${localWorkspaceFolder},
// ${localWorkspaceFolderBasename} and ${localEnv:NAME[:default]} in s.
// ${containerEnv:X} is left alone for the environment file to resolve.
func SubstituteLocal(s, workspace string, lookupEnv func(string) (string, bool)) string {
	return localVarRe.ReplaceAllStringFunc(s, func(m string) string {
		inner := m[2 : len(m)-1]
		switch {
		case inner == "localWorkspaceFolder":
			return workspace
		case inner == "localWorkspaceFolderBasename":
			return filepath.Base(workspace)
		default:
			rest := strings.TrimPrefix(inner, "localEnv:")
			name, def, _ := strings.Cut(rest, ":")
			if v, ok := lookupEnv(name); ok {
				return v
			}
			return def
		}
	})
}

func (c *Config) substitute(lookupEnv func(string) (string, bool)) {
	used := map[string]bool{}
	lookup := func(name string) (string, bool) {
		if !used[name] {
			used[name] = true
			c.LocalEnv = append(c.LocalEnv, name)
		}
		return lookupEnv(name)
	}
	sub := func(s string) string { return SubstituteLocal(s, c.WorkspaceFolder, lookup) }
	c.RawInitializeCommand = c.InitializeCommand
	for i := range c.ContainerEnv {
		c.ContainerEnv[i].Value = sub(c.ContainerEnv[i].Value)
	}
	for i := range c.RemoteEnv {
		c.RemoteEnv[i].Value = sub(c.RemoteEnv[i].Value)
	}
	c.InitializeCommand = c.InitializeCommand.Map(sub)
	c.OnCreateCommand = c.OnCreateCommand.Map(sub)
	c.UpdateContentCommand = c.UpdateContentCommand.Map(sub)
	c.PostCreateCommand = c.PostCreateCommand.Map(sub)
	c.PostStartCommand = c.PostStartCommand.Map(sub)
	c.PostAttachCommand = c.PostAttachCommand.Map(sub)
	for i, m := range c.Customizations.Orbstack.Mounts {
		c.Customizations.Orbstack.Mounts[i] = sub(m)
	}
	sort.Strings(c.LocalEnv)
}

// ShimDirs returns the configured or default shim directories.
func (c *Config) ShimDirs() []string {
	if len(c.Customizations.Orbstack.ShimDirs) > 0 {
		return c.Customizations.Orbstack.ShimDirs
	}
	return DefaultShimDirs
}

// ForwardPortsSummary returns the forwardPorts entries as strings.
func (c *Config) ForwardPortsSummary() []string {
	var out []string
	for _, p := range c.ForwardPorts {
		out = append(out, fmt.Sprint(p))
	}
	sort.Strings(out)
	return out
}
