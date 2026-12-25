package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/josegonzalez/devcontainer-orbstack/internal/isolation"
	"github.com/josegonzalez/devcontainer-orbstack/internal/orb"
	"github.com/josegonzalez/devcontainer-orbstack/internal/shims"
)

// errNoTerminal means there was nobody to ask.
var errNoTerminal = errors.New("no terminal to ask on")

// confirmOnTerminal asks a yes/no question on the controlling terminal, so it
// works even when stdin is piped into exec.
func confirmOnTerminal(ctx context.Context, prompt string) (bool, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, errNoTerminal
	}
	defer tty.Close()
	fmt.Fprintf(tty, "%s [y/N] ", prompt)
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(tty).ReadString('\n')
		answer <- line
	}()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case line := <-answer:
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			return true, nil
		}
		return false, nil
	}
}

// prepare decides whether the machine is isolated and, if it is, checks and
// asks about everything the config reaches on macOS. It must run before
// anything from the config is used. With rebuild, the existing machine may be
// in the other mode, because it's about to be deleted.
func (r *Runner) prepare(ctx context.Context, ws *Workspace, rebuild bool) error {
	store, err := isolation.Load(r.Root)
	if err != nil {
		return err
	}
	info, err := r.Orb.Info(ctx, ws.Machine)
	if err != nil {
		return err
	}
	o := ws.Config.Customizations.Orbstack
	saved := store[ws.Path]
	ws.Isolated = isolation.Resolve(ws.IsolatedFlag, saved, info != nil && info.Isolated(), o.Isolated)
	if info != nil && info.Isolated() != ws.Isolated && !rebuild {
		have, want := "isolated", "a normal machine"
		if ws.Isolated {
			have, want = "a normal machine", "isolated"
		}
		return fmt.Errorf("%s is %s, but should be %s; run `devcontainer-orbstack rebuild --isolated=%t` to recreate it from scratch",
			ws.Machine, have, want, ws.Isolated)
	}

	if !ws.Isolated {
		if err := isolation.CheckNormal(ws.Path, store); err != nil {
			return err
		}
		if len(o.Mounts) > 0 || o.IsolateNetwork != nil || o.ForwardSSHAgent {
			r.logf("warning: mounts, isolateNetwork and forwardSSHAgent only apply to isolated machines")
		}
		// Save the choice only once no isolated machine is left.
		if ws.IsolatedFlag != nil && (info == nil || !info.Isolated()) {
			store[ws.Path] = &isolation.Entry{}
			return isolation.Save(r.Root, store)
		}
		return nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.Root, 0o755); err != nil {
		return err
	}
	if ws.Mounts, err = isolation.Mounts(ws.Path, o.Mounts, home); err != nil {
		return err
	}
	if err := isolation.CheckFolders(r.Root, ws.Path, ws.Mounts, store); err != nil {
		return err
	}
	access, err := isolation.NewAccess(ws.Config, ws.Mounts)
	if err != nil {
		return err
	}
	if saved == nil || !saved.Isolated {
		saved = &isolation.Entry{}
	}
	if err := r.approveAccess(ctx, ws, saved.Access, access); err != nil {
		return err
	}
	if dir := isolation.MissingGitDir(ws.Path, ws.Mounts); dir != "" && !rebuild {
		r.logf("warning: git won't work in %s because this repo's git directory isn't shared; add %q to customizations.orbstack.mounts to share it", ws.Machine, dir)
	}

	entry := &isolation.Entry{Isolated: true, Access: access, Shims: saved.Shims}
	for _, m := range ws.Mounts {
		entry.Folders = append(entry.Folders, m.Source)
	}
	if info != nil && !rebuild {
		// The machine keeps the folders it was built with until a rebuild.
		for _, f := range saved.Folders {
			if !slices.Contains(entry.Folders, f) {
				entry.Folders = append(entry.Folders, f)
			}
		}
	}
	store[ws.Path] = entry
	return isolation.Save(r.Root, store)
}

func (r *Runner) approveAccess(ctx context.Context, ws *Workspace, approved, wanted *isolation.Access) error {
	requests := wanted.Summary()
	if len(requests) == 0 || wanted.Equal(approved) {
		return nil
	}
	list := "\n  - " + strings.Join(requests, "\n  - ")
	ok, err := r.Confirm(ctx, fmt.Sprintf("%s runs in an isolated machine, but its config asks to:%s\nAllow this?", ws.Path, list))
	if errors.Is(err, errNoTerminal) {
		return fmt.Errorf("the config's access to macOS needs approval; run the command again in a terminal. It asks to:%s", list)
	}
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the config's access to macOS wasn't approved")
	}
	return nil
}

// isolationSettings returns the machine's OrbStack settings, or nil for a
// normal machine.
func (ws *Workspace) isolationSettings() *orb.Isolation {
	if !ws.Isolated {
		return nil
	}
	o := ws.Config.Customizations.Orbstack
	i := &orb.Isolation{BlockNetwork: o.BlocksNetwork(), ForwardSSHAgent: o.ForwardSSHAgent}
	for _, m := range ws.Mounts {
		i.Mounts = append(i.Mounts, m.String())
	}
	return i
}

// warnNetworkIsolation warns when the machine asks for network isolation that
// the installed OrbStack is too old to enforce.
func (r *Runner) warnNetworkIsolation(ctx context.Context, ws *Workspace) {
	if !ws.Isolated || !ws.Config.Customizations.Orbstack.BlocksNetwork() {
		return
	}
	v, err := r.Orb.Version(ctx)
	if err != nil {
		r.logf("warning: couldn't check that this OrbStack version supports isolateNetwork: %v", err)
		return
	}
	if v.Less(orb.NetworkIsolationVersion) {
		r.logf("warning: isolateNetwork needs OrbStack %s or later, and this is %s; %s may still reach your other machines until you upgrade",
			orb.NetworkIsolationVersion, v, ws.Machine)
	}
}

// checkIsolated fails unless OrbStack reports the new machine as isolated.
func (r *Runner) checkIsolated(ctx context.Context, ws *Workspace) error {
	if !ws.Isolated {
		return nil
	}
	info, err := r.Orb.Info(ctx, ws.Machine)
	if err != nil {
		return err
	}
	if info == nil || !info.Isolated() {
		return fmt.Errorf("%s should be isolated, but OrbStack says it isn't", ws.Machine)
	}
	return nil
}

// visibleFolders returns the shared folders that have the same path on macOS
// and in the machine, which is where shims can run.
func (ws *Workspace) visibleFolders() []string {
	var out []string
	if ws.Isolated {
		for _, m := range ws.Mounts {
			if m.Source == m.Dest {
				out = append(out, m.Source)
			}
		}
	}
	return out
}

// approveShims limits an isolated machine's shims to names the user approved.
// The names come from the machine, and a fake `mise` could otherwise feed a
// shell startup file on macOS. Approved names stay when the machine no longer
// has the command, so it can't fall back to running on macOS.
func (r *Runner) approveShims(ctx context.Context, ws *Workspace, names []string) ([]string, error) {
	store, err := isolation.Load(r.Root)
	if err != nil {
		return nil, err
	}
	entry := store[ws.Path]
	if entry == nil {
		return nil, fmt.Errorf("%s is missing from %s", ws.Path, filepath.Join(r.Root, isolation.FileName))
	}
	var added []string
	for _, n := range names {
		if !slices.Contains(entry.Shims, n) {
			added = append(added, n)
		}
	}
	if len(added) > 0 {
		ok, err := r.Confirm(ctx, fmt.Sprintf(
			"New commands in %s: %s\nRun these in the machine when you use them in this repo? Otherwise they run on macOS.", ws.Machine, isolation.QuoteAll(added)))
		switch {
		case errors.Is(err, errNoTerminal):
			r.logf("warning: these commands will run on macOS until you approve them by running `devcontainer-orbstack up` in a terminal: %s", isolation.QuoteAll(added))
		case err != nil:
			return nil, err
		case ok:
			entry.Shims = append(entry.Shims, added...)
			if err := isolation.Save(r.Root, store); err != nil {
				return nil, err
			}
		default:
			r.logf("Skipped them. Add commands to customizations.orbstack.noShims to stop being asked")
		}
	}
	return shims.Select(entry.Shims, nil, ws.Config.Customizations.Orbstack.NoShims), nil
}
