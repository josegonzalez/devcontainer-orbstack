// Command devcontainer-orbstack runs devcontainer.json environments in
// OrbStack Linux machines instead of Docker containers.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/josegonzalez/devcontainer-orbstack/extension"
	"github.com/josegonzalez/devcontainer-orbstack/internal/runner"
	"github.com/josegonzalez/devcontainer-orbstack/internal/version"
)

const usage = `Usage: devcontainer-orbstack <command> [flags]

Commands:
  up                  Create or start the machine and run lifecycle hooks
  open                Run up, then open the workspace in an editor
  exec [cmd...]       Run a command in the machine (a login shell if none)
  stop                Stop the machine
  down                Delete the machine (keeps the base clone for fast rebuilds)
  rebuild             Delete and recreate the machine from the base clone
  install-extension   Install the editor extension so repos work when opened
                      normally (--editor code|cursor|windsurf|codium,
                      default: every one found)
  shell-hook          Write the zsh hook and print the line to source it
                      (--install adds it to ~/.zshenv and ~/.zprofile)
  version             Print the version

Flags (up, open, exec, stop, down, rebuild):
  --workspace DIR     Workspace folder (default: current directory)
  --config PATH       devcontainer.json to use

Command flags:
  up, open, rebuild --isolated[=false]
                      Use a machine that only sees the repo, or go back to a
                      normal one. Remembered for the workspace
  open --editor code|cursor|windsurf|codium|zed
  open --remote       Open over Remote-SSH, so extensions run in the machine
  down --purge        Also delete the base clone and cached state
  rebuild --no-cache  Recreate from scratch instead of the base clone
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(os.Args) > 1 && os.Args[1] == "exec" {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(usage)
		return nil
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Println(version.String())
		return nil
	}
	cmd, rest := args[0], args[1:]
	if cmd == "extension-vsix" {
		return writeVSIX(rest)
	}
	r, err := runner.New()
	if err != nil {
		return err
	}
	if cmd == "install-extension" {
		efs := flag.NewFlagSet(cmd, flag.ContinueOnError)
		editorName := efs.String("editor", "", "editor to install into (default: every one found)")
		if err := efs.Parse(rest); err != nil {
			return err
		}
		return r.InstallExtension(ctx, *editorName)
	}
	if cmd == "shell-hook" {
		hfs := flag.NewFlagSet(cmd, flag.ContinueOnError)
		install := hfs.Bool("install", false, "add the hook to ~/.zshenv and ~/.zprofile")
		if err := hfs.Parse(rest); err != nil {
			return err
		}
		return r.ShellHook(*install)
	}

	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	workspace := fs.String("workspace", ".", "workspace folder")
	configPath := fs.String("config", "", "devcontainer.json to use")
	editorName := fs.String("editor", "", "editor to open")
	purge := fs.Bool("purge", false, "also delete the base clone and state")
	noCache := fs.Bool("no-cache", false, "recreate from scratch")
	remote := fs.Bool("remote", false, "open over Remote-SSH")
	isolated := fs.Bool("isolated", false, "use an isolated machine")
	if err := fs.Parse(rest); err != nil {
		return err
	}

	switch cmd {
	case "up", "open", "exec", "stop", "down", "rebuild":
	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", cmd)
	}
	isolatedSet := false
	fs.Visit(func(f *flag.Flag) { isolatedSet = isolatedSet || f.Name == "isolated" })
	if isolatedSet && cmd != "up" && cmd != "open" && cmd != "rebuild" {
		return fmt.Errorf("--isolated only applies to up, open and rebuild, not %s", cmd)
	}
	ws, err := r.Load(*workspace, *configPath)
	if err != nil {
		return err
	}
	if isolatedSet {
		ws.IsolatedFlag = isolated
	}
	switch cmd {
	case "up":
		return r.Up(ctx, ws)
	case "open":
		return r.Open(ctx, ws, *editorName, *remote)
	case "exec":
		return r.Exec(ctx, ws, fs.Args())
	case "stop":
		return r.Stop(ctx, ws)
	case "down":
		return r.Down(ctx, ws, *purge)
	default:
		return r.Rebuild(ctx, ws, *noCache)
	}
}

// writeVSIX implements the hidden extension-vsix command, which the release
// build uses to attach the editor extension to each release.
func writeVSIX(args []string) error {
	fs := flag.NewFlagSet("extension-vsix", flag.ContinueOnError)
	output := fs.String("output", "", "path to write the .vsix to")
	ver := fs.String("version", "", "version to stamp into the extension")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *output == "" {
		return errors.New("extension-vsix: --output is required")
	}
	raw, err := extension.VSIX(*ver)
	if err != nil {
		return err
	}
	return os.WriteFile(*output, raw, 0o644)
}
