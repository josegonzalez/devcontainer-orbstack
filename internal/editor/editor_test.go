package editor

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestWorkspace(t *testing.T) {
	raw, err := Workspace(WorkspaceInput{
		Folder:     "/Users/me/src/dokku",
		BinDir:     "/Users/me/.cache/devcontainer-orbstack/dco-dokku-abc123/bin",
		Tasks:      []json.RawMessage{json.RawMessage(`{"label":"make copyfiles","type":"shell","command":"make copyfiles"}`)},
		Extensions: []string{"golang.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var ws struct {
		Folders  []map[string]string `json:"folders"`
		Settings map[string]json.RawMessage
		Tasks    struct {
			Version string            `json:"version"`
			Tasks   []json.RawMessage `json:"tasks"`
		} `json:"tasks"`
		Extensions struct {
			Recommendations []string `json:"recommendations"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(raw, &ws); err != nil {
		t.Fatal(err)
	}
	if ws.Folders[0]["path"] != "/Users/me/src/dokku" {
		t.Errorf("folders = %v", ws.Folders)
	}
	for _, k := range []string{
		"terminal.integrated.env.osx", "terminal.integrated.profiles.osx",
		"terminal.integrated.defaultProfile.osx", "terminal.integrated.automationProfile.osx",
		"dev.containers.showReopenInContainerPrompt",
	} {
		if _, ok := ws.Settings[k]; !ok {
			t.Errorf("missing setting %s", k)
		}
	}
	if _, ok := ws.Settings["tasks"]; ok {
		t.Error("tasks must be top-level, not a setting")
	}
	var envSetting map[string]string
	_ = json.Unmarshal(ws.Settings["terminal.integrated.env.osx"], &envSetting)
	if envSetting["PATH"] != "/Users/me/.cache/devcontainer-orbstack/dco-dokku-abc123/bin:${env:PATH}" {
		t.Errorf("PATH setting = %q", envSetting["PATH"])
	}
	var profiles map[string]struct {
		Path string   `json:"path"`
		Args []string `json:"args"`
	}
	_ = json.Unmarshal(ws.Settings["terminal.integrated.profiles.osx"], &profiles)
	if profiles["OrbStack machine"].Path != "/Users/me/.cache/devcontainer-orbstack/dco-dokku-abc123/bin/orb-sh" {
		t.Errorf("machine profile = %+v", profiles["OrbStack machine"])
	}
	var def string
	_ = json.Unmarshal(ws.Settings["terminal.integrated.defaultProfile.osx"], &def)
	if def != "OrbStack machine" {
		t.Errorf("default profile = %q", def)
	}
	if ws.Tasks.Version != "2.0.0" || len(ws.Tasks.Tasks) != 2 {
		t.Errorf("tasks = %+v", ws.Tasks)
	}
	if len(ws.Extensions.Recommendations) != 1 {
		t.Errorf("extensions = %+v", ws.Extensions)
	}
}

func TestChoose(t *testing.T) {
	t.Setenv("DCO_EDITOR", "")
	only := func(found ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, f := range found {
				if f == name {
					return "/usr/local/bin/" + name, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	if got, _ := Choose("", "", only("code", "zed")); got != "code" {
		t.Errorf("default = %s", got)
	}
	if got, _ := Choose("", "", only("code", "cursor")); got != "cursor" {
		t.Errorf("cursor should win over code, got %s", got)
	}
	if got, _ := Choose("zed", "code", only()); got != "zed" {
		t.Errorf("flag should win, got %s", got)
	}
	t.Setenv("DCO_EDITOR", "windsurf")
	if got, _ := Choose("", "", only("code")); got != "windsurf" {
		t.Errorf("DCO_EDITOR should win over detection, got %s", got)
	}
	if _, err := Choose("vim", "", only()); err == nil {
		t.Error("unsupported editor should error")
	}
	t.Setenv("DCO_EDITOR", "")
	if _, err := Choose("", "", only()); err == nil {
		t.Error("no editor found should error")
	}
}

func TestRemoteArgs(t *testing.T) {
	got, err := RemoteArgs("cursor", "dco-x-123456", "root", "/Users/me/my.repo")
	if err != nil {
		t.Fatal(err)
	}
	if want := "--remote ssh-remote+root@dco-x-123456@orb /Users/me/my.repo/"; strings.Join(got, " ") != want {
		t.Errorf("args = %q, want %q", got, want)
	}
	if got, _ := RemoteArgs("code", "m", "", "/r"); got[1] != "ssh-remote+m@orb" {
		t.Errorf("default user = %q", got)
	}
	if _, err := RemoteArgs("zed", "m", "", "/r"); err == nil {
		t.Error("zed should be rejected")
	}
	if _, err := RemoteArgs("code", "m", "-oProxyCommand=x", "/r"); err == nil {
		t.Error("a user that could be an ssh option should be rejected")
	}
}
