// Package runner implements the devcontainer-orbstack commands.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/josegonzalez/devcontainer-orbstack/extension"
	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
	"github.com/josegonzalez/devcontainer-orbstack/internal/editor"
	"github.com/josegonzalez/devcontainer-orbstack/internal/envfile"
	"github.com/josegonzalez/devcontainer-orbstack/internal/features"
	"github.com/josegonzalez/devcontainer-orbstack/internal/hook"
	"github.com/josegonzalez/devcontainer-orbstack/internal/isolation"
	"github.com/josegonzalez/devcontainer-orbstack/internal/orb"
	"github.com/josegonzalez/devcontainer-orbstack/internal/shims"
	"github.com/josegonzalez/devcontainer-orbstack/internal/state"
	"github.com/josegonzalez/devcontainer-orbstack/internal/version"
)

// Runner holds what every command needs.
type Runner struct {
	Orb     *orb.Client
	Fetcher features.Fetcher
	Root    string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	// Confirm asks a yes/no question, or returns errNoTerminal.
	Confirm func(ctx context.Context, prompt string) (bool, error)
}

// New returns a runner using the real orb CLI and OCI registries.
func New() (*Runner, error) {
	root, err := state.Root()
	if err != nil {
		return nil, err
	}
	return &Runner{
		Orb:     orb.New(),
		Fetcher: features.OCIFetcher{},
		Root:    root,
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Confirm: confirmOnTerminal,
	}, nil
}

// Workspace is a loaded repo and its machine.
type Workspace struct {
	Path    string
	Config  *config.Config
	Machine string
	Dir     state.Dir
	// IsolatedFlag is --isolated, or nil if it wasn't passed.
	IsolatedFlag *bool
	// Isolated and Mounts are set by prepare.
	Isolated bool
	Mounts   []isolation.Mount
}

// Load finds and parses the config for a workspace directory.
func (r *Runner) Load(workspace, configFlag string) (*Workspace, error) {
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	path, err := config.Find(abs, configFlag)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(abs, path)
	if err != nil {
		return nil, err
	}
	for _, w := range cfg.Warnings {
		r.logf("warning: %s", w)
	}
	machine := state.MachineName(abs)
	return &Workspace{Path: abs, Config: cfg, Machine: machine, Dir: state.ForMachine(r.Root, machine)}, nil
}

func (r *Runner) logf(format string, args ...any) {
	fmt.Fprintf(r.Stderr, "==> "+format+"\n", args...)
}

// Up creates or starts the machine and runs the lifecycle hooks.
func (r *Runner) Up(ctx context.Context, ws *Workspace) error {
	if err := r.prepare(ctx, ws, false); err != nil {
		return err
	}
	r.warnNetworkIsolation(ctx, ws)
	cfg := ws.Config
	if !cfg.InitializeCommand.IsEmpty() {
		r.logf("Running initializeCommand on macOS")
		if err := r.runLocal(ctx, ws.Path, cfg.InitializeCommand); err != nil {
			return fmt.Errorf("initializeCommand: %w", err)
		}
	}

	st, err := ws.Dir.Load()
	if err != nil {
		return err
	}
	st.Workspace = ws.Path
	st.ConfigPath = cfg.Path
	hash, err := state.Hash(cfg)
	if err != nil {
		return err
	}
	if ws.Isolated {
		// A base clone must never be reused in the other mode.
		hash += "-isolated"
	}

	info, err := r.Orb.Info(ctx, ws.Machine)
	if err != nil {
		return err
	}
	if info != nil && st.ConfigHash != "" && st.ConfigHash != hash {
		r.logf("warning: the config changed since %s was built; run `devcontainer-orbstack rebuild` to apply it", ws.Machine)
	}

	started := false
	if info == nil {
		if err := r.createOrClone(ctx, ws, st, hash); err != nil {
			return err
		}
		started = true
	} else if !info.Running() {
		r.logf("Starting %s", ws.Machine)
		if err := r.Orb.Start(ctx, ws.Machine); err != nil {
			return err
		}
		if err := r.Orb.WaitBoot(ctx, ws.Machine); err != nil {
			return err
		}
		started = true
	}

	if err := r.setPorts(ctx, ws); err != nil {
		return err
	}
	if err := r.writeEnv(ctx, ws, st); err != nil {
		return err
	}
	if !st.PostCreateDone {
		if err := r.runHook(ctx, ws, "postCreateCommand", cfg.PostCreateCommand); err != nil {
			return err
		}
		st.PostCreateDone = true
		if err := ws.Dir.Save(st); err != nil {
			return err
		}
	}
	if started {
		if err := r.runHook(ctx, ws, "postStartCommand", cfg.PostStartCommand); err != nil {
			return err
		}
	}
	if err := ws.Dir.Save(st); err != nil {
		return err
	}
	if err := r.Generate(ctx, ws, st); err != nil {
		return err
	}
	if ports := cfg.ForwardPortsSummary(); len(ports) > 0 {
		r.logf("forwardPorts: reach them at %s.orb.local:<port> or localhost:<port> (%s)", ws.Machine, strings.Join(ports, ", "))
	}
	r.logf("%s is ready", ws.Machine)
	return nil
}

func (r *Runner) createOrClone(ctx context.Context, ws *Workspace, st *state.State, hash string) error {
	cfg := ws.Config
	base := state.BaseName(ws.Machine)
	baseInfo, err := r.Orb.Info(ctx, base)
	if err != nil {
		return err
	}
	if baseInfo != nil && st.BaseHash == hash {
		r.logf("Cloning %s from %s", ws.Machine, base)
		if err := r.Orb.Clone(ctx, base, ws.Machine); err != nil {
			return err
		}
		if i := ws.isolationSettings(); i != nil {
			// Mounts can resolve differently than when the base was built.
			if err := r.Orb.SetIsolation(ctx, ws.Machine, *i); err != nil {
				return err
			}
		}
		if err := r.checkIsolated(ctx, ws); err != nil {
			return err
		}
		if err := r.startAndWait(ctx, ws.Machine); err != nil {
			return err
		}
		if err := r.writeEnv(ctx, ws, st); err != nil {
			return err
		}
		if err := r.runHook(ctx, ws, "updateContentCommand", cfg.UpdateContentCommand); err != nil {
			return err
		}
	} else {
		o := cfg.Customizations.Orbstack
		r.logf("Creating %s (%s)", ws.Machine, o.Distro)
		if err := r.Orb.Create(ctx, ws.Machine, orb.CreateOptions{
			Distro: o.Distro, Arch: o.Arch, CPUs: o.CPUs.String(), Memory: o.Memory, Disk: o.Disk,
			Isolation: ws.isolationSettings(),
		}); err != nil {
			return err
		}
		if err := r.checkIsolated(ctx, ws); err != nil {
			return err
		}
		if err := r.Orb.WaitBoot(ctx, ws.Machine); err != nil {
			return err
		}
		st.FeatureEnv = nil
		if err := r.writeEnv(ctx, ws, st); err != nil {
			return err
		}
		if err := r.installFeatures(ctx, ws, st); err != nil {
			return err
		}
		if err := ws.Dir.Save(st); err != nil {
			return err
		}
		if err := r.writeEnv(ctx, ws, st); err != nil {
			return err
		}
		if err := r.runHook(ctx, ws, "onCreateCommand", cfg.OnCreateCommand); err != nil {
			return err
		}
		if err := r.runHook(ctx, ws, "updateContentCommand", cfg.UpdateContentCommand); err != nil {
			return err
		}
		r.logf("Saving %s as the base for fast rebuilds", base)
		if err := r.Orb.Stop(ctx, ws.Machine); err != nil {
			return err
		}
		if baseInfo != nil {
			if err := r.Orb.Delete(ctx, base); err != nil {
				return err
			}
		}
		if err := r.Orb.Clone(ctx, ws.Machine, base); err != nil {
			return err
		}
		st.BaseHash = hash
		if err := ws.Dir.Save(st); err != nil {
			return err
		}
		if err := r.startAndWait(ctx, ws.Machine); err != nil {
			return err
		}
	}
	st.ConfigHash = hash
	st.PostCreateDone = false
	return ws.Dir.Save(st)
}

// setPorts pins the ports <machine>.orb.local sends web traffic to. OrbStack
// detects the port by default, which fails once several services listen
// (for example Docker plus nginx).
func (r *Runner) setPorts(ctx context.Context, ws *Workspace) error {
	o := ws.Config.Customizations.Orbstack
	for key, port := range map[string]string{"http_port": o.HTTPPort.String(), "https_port": o.HTTPSPort.String()} {
		if port == "" {
			continue
		}
		if err := r.Orb.ConfigSet(ctx, "machine."+ws.Machine+"."+key, port); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) startAndWait(ctx context.Context, machine string) error {
	if err := r.Orb.Start(ctx, machine); err != nil {
		return err
	}
	return r.Orb.WaitBoot(ctx, machine)
}

func (r *Runner) remoteUser(ctx context.Context, ws *Workspace) (features.RemoteUser, error) {
	user := ws.Config.RemoteUser
	out, err := r.Orb.Output(ctx, ws.Machine, orb.RunOptions{User: user}, "sh", "-c", `id -un; printf '%s\n' "$HOME"`)
	if err != nil {
		return features.RemoteUser{}, err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		return features.RemoteUser{}, fmt.Errorf("could not read user and home from machine: %q", out)
	}
	return features.RemoteUser{Name: lines[0], Home: lines[1]}, nil
}

func (r *Runner) installFeatures(ctx context.Context, ws *Workspace, st *state.State) error {
	cfg := ws.Config
	if len(cfg.Features) == 0 {
		return nil
	}
	r.logf("Downloading %d feature(s)", len(cfg.Features))
	resolved, warnings, err := features.Resolve(ctx, r.Fetcher, ws.Dir.FeaturesDir(), filepath.Dir(cfg.Path), cfg.Features)
	if err != nil {
		return err
	}
	for _, w := range warnings {
		r.logf("warning: %s", w)
	}
	user, err := r.remoteUser(ctx, ws)
	if err != nil {
		return err
	}
	for _, f := range resolved {
		r.logf("Installing feature %s", f.Ref)
		if err := os.WriteFile(filepath.Join(f.Dir, "devcontainer-features.env"), []byte(features.EnvFile(f, user)), 0o644); err != nil {
			return err
		}
		var archive bytes.Buffer
		if err := features.Tar(f.Dir, &archive); err != nil {
			return fmt.Errorf("feature %s: %w", f.Ref, err)
		}
		if err := r.Orb.Run(ctx, ws.Machine, orb.RunOptions{User: "root", Stdin: &archive, Stdout: r.Stdout, Stderr: r.Stderr},
			"bash", "-c", features.InstallScript); err != nil {
			return fmt.Errorf("feature %s: %w", f.Ref, err)
		}
		if len(f.Metadata.ContainerEnv) > 0 {
			st.FeatureEnv = append(st.FeatureEnv, state.FeatureEnv{ID: f.Ref, Env: f.Metadata.ContainerEnv})
		}
	}
	return os.RemoveAll(ws.Dir.FeaturesDir())
}

func (r *Runner) writeEnv(ctx context.Context, ws *Workspace, st *state.State) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	body, err := envfile.Render(envfile.Input{
		FeatureEnv:   st.FeatureEnv,
		ContainerEnv: ws.Config.ContainerEnv,
		Machine:      ws.Machine,
		HostHome:     home,
		RemoteEnv:    ws.Config.RemoteEnv,
	})
	if err != nil {
		return err
	}
	return r.Orb.Run(ctx, ws.Machine, orb.RunOptions{User: "root", Stdin: strings.NewReader(body)},
		"sh", "-c", "cat > "+envfile.Path+".tmp && chmod 644 "+envfile.Path+".tmp && mv "+envfile.Path+".tmp "+envfile.Path)
}

// hookArgv returns the machine argv for one lifecycle command.
func hookArgv(c config.Command) []string {
	if c.Shell != "" {
		return []string{"bash", "-lc", c.Shell}
	}
	return append([]string{"bash", "-lc", `exec "$0" "$@"`}, c.Args...)
}

func (r *Runner) runHook(ctx context.Context, ws *Workspace, name string, c config.Command) error {
	if c.IsEmpty() {
		return nil
	}
	r.logf("Running %s", name)
	run := func(c config.Command) error {
		return r.Orb.Run(ctx, ws.Machine, orb.RunOptions{
			User: ws.Config.RemoteUser, Workdir: ws.Path, Stdout: r.Stdout, Stderr: r.Stderr,
		}, hookArgv(c)...)
	}
	if len(c.Parallel) == 0 {
		if err := run(c); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	var wg sync.WaitGroup
	errs := make([]error, len(c.Parallel))
	for i, p := range c.Parallel {
		wg.Add(1)
		go func(i int, p config.NamedCommand) {
			defer wg.Done()
			if err := run(p.Command); err != nil {
				errs[i] = fmt.Errorf("%s (%s): %w", name, p.Name, err)
			}
		}(i, p)
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (r *Runner) runLocal(ctx context.Context, dir string, c config.Command) error {
	run := func(c config.Command) error {
		var cmd *exec.Cmd
		if c.Shell != "" {
			cmd = exec.CommandContext(ctx, "/bin/sh", "-c", c.Shell)
		} else {
			cmd = exec.CommandContext(ctx, c.Args[0], c.Args[1:]...)
		}
		cmd.Dir = dir
		cmd.Stdout = r.Stdout
		cmd.Stderr = r.Stderr
		return cmd.Run()
	}
	if len(c.Parallel) == 0 {
		return run(c)
	}
	var wg sync.WaitGroup
	errs := make([]error, len(c.Parallel))
	for i, p := range c.Parallel {
		wg.Add(1)
		go func(i int, p config.NamedCommand) {
			defer wg.Done()
			if err := run(p.Command); err != nil {
				errs[i] = fmt.Errorf("%s: %w", p.Name, err)
			}
		}(i, p)
	}
	wg.Wait()
	return errors.Join(errs...)
}

// Generate writes the shims, the .code-workspace and the index entry.
func (r *Runner) Generate(ctx context.Context, ws *Workspace, st *state.State) error {
	cfg := ws.Config
	dirs := append([]string{}, cfg.ShimDirs()...)
	var featureEnvs []config.OrderedEnv
	for _, f := range st.FeatureEnv {
		featureEnvs = append(featureEnvs, f.Env)
	}
	dirs = append(dirs, envfile.PathDirs(append(featureEnvs, cfg.ContainerEnv, cfg.RemoteEnv)...)...)
	out, err := r.Orb.Output(ctx, ws.Machine, orb.RunOptions{User: cfg.RemoteUser}, "bash", "-lc", shims.ScanScript(dirs))
	if err != nil {
		return fmt.Errorf("scanning for shims: %w", err)
	}
	names := shims.Select(strings.Split(out, "\n"), cfg.Customizations.Orbstack.Shims, cfg.Customizations.Orbstack.NoShims)
	if ws.Isolated {
		if names, err = r.approveShims(ctx, ws, names); err != nil {
			return err
		}
	}
	target := shims.Target{
		Machine: ws.Machine, User: cfg.RemoteUser, ForwardEnv: cfg.Customizations.Orbstack.ForwardEnv,
		Folders: ws.visibleFolders(),
	}
	if err := shims.Write(ws.Dir.BinDir(), target, names); err != nil {
		return err
	}
	r.logf("Wrote %d shims to %s", len(names), ws.Dir.BinDir())

	wsFile, err := editor.Workspace(editor.WorkspaceInput{
		Folder:     ws.Path,
		BinDir:     ws.Dir.BinDir(),
		Tasks:      cfg.Customizations.Orbstack.Tasks,
		Extensions: cfg.Customizations.VSCode.Extensions,
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(ws.Dir.WorkspaceFile(), wsFile, 0o644); err != nil {
		return err
	}

	idx, err := state.LoadIndex(r.Root)
	if err != nil {
		return err
	}
	idx[ws.Path] = ws.Machine
	return state.SaveIndex(r.Root, idx)
}

// Exec runs a command (or an interactive login shell) in the machine from
// the current directory if it is inside the workspace.
func (r *Runner) Exec(ctx context.Context, ws *Workspace, args []string) error {
	if err := r.prepare(ctx, ws, false); err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	workdir := ws.Path
	if cwd == ws.Path || strings.HasPrefix(cwd, ws.Path+"/") {
		workdir = cwd
	}
	argv := []string{"bash", "-l"}
	if len(args) > 0 {
		argv = append([]string{"bash", "-lc", `exec "$0" "$@"`}, args...)
	}
	return r.Orb.Run(ctx, ws.Machine, orb.RunOptions{
		User: ws.Config.RemoteUser, Workdir: workdir,
		Stdin: r.Stdin, Stdout: r.Stdout, Stderr: r.Stderr,
		ForwardEnv: ws.Config.Customizations.Orbstack.ForwardEnv,
	}, argv...)
}

// Stop stops the machine.
func (r *Runner) Stop(ctx context.Context, ws *Workspace) error {
	info, err := r.Orb.Info(ctx, ws.Machine)
	if err != nil {
		return err
	}
	if info == nil {
		r.logf("%s does not exist", ws.Machine)
		return nil
	}
	return r.Orb.Stop(ctx, ws.Machine)
}

// Down deletes the machine. With purge it also deletes the base clone, the
// state directory and the index entry.
func (r *Runner) Down(ctx context.Context, ws *Workspace, purge bool) error {
	info, err := r.Orb.Info(ctx, ws.Machine)
	if err != nil {
		return err
	}
	if info != nil {
		r.logf("Deleting %s", ws.Machine)
		if err := r.Orb.Delete(ctx, ws.Machine); err != nil {
			return err
		}
	}
	if !purge {
		if !ws.Dir.Exists() {
			return nil
		}
		st, err := ws.Dir.Load()
		if err != nil {
			return err
		}
		st.PostCreateDone = false
		st.ConfigHash = ""
		return ws.Dir.Save(st)
	}
	base := state.BaseName(ws.Machine)
	baseInfo, err := r.Orb.Info(ctx, base)
	if err != nil {
		return err
	}
	if baseInfo != nil {
		r.logf("Deleting %s", base)
		if err := r.Orb.Delete(ctx, base); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(ws.Dir.Path); err != nil {
		return err
	}
	idx, err := state.LoadIndex(r.Root)
	if err != nil {
		return err
	}
	delete(idx, ws.Path)
	return state.SaveIndex(r.Root, idx)
}

// Rebuild deletes the machine and runs Up. Without noCache it clones from the
// base when the config hash still matches.
func (r *Runner) Rebuild(ctx context.Context, ws *Workspace, noCache bool) error {
	if err := r.prepare(ctx, ws, true); err != nil {
		return err
	}
	if err := r.Down(ctx, ws, noCache); err != nil {
		return err
	}
	return r.Up(ctx, ws)
}

// Open runs Up and postAttachCommand, then launches the editor. With remote,
// the editor connects to the machine over SSH.
func (r *Runner) Open(ctx context.Context, ws *Workspace, editorFlag string, remote bool) error {
	name, err := editor.Choose(editorFlag, ws.Config.Customizations.Orbstack.Editor, exec.LookPath)
	if err != nil {
		return err
	}
	var remoteArgs []string
	if remote {
		if remoteArgs, err = editor.RemoteArgs(name, ws.Machine, ws.Config.RemoteUser, ws.Path); err != nil {
			return err
		}
	}
	if err := r.Up(ctx, ws); err != nil {
		return err
	}
	if err := r.runHook(ctx, ws, "postAttachCommand", ws.Config.PostAttachCommand); err != nil {
		return err
	}
	if remote {
		if exts := ws.Config.Customizations.VSCode.Extensions; len(exts) > 0 {
			r.logf("Install these extensions in the remote window if you need them: %s", strings.Join(exts, ", "))
		}
		r.logf("Opening %s over SSH", name)
		return editor.LaunchRemote(ctx, name, remoteArgs, r.Stdout, r.Stderr)
	}
	if ws.Isolated {
		r.logf("%s is isolated, but editor extensions still run on macOS; use `devcontainer-orbstack open --remote` to run them in the machine", ws.Machine)
	}
	r.logf("Opening %s", name)
	return editor.Launch(ctx, editor.LaunchInput{
		Editor:        name,
		Folder:        ws.Path,
		WorkspaceFile: ws.Dir.WorkspaceFile(),
		BinDir:        ws.Dir.BinDir(),
		Extensions:    ws.Config.Customizations.VSCode.Extensions,
		Stdout:        r.Stdout,
		Stderr:        r.Stderr,
	})
}

// InstallExtension installs the companion extension into one editor, or into
// every VS Code-family editor CLI found on PATH.
func (r *Runner) InstallExtension(ctx context.Context, editorFlag string) error {
	var targets []string
	if editorFlag != "" {
		if !editor.IsVSCodeFamily(editorFlag) {
			return fmt.Errorf("the extension is for VS Code-family editors (code, cursor, windsurf, codium), not %q", editorFlag)
		}
		targets = []string{editorFlag}
	} else {
		for _, name := range editor.Supported {
			if _, err := exec.LookPath(name); err == nil && editor.IsVSCodeFamily(name) {
				targets = append(targets, name)
			}
		}
	}
	if len(targets) == 0 {
		return errors.New("no VS Code-family editor CLI found on PATH (looked for code, cursor, windsurf, codium)")
	}
	m, err := extension.ReadManifest()
	if err != nil {
		return err
	}
	// A released CLI stamps the extension with its own version; dev builds
	// keep package.json's.
	release := version.Version
	if release == "dev" {
		release = ""
	}
	v := extension.Version(release)
	vsix, err := extension.VSIX(release)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.Root, 0o755); err != nil {
		return err
	}
	path := filepath.Join(r.Root, fmt.Sprintf("%s-%s.vsix", m.Name, v))
	if err := os.WriteFile(path, vsix, 0o644); err != nil {
		return err
	}
	var errs []error
	for _, name := range targets {
		r.logf("Installing %s %s into %s", m.ID(), v, name)
		cmd := exec.CommandContext(ctx, name, "--install-extension", path, "--force")
		cmd.Stdout = r.Stdout
		cmd.Stderr = r.Stderr
		if err := cmd.Run(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	r.logf("Reload any open windows for the extension to take effect")
	return nil
}

// ShellHook writes hook.zsh. With install it also adds the source line to
// ~/.zshenv and ~/.zprofile (or $ZDOTDIR's), skipping files that already
// load it; otherwise it prints the line.
func (r *Runner) ShellHook(install bool) error {
	if err := os.MkdirAll(r.Root, 0o755); err != nil {
		return err
	}
	path := filepath.Join(r.Root, hook.FileName)
	if err := os.WriteFile(path, []byte(hook.Render(r.Root)), 0o644); err != nil {
		return err
	}
	if !install {
		fmt.Fprintf(r.Stderr, "Wrote %s. Add this line to both ~/.zshenv and ~/.zprofile, or rerun with --install:\n", path)
		fmt.Fprintln(r.Stdout, hook.SourceLine(path))
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	files := hook.StartupFiles(home, os.Getenv("ZDOTDIR"))
	changed, err := hook.Install(path, files)
	if err != nil {
		return err
	}
	r.logf("Wrote %s", path)
	for _, f := range files {
		if contains(changed, f) {
			r.logf("Added the hook to %s", f)
		} else {
			r.logf("%s already loads the hook", f)
		}
	}
	r.logf("Open a new terminal for it to take effect")
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
