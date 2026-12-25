package runner

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
	"github.com/josegonzalez/devcontainer-orbstack/internal/isolation"
	"github.com/josegonzalez/devcontainer-orbstack/internal/orb"
)

// fakeOrb stands in for orb. Each machine is a file holding "true" or "false"
// for isolated, and every call is logged.
const fakeOrb = `#!/bin/bash
echo "$*" >> "$FAKE/log"
case "$1" in
version) echo "Version: ${FAKE_VERSION:-2.3.1} (0)" ;;
info)
  [ -f "$FAKE/m/$2" ] || { echo "machine not found" >&2; exit 1; }
  echo "{\"record\": {\"state\": \"running\", \"config\": {\"isolated\": $(cat "$FAKE/m/$2")}}}" ;;
create)
  iso=false; for a in "$@"; do [ "$a" = --isolated ] && iso=true; done
  echo $iso > "$FAKE/m/${!#}" ;;
clone) cp "$FAKE/m/$2" "$FAKE/m/$3" ;;
delete) rm -f "$FAKE/m/$3" ;;
-m)
  case "$*" in
  *is-system-running*) echo running ;;
  *"find -L"*) cat "$FAKE/commands" ;;
  *) [ -t 0 ] || cat > /dev/null ;;
  esac ;;
esac
`

type harness struct {
	*Runner
	t     *testing.T
	fake  string
	ws    string
	asked []string
	// answer is what Confirm returns; noTerminal makes it fail instead.
	answer     bool
	noTerminal bool
}

func newHarness(t *testing.T, orbstack string) *harness {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, fake: filepath.Join(dir, "fake"), ws: filepath.Join(dir, "repo"), answer: true}
	for _, d := range []string{filepath.Join(h.fake, "m"), h.ws} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(h.fake, "orb")
	if err := os.WriteFile(bin, []byte(fakeOrb), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE", h.fake)
	h.commands("make")
	h.config(orbstack)
	h.Runner = &Runner{
		Orb:    &orb.Client{Bin: bin, Stdout: io.Discard, Stderr: io.Discard},
		Root:   filepath.Join(dir, "cache"),
		Stdout: io.Discard, Stderr: io.Discard,
		Confirm: func(_ context.Context, prompt string) (bool, error) {
			if h.noTerminal {
				return false, errNoTerminal
			}
			h.asked = append(h.asked, prompt)
			return h.answer, nil
		},
	}
	return h
}

func (h *harness) commands(names ...string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.fake, "commands"), []byte(strings.Join(names, "\n")+"\n"), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

// config writes the repo's config with extra customizations.orbstack keys.
func (h *harness) config(orbstack string) {
	h.t.Helper()
	path := filepath.Join(h.ws, config.OrbstackConfig)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.t.Fatal(err)
	}
	body := `{"customizations": {"orbstack": {"distro": "ubuntu"` + orbstack + `}}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) load(isolated ...bool) *Workspace {
	h.t.Helper()
	ws, err := h.Load(h.ws, "")
	if err != nil {
		h.t.Fatal(err)
	}
	if len(isolated) > 0 {
		ws.IsolatedFlag = &isolated[0]
	}
	return ws
}

func (h *harness) must(err error) {
	h.t.Helper()
	if err != nil {
		h.t.Fatal(err)
	}
}

// calls returns the logged orb calls that start with prefix, and clears the
// log.
func (h *harness) calls(prefix string) []string {
	h.t.Helper()
	raw, _ := os.ReadFile(filepath.Join(h.fake, "log"))
	_ = os.Remove(filepath.Join(h.fake, "log"))
	var out []string
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(l, prefix) {
			out = append(out, l)
		}
	}
	return out
}

func (h *harness) saved() *isolation.Entry {
	h.t.Helper()
	s, err := isolation.Load(h.Root)
	h.must(err)
	return s[h.ws]
}

func (h *harness) hasShim(name string) bool {
	_, err := os.Stat(filepath.Join(h.load().Dir.BinDir(), name))
	return err == nil
}

func TestNormalModeIsUnchanged(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, `, "forwardEnv": ["TOKEN"]`)
	h.noTerminal = true
	ws := h.load()
	h.must(h.Up(ctx, ws))
	if got := h.calls("create"); len(got) != 1 || got[0] != "create ubuntu "+ws.Machine {
		t.Errorf("create = %q", got)
	}
	if h.saved() != nil {
		t.Error("normal mode should save nothing")
	}
	st, err := ws.Dir.Load()
	h.must(err)
	if strings.Contains(st.ConfigHash, "isolated") {
		t.Errorf("normal config hash = %s", st.ConfigHash)
	}
}

func TestIsolatedCreateAndClone(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, `, "isolated": true`)
	ws := h.load()
	h.must(h.Up(ctx, ws))
	want := "create --isolated --isolate-network --mount " + h.ws + ":" + h.ws + " ubuntu " + ws.Machine
	if got := h.calls("create"); len(got) != 1 || got[0] != want {
		t.Errorf("create = %q, want %q", got, want)
	}

	h.must(h.Rebuild(ctx, h.load(), false))
	mounts := "config set machine." + ws.Machine + ".mounts " + h.ws + ":" + h.ws
	log := strings.Join(h.calls(""), "\n")
	set, start := strings.Index(log, mounts), strings.Index(log, "start "+ws.Machine)
	if set < 0 || start < set {
		t.Errorf("a clone's mounts should be set before it starts:\n%s", log)
	}
}

func TestOldOrbStackWarnsAboutNetworkIsolation(t *testing.T) {
	for _, tc := range []struct {
		name, version, orbstack string
		want                    bool
	}{
		{"old", "2.2.5", `, "isolated": true`, true},
		{"new", "2.3.0", `, "isolated": true`, false},
		{"old without isolateNetwork", "2.2.5", `, "isolated": true, "isolateNetwork": false`, false},
		{"old normal machine", "2.2.5", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.orbstack)
			t.Setenv("FAKE_VERSION", tc.version)
			var stderr strings.Builder
			h.Stderr = &stderr
			h.must(h.Up(context.Background(), h.load()))
			if got := strings.Contains(stderr.String(), "isolateNetwork needs OrbStack 2.3.0"); got != tc.want {
				t.Errorf("warned = %t, want %t:\n%s", got, tc.want, stderr.String())
			}
		})
	}
}

func TestConfigEditCannotTurnIsolationOff(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, `, "isolated": true`)
	h.must(h.Up(ctx, h.load()))
	h.config(`, "isolated": false`)
	h.must(h.Rebuild(ctx, h.load(), true)) // --no-cache also deletes the state directory
	h.must(h.Down(ctx, h.load(), true))
	h.calls("")
	h.must(h.Up(ctx, h.load()))
	if got := h.calls("create"); len(got) != 1 || !strings.Contains(got[0], "--isolated") {
		t.Errorf("create = %q, want an isolated machine", got)
	}
}

func TestSwitchingModesNeedsRebuild(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, "")
	h.must(h.Up(ctx, h.load()))
	if err := h.Up(ctx, h.load(true)); err == nil || !strings.Contains(err.Error(), "rebuild --isolated=true") {
		t.Fatalf("up --isolated on a normal machine = %v", err)
	}
	if h.saved() != nil {
		t.Error("a refused switch must not be saved")
	}

	h.calls("")
	h.must(h.Rebuild(ctx, h.load(true), false))
	if got := h.calls("create"); len(got) != 1 {
		t.Errorf("switching should build from scratch, not clone the normal base: %q", got)
	}
	if err := h.Up(ctx, h.load(false)); err == nil {
		t.Error("up --isolated=false on an isolated machine should fail")
	}
	if !h.saved().Isolated {
		t.Error("a refused switch must leave isolation on")
	}
	h.must(h.Rebuild(ctx, h.load(false), false))
	if got := h.calls("create"); len(got) != 1 || strings.Contains(got[0], "--isolated") {
		t.Errorf("create = %q, want a normal machine", got)
	}
	if h.saved().Isolated {
		t.Error("isolation should be off after rebuild --isolated=false")
	}
}

func TestAccessApproval(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, `, "isolated": true, "forwardEnv": ["TOKEN"]`)

	h.noTerminal = true
	if err := h.Up(ctx, h.load()); err == nil || !strings.Contains(err.Error(), "TOKEN") {
		t.Fatalf("up without a terminal = %v", err)
	}
	h.noTerminal, h.answer = false, false
	if err := h.Up(ctx, h.load()); err == nil {
		t.Fatal("up should fail when access is declined")
	}
	if got := h.calls("create"); len(got) != 0 {
		t.Errorf("nothing should be created before approval: %q", got)
	}

	h.answer = true
	h.must(h.Up(ctx, h.load()))
	h.asked = nil
	h.must(h.Up(ctx, h.load()))
	h.must(h.Exec(ctx, h.load(), []string{"true"}))
	if len(h.asked) != 0 {
		t.Errorf("an unchanged config shouldn't ask again: %q", h.asked)
	}

	h.config(`, "isolated": true, "forwardEnv": ["TOKEN", "AWS_SECRET_ACCESS_KEY"]`)
	h.answer = false
	h.calls("")
	if err := h.Exec(ctx, h.load(), []string{"env"}); err == nil {
		t.Error("exec must not forward variables that weren't approved")
	}
	if err := h.Rebuild(ctx, h.load(), true); err == nil {
		t.Error("rebuild should fail when access is declined")
	}
	if got := h.calls("delete"); len(got) != 0 {
		t.Errorf("rebuild must ask before deleting anything: %q", got)
	}
}

func TestShimApproval(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, `, "isolated": true`)
	h.must(h.Up(ctx, h.load()))
	if !h.hasShim("make") {
		t.Fatal("approved command should have a shim")
	}

	h.commands("mise") // make was deleted in the machine
	h.answer = false
	h.must(h.Up(ctx, h.load()))
	if h.hasShim("mise") || !h.hasShim("make") {
		t.Error("declined commands get no shim, and approved ones keep theirs")
	}

	h.noTerminal = true
	h.must(h.Up(ctx, h.load()))
	if h.hasShim("mise") {
		t.Error("new commands need a terminal to approve them")
	}

	h.noTerminal, h.answer = false, true
	h.config(`, "isolated": true, "noShims": ["make"]`)
	h.must(h.Up(ctx, h.load()))
	if h.hasShim("make") || !h.hasShim("mise") {
		t.Error("noShims should remove an approved shim")
	}
}
