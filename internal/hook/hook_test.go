package hook

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josegonzalez/devcontainer-orbstack/internal/state"
)

func TestHookInZsh(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not available")
	}
	root := t.TempDir()
	tmp := t.TempDir()
	outer := filepath.Join(tmp, "src", "outer & co")
	inner := filepath.Join(outer, "nested")
	for _, d := range []string{
		filepath.Join(outer, "sub"), inner,
		filepath.Join(root, "dco-outer-111111", "bin"),
		filepath.Join(root, "dco-nested-222222", "bin"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := state.SaveIndex(root, state.Index{outer: "dco-outer-111111", inner: "dco-nested-222222"}); err != nil {
		t.Fatal(err)
	}
	hookFile := filepath.Join(root, FileName)
	if err := os.WriteFile(hookFile, []byte(Render(root)), 0o644); err != nil {
		t.Fatal(err)
	}

	script := `source "$1"
print -r -- "start:${path[1]}"
cd "$2/sub"; print -r -- "outer:${path[1]}"
cd "$3"; print -r -- "inner:${path[1]}"
cd /; print -r -- "away:${path[1]}"
print -r -- "count:${#${(M)path:#*dco-*}}"
`
	cmd := exec.Command("zsh", "-f", "-c", script, "zsh", hookFile, outer, inner)
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + tmp}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("zsh: %v\n%s", err, out)
	}
	want := strings.Join([]string{
		"start:/usr/bin",
		"outer:" + filepath.Join(root, "dco-outer-111111", "bin"),
		"inner:" + filepath.Join(root, "dco-nested-222222", "bin"),
		"away:/usr/bin",
		"count:0",
	}, "\n") + "\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestInstall(t *testing.T) {
	home := t.TempDir()
	hookPath := "/Users/me/.cache/devcontainer-orbstack/hook.zsh"
	files := StartupFiles(home, "")
	if err := os.WriteFile(files[0], []byte("export EDITOR=vim"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := Install(hookPath, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 2 {
		t.Fatalf("changed = %v", changed)
	}
	zshenv, _ := os.ReadFile(files[0])
	if !strings.HasPrefix(string(zshenv), "export EDITOR=vim\n# devcontainer-orbstack") || !strings.HasSuffix(string(zshenv), SourceLine(hookPath)+"\n") {
		t.Errorf(".zshenv = %q", zshenv)
	}
	if changed, _ := Install(hookPath, files); len(changed) != 0 {
		t.Errorf("second install changed %v", changed)
	}
	if got := StartupFiles(home, "/z"); got[0] != "/z/.zshenv" || got[1] != "/z/.zprofile" {
		t.Errorf("ZDOTDIR files = %v", got)
	}
}

func TestHookFallsBackToDCOShims(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not available")
	}
	root := t.TempDir()
	shimDir := t.TempDir()
	hookFile := filepath.Join(root, FileName)
	if err := os.WriteFile(hookFile, []byte(Render(root)), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("zsh", "-f", "-c", `source "$1"; print -r -- ${path[1]}`, "zsh", hookFile)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "DCO_SHIMS=" + shimDir}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("zsh: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != shimDir {
		t.Errorf("first PATH entry = %q, want %q", out, shimDir)
	}
}
