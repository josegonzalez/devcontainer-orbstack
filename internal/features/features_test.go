package features

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
)

func TestOptionEnvName(t *testing.T) {
	cases := map[string]string{"version": "VERSION", "node-gyp": "NODE_GYP", "1x": "_1X", "a.b": "A_B"}
	for in, want := range cases {
		if got := OptionEnvName(in); got != want {
			t.Errorf("OptionEnvName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOptionEnv(t *testing.T) {
	md := Metadata{Options: map[string]Option{
		"version":     {Default: "lts"},
		"installYarn": {Default: true},
		"nothing":     {},
	}}
	got := OptionEnv(md, map[string]any{"version": "20"})
	if strings.Join(got, ",") != "INSTALLYARN=true,VERSION=20" {
		t.Errorf("OptionEnv = %v", got)
	}
}

func TestBaseRef(t *testing.T) {
	cases := map[string]string{
		"ghcr.io/devcontainers/features/node:1":         "ghcr.io/devcontainers/features/node",
		"ghcr.io/devcontainers/features/node":           "ghcr.io/devcontainers/features/node",
		"localhost:5000/x/y:2":                          "localhost:5000/x/y",
		"ghcr.io/devcontainers/features/node@sha256:ab": "ghcr.io/devcontainers/features/node",
	}
	for in, want := range cases {
		if got := BaseRef(in); got != want {
			t.Errorf("BaseRef(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOrder(t *testing.T) {
	fs := []Resolved{
		{Ref: "ghcr.io/x/node:1", Metadata: Metadata{InstallsAfter: []string{"ghcr.io/x/common-utils"}}},
		{Ref: "ghcr.io/x/go:1"},
		{Ref: "ghcr.io/x/common-utils:2"},
	}
	got, err := Order(fs)
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	for _, f := range got {
		refs = append(refs, f.Ref)
	}
	if strings.Join(refs, ",") != "ghcr.io/x/common-utils:2,ghcr.io/x/node:1,ghcr.io/x/go:1" {
		t.Errorf("order = %v", refs)
	}
	cyc := []Resolved{
		{Ref: "a:1", Metadata: Metadata{InstallsAfter: []string{"b"}}},
		{Ref: "b:1", Metadata: Metadata{InstallsAfter: []string{"a"}}},
	}
	if _, err := Order(cyc); err == nil {
		t.Error("expected cycle error")
	}
}

func makeTar(t *testing.T, gz bool, files map[string]string) []byte {
	var buf bytes.Buffer
	var w = &buf
	var tw *tar.Writer
	var gzw *gzip.Writer
	if gz {
		gzw = gzip.NewWriter(w)
		tw = tar.NewWriter(gzw)
	} else {
		tw = tar.NewWriter(w)
	}
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if gzw != nil {
		if err := gzw.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return buf.Bytes()
}

func TestUntar(t *testing.T) {
	for _, gz := range []bool{false, true} {
		dir := t.TempDir()
		data := makeTar(t, gz, map[string]string{"./install.sh": "echo hi", "lib/x.sh": "x"})
		if err := Untar(bytes.NewReader(data), dir); err != nil {
			t.Fatal(err)
		}
		if raw, _ := os.ReadFile(filepath.Join(dir, "install.sh")); string(raw) != "echo hi" {
			t.Errorf("gz=%v install.sh = %q", gz, raw)
		}
		if _, err := os.Stat(filepath.Join(dir, "lib", "x.sh")); err != nil {
			t.Errorf("gz=%v: %v", gz, err)
		}
	}
	bad := makeTar(t, false, map[string]string{"../escape": "x"})
	if err := Untar(bytes.NewReader(bad), t.TempDir()); err == nil {
		t.Error("expected unsafe path error")
	}
}

type fakeFetcher map[string]map[string]string

func (f fakeFetcher) Fetch(_ context.Context, ref, dir string) error {
	for name, body := range f[ref] {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func TestResolve(t *testing.T) {
	configDir := t.TempDir()
	local := filepath.Join(configDir, "local-feature")
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(local, "devcontainer-feature.json"), []byte(`{"id":"local"}`), 0o644)
	_ = os.WriteFile(filepath.Join(local, "install.sh"), []byte("true"), 0o755)

	fetcher := fakeFetcher{
		"ghcr.io/x/node:1": {
			"devcontainer-feature.json": `{"id":"node","containerEnv":{"NVM_DIR":"/nvm","PATH":"/nvm/bin:${PATH}"},"dependsOn":{"ghcr.io/x/missing:1":{}}}`,
			"install.sh":                "true",
		},
	}
	got, warnings, err := Resolve(context.Background(), fetcher, filepath.Join(t.TempDir(), "features"), configDir, []config.Feature{
		{ID: "ghcr.io/x/node:1", Options: map[string]any{"version": "20"}},
		{ID: "./local-feature"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Metadata.ID != "node" || got[1].Metadata.ID != "local" {
		t.Fatalf("resolved = %+v", got)
	}
	if strings.Join(got[0].Metadata.ContainerEnv.Keys(), ",") != "NVM_DIR,PATH" {
		t.Errorf("containerEnv order = %v", got[0].Metadata.ContainerEnv.Keys())
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "missing") {
		t.Errorf("warnings = %v", warnings)
	}
	env := EnvFile(got[0], RemoteUser{Name: "root", Home: "/root"})
	for _, want := range []string{"VERSION='20'", "_REMOTE_USER='root'", "_CONTAINER_USER_HOME='/root'"} {
		if !strings.Contains(env, want) {
			t.Errorf("env file missing %s:\n%s", want, env)
		}
	}
	if _, _, err := Resolve(context.Background(), fetcher, t.TempDir(), configDir, []config.Feature{{ID: "https://example.com/f.tgz"}}); err == nil {
		t.Error("tarball URLs should be rejected")
	}
}

func TestInstallScriptUnpacksTar(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	for name, body := range map[string]string{
		"devcontainer-features.env": "GREETING='a b'\n",
		"install.sh":                "#!/bin/sh\necho \"$GREETING $(cat sub/data) $(cat)\" > '" + out + "'\n",
		"sub/data":                  "nested",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var archive bytes.Buffer
	if err := Tar(dir, &archive); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", InstallScript)
	cmd.Stdin = &archive
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, msg)
	}
	if got, _ := os.ReadFile(out); string(got) != "a b nested \n" {
		t.Errorf("install.sh wrote %q", got)
	}
}
