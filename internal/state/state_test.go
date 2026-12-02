package state

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
)

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

func TestMachineName(t *testing.T) {
	cases := []string{
		"/Users/me/src/dokku",
		"/Users/me/src/My_Project.v2",
		"/Users/me/src/" + strings.Repeat("Very Long Name ", 10),
		"/Users/me/src/___",
	}
	for _, ws := range cases {
		name := MachineName(ws)
		for _, n := range []string{name, BaseName(name)} {
			if len(n) > 63 || !label.MatchString(n) {
				t.Errorf("MachineName(%q) -> %q is not a valid DNS label", ws, n)
			}
		}
		if !strings.HasPrefix(name, Prefix) {
			t.Errorf("missing prefix: %q", name)
		}
	}
	if got := MachineName("/Users/me/src/My_Project.v2"); !strings.HasPrefix(got, "dco-my-project-v2-") {
		t.Errorf("sanitized name = %q", got)
	}
	if MachineName("/a/dokku") == MachineName("/b/dokku") {
		t.Error("different paths with the same basename must get different names")
	}
}

func TestStateRoundTrip(t *testing.T) {
	d := ForMachine(t.TempDir(), "dco-x-abcdef")
	s, err := d.Load()
	if err != nil || s.PostCreateDone {
		t.Fatalf("empty load = %+v, %v", s, err)
	}
	s.PostCreateDone = true
	s.FeatureEnv = []FeatureEnv{{ID: "f", Env: config.OrderedEnv{{Key: "Z", Value: "1"}, {Key: "A", Value: "${Z}"}}}}
	if err := d.Save(s); err != nil {
		t.Fatal(err)
	}
	got, err := d.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.PostCreateDone || strings.Join(got.FeatureEnv[0].Env.Keys(), ",") != "Z,A" {
		t.Errorf("round trip = %+v", got)
	}
}

func TestHashInputs(t *testing.T) {
	ws := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(ws, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".devcontainer/orbstack/devcontainer.json", "{}")
	write(".devcontainer/orbstack/extra.txt", "x")
	write(".devcontainer/orbstack/sub/ignored.txt", "x")
	write(".devcontainer/bin/setup", "#!/bin/sh")
	write(".devcontainer/bin/other-helper", "#!/bin/sh")

	cfg := &config.Config{
		Path:            filepath.Join(ws, ".devcontainer/orbstack/devcontainer.json"),
		WorkspaceFolder: ws,
		OnCreateCommand: config.Command{Shell: ".devcontainer/bin/setup --flag"},
	}
	files, err := HashInputs(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var rels []string
	for _, f := range files {
		r, _ := filepath.Rel(ws, f)
		rels = append(rels, r)
	}
	want := ".devcontainer/bin/setup,.devcontainer/orbstack/devcontainer.json,.devcontainer/orbstack/extra.txt"
	if strings.Join(rels, ",") != want {
		t.Errorf("inputs = %v, want %s", rels, want)
	}

	h1, _ := Hash(cfg)
	write(".devcontainer/bin/other-helper", "changed")
	if h2, _ := Hash(cfg); h1 != h2 {
		t.Error("editing an unreferenced helper must not change the hash")
	}
	write(".devcontainer/bin/setup", "changed")
	if h3, _ := Hash(cfg); h1 == h3 {
		t.Error("editing the onCreateCommand script must change the hash")
	}
}

func TestIndexRoundTrip(t *testing.T) {
	root := t.TempDir()
	idx, err := LoadIndex(root)
	if err != nil || len(idx) != 0 {
		t.Fatalf("empty index = %v, %v", idx, err)
	}
	idx["/ws"] = "dco-ws-123456"
	if err := SaveIndex(root, idx); err != nil {
		t.Fatal(err)
	}
	got, _ := LoadIndex(root)
	if got["/ws"] != "dco-ws-123456" {
		t.Errorf("index = %v", got)
	}
}
