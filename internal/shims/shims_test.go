package shims

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelect(t *testing.T) {
	got := Select(
		[]string{"go", "gofmt", "git", "bash", "go", "", "has space", "dlv"},
		[]string{"make", "dokku"},
		[]string{"dlv"},
	)
	if strings.Join(got, ",") != "dokku,go,gofmt,make" {
		t.Errorf("Select = %v", got)
	}
}

func TestScanScript(t *testing.T) {
	s := ScanScript([]string{"/usr/local/bin", "~/go/bin", "/opt/orbstack-guest/bin", "/it's"})
	for _, want := range []string{`'/usr/local/bin'`, `"$HOME"'/go/bin'`, `'/it'\''s'`} {
		if !strings.Contains(s, want) {
			t.Errorf("scan script missing %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, "orbstack-guest") {
		t.Errorf("scan script must skip /opt/orbstack-guest:\n%s", s)
	}
}

// fakeOrb writes an `orb` that prints ORBENV, then each argument on its own
// line, so the shim's exact argv can be checked.
func fakeOrb(t *testing.T) string {
	dir := t.TempDir()
	script := "#!/bin/bash\necho \"ORBENV=$ORBENV\"\nfor a in \"$@\"; do echo \"[$a]\"; done\n"
	if err := os.WriteFile(filepath.Join(dir, "orb"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestShimArgv(t *testing.T) {
	fake := fakeOrb(t)
	bin := filepath.Join(t.TempDir(), "bin")
	target := Target{Machine: "dco-x-123456", User: "root", ForwardEnv: []string{"TOKEN", "USER2"}}
	if err := Write(bin, target, []string{"make"}); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	cmd := exec.Command(filepath.Join(bin, "make"), "a b", "c'd", `$HOME`)
	cmd.Dir = work
	cmd.Env = []string{"PATH=" + fake + ":/usr/bin:/bin", "PWD=" + work}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"ORBENV=TOKEN:USER2",
		"[-m]", "[dco-x-123456]", "[-u]", "[root]", "[-w]", "[" + work + "]",
		"[bash]", "[-lc]", `[exec "$0" "$@"]`, "[make]", "[a b]", "[c'd]", "[$HOME]",
	}, "\n") + "\n"
	if string(out) != want {
		t.Errorf("argv:\n%s\nwant:\n%s", out, want)
	}
}

func TestOrbShArgvAndDefaultUser(t *testing.T) {
	fake := fakeOrb(t)
	bin := filepath.Join(t.TempDir(), "bin")
	if err := Write(bin, Target{Machine: "m"}, nil); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(bin, OrbSh), "-c", "make test")
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=" + fake + ":/usr/bin:/bin", "PWD=/"}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	want := "ORBENV=\n[-m]\n[m]\n[-w]\n[/]\n[bash]\n[-l]\n[-c]\n[make test]\n"
	if string(out) != want {
		t.Errorf("argv:\n%s\nwant:\n%s", out, want)
	}
}

func TestWriteReplacesOldShims(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	if err := Write(bin, Target{Machine: "m"}, []string{"old"}); err != nil {
		t.Fatal(err)
	}
	if err := Write(bin, Target{Machine: "m"}, []string{"new"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(bin, "old")); !os.IsNotExist(err) {
		t.Error("old shim should be removed")
	}
	if _, err := os.Stat(filepath.Join(bin, "new")); err != nil {
		t.Error("new shim missing")
	}
}

func TestIsolatedShimNeedsSharedFolder(t *testing.T) {
	fake := fakeOrb(t)
	bin := filepath.Join(t.TempDir(), "bin")
	shared, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(bin, Target{Machine: "m", Folders: []string{shared}}, []string{"make"}); err != nil {
		t.Fatal(err)
	}
	run := func(dir string) (string, error) {
		cmd := exec.Command(filepath.Join(bin, "make"))
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + fake + ":/usr/bin:/bin"}
		out, err := cmd.Output()
		return string(out), err
	}
	if out, err := run(shared); err != nil || !strings.Contains(out, "["+shared+"]") {
		t.Errorf("in a shared folder: %v\n%s", err, out)
	}
	// A folder that only starts with the same text isn't shared.
	for _, dir := range []string{t.TempDir(), shared + "-other"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := run(dir); err == nil || out != "" {
			t.Errorf("in %s the command must not reach orb, which would run it in /: %v\n%s", dir, err, out)
		}
	}
}
