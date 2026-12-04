// Package editor writes the generated .code-workspace and launches editors
// with the shims first on PATH.
package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/josegonzalez/devcontainer-orbstack/internal/shims"
)

// Supported lists editor CLI names in the order used when picking a default.
var Supported = []string{"cursor", "code", "zed", "windsurf", "codium"}

var defaultOrder = []string{"cursor", "code", "zed"}

// IsVSCodeFamily reports whether the editor reads .code-workspace files.
func IsVSCodeFamily(name string) bool {
	switch name {
	case "code", "cursor", "windsurf", "codium":
		return true
	}
	return false
}

// Choose picks the editor: the flag, then the config, then $DCO_EDITOR,
// then the first CLI found among cursor, code and zed.
func Choose(flag, configured string, lookPath func(string) (string, error)) (string, error) {
	for _, name := range []string{flag, configured, os.Getenv("DCO_EDITOR")} {
		if name == "" {
			continue
		}
		if !isSupported(name) {
			return "", fmt.Errorf("unsupported editor %q (supported: %s)", name, strings.Join(Supported, ", "))
		}
		return name, nil
	}
	for _, name := range defaultOrder {
		if _, err := lookPath(name); err == nil {
			return name, nil
		}
	}
	return "", fmt.Errorf("no editor CLI found on PATH (looked for %s); pass --editor", strings.Join(defaultOrder, ", "))
}

func isSupported(name string) bool {
	for _, s := range Supported {
		if s == name {
			return true
		}
	}
	return false
}

// WorkspaceInput is what goes into the generated .code-workspace.
type WorkspaceInput struct {
	Folder     string
	BinDir     string
	Tasks      []json.RawMessage
	Extensions []string
}

type workspaceFile struct {
	Folders    []map[string]string `json:"folders"`
	Settings   map[string]any      `json:"settings"`
	Tasks      map[string]any      `json:"tasks"`
	Extensions map[string][]string `json:"extensions,omitempty"`
}

// Workspace returns the .code-workspace contents.
func Workspace(in WorkspaceInput) ([]byte, error) {
	tasks := []any{map[string]any{
		"label":          "Run in machine: uname -a",
		"type":           "shell",
		"command":        "uname -a",
		"problemMatcher": []any{},
	}}
	for _, t := range in.Tasks {
		tasks = append(tasks, t)
	}
	ws := workspaceFile{
		Folders: []map[string]string{{"path": in.Folder}},
		Settings: map[string]any{
			"terminal.integrated.env.osx": map[string]string{
				"PATH":      in.BinDir + ":${env:PATH}",
				"DCO_SHIMS": in.BinDir,
			},
			"terminal.integrated.profiles.osx": map[string]any{
				"OrbStack machine": map[string]any{"path": filepath.Join(in.BinDir, shims.OrbSh), "icon": "vm"},
			},
			"terminal.integrated.defaultProfile.osx":    "OrbStack machine",
			"terminal.integrated.automationProfile.osx": map[string]string{"path": filepath.Join(in.BinDir, shims.OrbSh)},
			// The repo may also have a Docker devcontainer.json; don't offer to
			// reopen in it while the OrbStack machine is in use.
			"dev.containers.showReopenInContainerPrompt": false,
		},
		Tasks: map[string]any{"version": "2.0.0", "tasks": tasks},
	}
	if len(in.Extensions) > 0 {
		ws.Extensions = map[string][]string{"recommendations": in.Extensions}
	}
	out, err := json.MarshalIndent(ws, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// LaunchInput describes an editor launch.
type LaunchInput struct {
	Editor        string
	Folder        string
	WorkspaceFile string
	BinDir        string
	Extensions    []string
	Stdout        io.Writer
	Stderr        io.Writer
}

// Env returns the process environment with binDir first on PATH.
func Env(binDir string) []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		if !strings.HasPrefix(e, "PATH=") {
			out = append(out, e)
		}
	}
	return append(out, "PATH="+binDir+":"+os.Getenv("PATH"), "DCO_SHIMS="+binDir)
}

// userRe keeps a user name from adding to the SSH destination.
var userRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// RemoteArgs returns the arguments that open folder in a machine over
// Remote-SSH, through OrbStack's SSH server.
func RemoteArgs(editor, machine, user, folder string) ([]string, error) {
	if !IsVSCodeFamily(editor) {
		return nil, fmt.Errorf("--remote needs a VS Code-family editor (code, cursor, windsurf, codium), not %q", editor)
	}
	host := machine + "@orb"
	if user != "" {
		if !userRe.MatchString(user) {
			return nil, fmt.Errorf("remoteUser %q can't be used over SSH", user)
		}
		host = user + "@" + host
	}
	// The trailing slash marks a folder, even if its name has a dot.
	return []string{"--remote", "ssh-remote+" + host, folder + "/"}, nil
}

// LaunchRemote opens the editor with arguments from RemoteArgs.
func LaunchRemote(ctx context.Context, editor string, args []string, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, editor, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", editor, strings.Join(args, " "), err)
	}
	return nil
}

// Launch installs extensions (VS Code family only) and opens the editor.
func Launch(ctx context.Context, in LaunchInput) error {
	env := Env(in.BinDir)
	if IsVSCodeFamily(in.Editor) {
		for _, ext := range in.Extensions {
			cmd := exec.CommandContext(ctx, in.Editor, "--install-extension", ext)
			cmd.Env = env
			cmd.Stdout = in.Stdout
			cmd.Stderr = in.Stderr
			if err := cmd.Run(); err != nil {
				fmt.Fprintf(in.Stderr, "warning: installing extension %s in %s failed: %v\n", ext, in.Editor, err)
			}
		}
	}
	var args []string
	if IsVSCodeFamily(in.Editor) {
		args = []string{in.WorkspaceFile}
	} else {
		args = []string{"-n", in.Folder}
	}
	cmd := exec.CommandContext(ctx, in.Editor, args...)
	cmd.Env = env
	cmd.Stdout = in.Stdout
	cmd.Stderr = in.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", in.Editor, strings.Join(args, " "), err)
	}
	return nil
}
