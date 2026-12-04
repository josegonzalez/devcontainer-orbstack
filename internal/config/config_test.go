package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

const sample = `{
  // comments and trailing commas are allowed
  "name": "sample",
  "image": "ignored",
  "containerEnv": {"B": "2", "A": "${localEnv:HOME}/x"},
  "remoteEnv": {"PATH": "/opt/bin:${containerEnv:PATH}"},
  "features": {
    "ghcr.io/devcontainers/features/node:1": {"version": "20"},
    "ghcr.io/devcontainers/features/go:1": "1.22",
    "ghcr.io/example/flag:1": true,
  },
  "initializeCommand": ["mkdir", "-p", "${localWorkspaceFolder}/tmp"],
  "onCreateCommand": "echo create",
  "postCreateCommand": {"one": "echo 1", "two": ["echo", "2"]},
  "customizations": {
    "orbstack": {"distro": "ubuntu:noble", "shims": ["make"], "forwardEnv": ["TOKEN"]},
    "vscode": {"extensions": ["golang.go"]},
  },
}`

func TestParse(t *testing.T) {
	cfg, err := Parse("/ws/repo", "/ws/repo/.devcontainer/devcontainer.json", []byte(sample), env(map[string]string{"HOME": "/Users/me"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.ContainerEnv.Keys(); strings.Join(got, ",") != "B,A" {
		t.Errorf("containerEnv order = %v", got)
	}
	if v, _ := cfg.ContainerEnv.Get("A"); v != "/Users/me/x" {
		t.Errorf("localEnv substitution = %q", v)
	}
	if v, _ := cfg.RemoteEnv.Get("PATH"); v != "/opt/bin:${containerEnv:PATH}" {
		t.Errorf("containerEnv must be left for dco.sh, got %q", v)
	}
	if len(cfg.Features) != 3 || cfg.Features[0].ID != "ghcr.io/devcontainers/features/node:1" {
		t.Fatalf("features = %+v", cfg.Features)
	}
	if cfg.Features[1].Options["version"] != "1.22" {
		t.Errorf("string feature value should become version option: %+v", cfg.Features[1])
	}
	if got := cfg.InitializeCommand.Args; len(got) != 3 || got[2] != "/ws/repo/tmp" {
		t.Errorf("initializeCommand = %v", got)
	}
	if len(cfg.PostCreateCommand.Parallel) != 2 || cfg.PostCreateCommand.Parallel[1].Command.Args[1] != "2" {
		t.Errorf("postCreateCommand = %+v", cfg.PostCreateCommand)
	}
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], `"image"`) {
		t.Errorf("warnings = %v", cfg.Warnings)
	}
}

func TestParseRequiresDistro(t *testing.T) {
	_, err := Parse("/ws", "/ws/.devcontainer/devcontainer.json", []byte(`{"build": {"dockerfile": "Dockerfile"}}`), env(nil))
	if err == nil || !strings.Contains(err.Error(), "customizations.orbstack.distro is required") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsForwardEnvCollision(t *testing.T) {
	raw := `{"containerEnv": {"TOKEN": "x"}, "remoteEnv": {"TOKEN": "y"},
	  "customizations": {"orbstack": {"distro": "ubuntu", "forwardEnv": ["TOKEN"]}}}`
	_, err := Parse("/ws", "/ws/c.json", []byte(raw), env(nil))
	if err == nil || !strings.Contains(err.Error(), "forwardEnv and containerEnv") || !strings.Contains(err.Error(), "forwardEnv and remoteEnv") {
		t.Fatalf("err = %v", err)
	}
}

func TestSubstituteLocalDefault(t *testing.T) {
	got := SubstituteLocal("${localEnv:NOPE:fallback}-${localWorkspaceFolderBasename}", "/a/b", env(nil))
	if got != "fallback-b" {
		t.Errorf("got %q", got)
	}
}

func TestFindOrder(t *testing.T) {
	ws := t.TempDir()
	if _, err := Find(ws, ""); err == nil {
		t.Fatal("expected error with no config")
	}
	plain := filepath.Join(ws, ".devcontainer", "devcontainer.json")
	orbstack := filepath.Join(ws, ".devcontainer", "orbstack", "orbstack.json")
	for _, p := range []string{plain, orbstack} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := Find(ws, ""); got != orbstack {
		t.Errorf("Find = %s, want %s", got, orbstack)
	}
	if got, _ := Find(ws, ".devcontainer/devcontainer.json"); got != plain {
		t.Errorf("explicit Find = %s", got)
	}
}

func TestCommandRoundTrip(t *testing.T) {
	for _, want := range []string{`"make deps"`, `["ln","-s","a b"]`, `{"z":"echo 1","a":["echo","2"]}`} {
		var c Command
		if err := json.Unmarshal([]byte(want), &c); err != nil {
			t.Fatal(err)
		}
		if got, err := json.Marshal(c); err != nil || string(got) != want {
			t.Errorf("round trip = %s, %v; want %s", got, err, want)
		}
	}
}

func TestLocalEnvNames(t *testing.T) {
	cfg, err := Parse("/ws", "/ws/c.json", []byte(`{
	  "remoteEnv": {"A": "${localEnv:TWO}"},
	  "postCreateCommand": "echo ${localEnv:ONE:default} ${localEnv:TWO}",
	  "customizations": {"orbstack": {"distro": "ubuntu", "mounts": ["${localEnv:ONE}/x"]}}}`),
		env(map[string]string{"ONE": "/one"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.LocalEnv, ","); got != "ONE,TWO" {
		t.Errorf("LocalEnv = %s", got)
	}
	if got := cfg.Customizations.Orbstack.Mounts[0]; got != "/one/x" {
		t.Errorf("mount = %s", got)
	}
}

func TestParseRejectsFlagAsDistro(t *testing.T) {
	_, err := Parse("/ws", "/ws/c.json", []byte(`{"customizations": {"orbstack": {"distro": "--user-data=x"}}}`), env(nil))
	if err == nil {
		t.Error("a distro that looks like a flag should be rejected")
	}
}
