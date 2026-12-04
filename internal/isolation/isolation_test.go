package isolation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
)

// tempDir returns a directory with its symlinks resolved, as workspaces have.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	dir := filepath.Join(parts...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, path, body string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolve(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name       string
		flag       *bool
		saved      *Entry
		machine    bool
		configured *bool
		want       bool
	}{
		{"default", nil, nil, false, nil, false},
		{"config", nil, nil, false, &yes, true},
		{"existing isolated machine beats config", nil, nil, true, &no, true},
		{"saved choice beats config", nil, &Entry{Isolated: true}, false, &no, true},
		{"saved normal choice beats config", nil, &Entry{}, false, &yes, false},
		{"flag beats everything", &no, &Entry{Isolated: true}, true, &yes, false},
	}
	for _, c := range cases {
		if got := Resolve(c.flag, c.saved, c.machine, c.configured); got != c.want {
			t.Errorf("%s: got %t, want %t", c.name, got, c.want)
		}
	}
}

func TestMounts(t *testing.T) {
	dir := tempDir(t)
	home := mkdir(t, dir, "home")
	ws := mkdir(t, home, "repo")
	mkdir(t, home, "real")
	if err := os.Symlink(filepath.Join(home, "real"), filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, "file"), "x")

	got, err := Mounts(ws, []string{"~/link", "~/real:/data"}, home)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		ws + ":" + ws,
		home + "/real:" + home + "/link",
		home + "/real:/data",
	}
	for i, m := range got {
		if m.String() != want[i] {
			t.Errorf("mount %d = %s, want %s", i, m, want[i])
		}
	}
	for _, bad := range []string{"relative", "~/real:rel", "~/real:/", "~/real:/a:ro", "~/re,al", "~/missing", "~/file"} {
		if _, err := Mounts(ws, []string{bad}, home); err == nil {
			t.Errorf("mount %q should be rejected", bad)
		}
	}
	if _, err := Mounts("/Users/me/a,b", nil, home); err == nil {
		t.Error("a workspace path with a comma should be rejected")
	}
}

func TestCheckFolders(t *testing.T) {
	dir := tempDir(t)
	root := mkdir(t, dir, "cache", "dco")
	ws := mkdir(t, dir, "src", "repo")
	other := mkdir(t, dir, "src", "other")
	shared := mkdir(t, dir, "shared")
	mkdir(t, ws, "sub")
	mkdir(t, shared, "sub")
	store := Store{other: {Isolated: true, Folders: []string{other, shared}}}

	check := func(workspace string, s Store, sources ...string) error {
		mounts := []Mount{{Source: workspace, Dest: workspace}}
		for _, src := range sources {
			mounts = append(mounts, Mount{Source: src, Dest: src})
		}
		return CheckFolders(root, workspace, mounts, s)
	}
	if err := check(ws, store, shared); err != nil {
		t.Errorf("sharing the same folder with two machines should work: %v", err)
	}
	for name, err := range map[string]error{
		"folder in the repo":                  check(ws, Store{}, filepath.Join(ws, "sub")),
		"folder around the repo":              check(ws, Store{}, filepath.Join(dir, "src")),
		"repo listed again":                   check(ws, Store{}, ws),
		"folder around the cache root":        check(ws, Store{}, filepath.Join(dir, "cache")),
		"cache root":                          check(ws, Store{}, root),
		"repo around the cache root":          check(dir, Store{}),
		"folder inside another machine's":     check(ws, store, filepath.Join(shared, "sub")),
		"repo inside an isolated repo":        check(mkdir(t, other, "worktree"), store),
		"repo around another isolated repo's": check(filepath.Join(dir, "src"), store),
	} {
		if err == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
}

func TestCheckNormal(t *testing.T) {
	dir := tempDir(t)
	ws := mkdir(t, dir, "repo")
	shared := mkdir(t, dir, "shared")
	store := Store{
		ws:                         {Isolated: true, Folders: []string{ws, shared}},
		filepath.Join(dir, "gone"): {Isolated: true, Folders: []string{dir}},
	}
	for _, planted := range []string{mkdir(t, ws, "sub"), shared, mkdir(t, shared, "sub")} {
		if err := CheckNormal(planted, store); err == nil || !strings.Contains(err.Error(), ws) {
			t.Errorf("%s should be refused and name the isolated repo, got %v", planted, err)
		}
	}
	if err := CheckNormal(mkdir(t, dir, "elsewhere"), store); err != nil {
		t.Errorf("entries for deleted repos should be ignored: %v", err)
	}
	if err := CheckNormal(ws, store); err != nil {
		t.Errorf("a workspace's own entry should be ignored: %v", err)
	}
}

func TestMissingGitDir(t *testing.T) {
	dir := tempDir(t)
	main := mkdir(t, dir, "main")
	gitDir := mkdir(t, main, ".git")
	write(t, filepath.Join(gitDir, "HEAD"), "ref: refs/heads/main\n")
	mkdir(t, gitDir, "objects")
	mkdir(t, gitDir, "refs")
	write(t, filepath.Join(gitDir, "worktrees", "wt", "commondir"), "../..\n")
	wt := mkdir(t, dir, "wt")
	write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(gitDir, "worktrees", "wt")+"\n")

	self := []Mount{{Source: wt, Dest: wt}}
	if got := MissingGitDir(wt, self); got != gitDir {
		t.Errorf("worktree = %q, want %q", got, gitDir)
	}
	if got := MissingGitDir(wt, append(self, Mount{Source: gitDir, Dest: gitDir})); got != "" {
		t.Errorf("shared git dir = %q, want none", got)
	}
	if got := MissingGitDir(main, nil); got != "" {
		t.Errorf("normal checkout = %q, want none", got)
	}
	write(t, filepath.Join(wt, ".git"), "gitdir: "+mkdir(t, dir, "secrets")+"\n")
	if got := MissingGitDir(wt, self); got != "" {
		t.Errorf("a folder that isn't a git directory must not be suggested, got %q", got)
	}
}

// parse loads a config in a new workspace.
func parse(t *testing.T, ws, body string) *config.Config {
	t.Helper()
	path := filepath.Join(ws, config.OrbstackConfig)
	write(t, path, body)
	cfg, err := config.Parse(ws, path, []byte(body), func(string) (string, bool) { return "s3cret", true })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestAccess(t *testing.T) {
	ws := tempDir(t)
	write(t, filepath.Join(ws, "init.sh"), "echo 1")
	body := `{
	  "initializeCommand": "sh ${localWorkspaceFolder}/init.sh ${localEnv:TOKEN}",
	  "customizations": {
	    "orbstack": {"distro": "ubuntu", "isolateNetwork": false, "forwardEnv": ["GH_TOKEN"],
	      "noShims": ["a\u001b[2Kb"], "tasks": [{"label": "<x>", "type": "shell"}]},
	    "vscode": {"extensions": ["golang.go"]}}}`
	mounts := []Mount{{Source: ws, Dest: ws}, {Source: "/a", Dest: "/b"}}
	access := func() *Access {
		t.Helper()
		a, err := NewAccess(parse(t, ws, body), mounts)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	first := access()

	raw, err := json.MarshalIndent(first, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cret") {
		t.Errorf("macOS variable values must not be saved:\n%s", raw)
	}
	var saved Access
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if !access().Equal(&saved) {
		t.Error("an unchanged config should match what was saved")
	}

	summary := strings.Join(first.Summary(), "\n")
	for _, want := range []string{"init.sh", "/a:/b", "GH_TOKEN", "TOKEN", "other OrbStack machines", "golang.go", `\x1b`} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %s:\n%s", want, summary)
		}
	}
	if strings.Contains(summary, "\x1b") {
		t.Error("escape codes must be quoted")
	}

	write(t, filepath.Join(ws, "init.sh"), "echo 2")
	if access().Equal(&saved) {
		t.Error("editing a script initializeCommand runs should need approval again")
	}

	plain, err := NewAccess(parse(t, ws, `{"customizations": {"orbstack": {"distro": "ubuntu"}}}`), mounts[:1])
	if err != nil || len(plain.Summary()) != 0 {
		t.Errorf("a plain config asks for nothing, got %v, %v", plain.Summary(), err)
	}
}

func TestNewAccessRejects(t *testing.T) {
	ws := tempDir(t)
	outside := tempDir(t)
	if err := os.Symlink(outside, filepath.Join(ws, "link")); err != nil {
		t.Fatal(err)
	}
	mounts := []Mount{{Source: ws, Dest: ws}}
	for name, body := range map[string]string{
		"vsix path":       `{"customizations": {"orbstack": {"distro": "u"}, "vscode": {"extensions": ["./x.vsix"]}}}`,
		"vsix name":       `{"customizations": {"orbstack": {"distro": "u"}, "vscode": {"extensions": ["evil.VSIX"]}}}`,
		"flag":            `{"customizations": {"orbstack": {"distro": "u"}, "vscode": {"extensions": ["--user-data-dir=x.y"]}}}`,
		"outside feature": `{"features": {"../../link": {}}, "customizations": {"orbstack": {"distro": "u"}}}`,
	} {
		if _, err := NewAccess(parse(t, ws, body), mounts); err == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
}
