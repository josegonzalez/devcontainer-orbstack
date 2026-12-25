// Package orb wraps the OrbStack `orb` command line.
package orb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Client runs orb commands.
type Client struct {
	Bin    string
	Stdout io.Writer
	Stderr io.Writer
}

// New returns a client that writes command output to the process's stdout
// and stderr.
func New() *Client {
	return &Client{Bin: "orb", Stdout: os.Stdout, Stderr: os.Stderr}
}

// Info is the subset of `orb info -f json` the runner uses.
type Info struct {
	Record struct {
		Name   string `json:"name"`
		State  string `json:"state"`
		Config struct {
			DefaultUsername string `json:"default_username"`
			Isolated        bool   `json:"isolated"`
		} `json:"config"`
	} `json:"record"`
	IP4 string `json:"ip4"`
}

// Running reports whether the machine is running.
func (i *Info) Running() bool { return i.Record.State == "running" }

// Isolated reports whether the machine is isolated from macOS.
func (i *Info) Isolated() bool { return i.Record.Config.Isolated }

// Info returns machine details. It returns (nil, nil) if the machine doesn't
// exist.
func (c *Client) Info(ctx context.Context, name string) (*Info, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.Bin, "info", name, "-f", "json")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), "not found") {
			return nil, nil
		}
		return nil, fmt.Errorf("orb info %s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	var info Info
	if err := json.Unmarshal(stdout.Bytes(), &info); err != nil {
		return nil, fmt.Errorf("orb info %s: %w", name, err)
	}
	return &info, nil
}

// Version is an OrbStack version as major, minor, patch.
type Version [3]int

// NetworkIsolationVersion is the first OrbStack version whose network
// isolation blocks other machines and macOS.
var NetworkIsolationVersion = Version{2, 3, 0}

// Less reports whether v is older than o.
func (v Version) Less(o Version) bool { return slices.Compare(v[:], o[:]) < 0 }

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

var versionRe = regexp.MustCompile(`(?m)^Version: (\d+)\.(\d+)\.(\d+)`)

// ParseVersion reads the version from `orb version` output.
func ParseVersion(out string) (Version, error) {
	m := versionRe.FindStringSubmatch(out)
	if m == nil {
		return Version{}, fmt.Errorf("no version in %q", strings.TrimSpace(out))
	}
	var v Version
	for i := range v {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return Version{}, err
		}
		v[i] = n
	}
	return v, nil
}

// Version returns the installed OrbStack version.
func (c *Client) Version(ctx context.Context) (Version, error) {
	out, err := exec.CommandContext(ctx, c.Bin, "version").Output()
	if err != nil {
		return Version{}, fmt.Errorf("orb version: %w", err)
	}
	return ParseVersion(string(out))
}

// CreateOptions are the machine settings passed to `orb create`.
type CreateOptions struct {
	Distro string
	Arch   string
	CPUs   string
	Memory string
	Disk   string
	// Isolation is nil for a normal machine.
	Isolation *Isolation
}

// Isolation holds an isolated machine's settings.
type Isolation struct {
	// Mounts are SOURCE:DEST. Without DEST, orb mounts the folder under
	// /mnt/mac rather than at its macOS path.
	Mounts          []string
	BlockNetwork    bool
	ForwardSSHAgent bool
}

// CreateArgs returns the arguments for `orb create`.
func CreateArgs(name string, o CreateOptions) []string {
	args := []string{"create"}
	if o.Arch != "" {
		args = append(args, "--arch", o.Arch)
	}
	if o.CPUs != "" {
		args = append(args, "--cpus", o.CPUs)
	}
	if o.Memory != "" {
		args = append(args, "--memory", o.Memory)
	}
	if o.Disk != "" {
		args = append(args, "--disk", o.Disk)
	}
	if i := o.Isolation; i != nil {
		args = append(args, "--isolated")
		if i.BlockNetwork {
			args = append(args, "--isolate-network")
		}
		if i.ForwardSSHAgent {
			args = append(args, "--forward-ssh-agent")
		}
		for _, m := range i.Mounts {
			args = append(args, "--mount", m)
		}
	}
	return append(args, o.Distro, name)
}

// Create creates a machine.
func (c *Client) Create(ctx context.Context, name string, o CreateOptions) error {
	return c.run(ctx, CreateArgs(name, o)...)
}

// Clone copies a machine. The new machine is stopped.
func (c *Client) Clone(ctx context.Context, src, dst string) error {
	return c.run(ctx, "clone", src, dst)
}

// Start starts a machine.
func (c *Client) Start(ctx context.Context, name string) error {
	return c.run(ctx, "start", name)
}

// Stop stops a machine.
func (c *Client) Stop(ctx context.Context, name string) error {
	return c.run(ctx, "stop", name)
}

// ConfigSet sets an OrbStack config key.
func (c *Client) ConfigSet(ctx context.Context, key, value string) error {
	return c.run(ctx, "config", "set", key, value)
}

// SetIsolation applies isolation settings to a stopped machine.
func (c *Client) SetIsolation(ctx context.Context, name string, i Isolation) error {
	for _, kv := range [][2]string{
		{"isolated", "true"},
		{"isolate_network", strconv.FormatBool(i.BlockNetwork)},
		{"forward_ssh_agent", strconv.FormatBool(i.ForwardSSHAgent)},
		{"mounts", strings.Join(i.Mounts, ",")},
	} {
		if err := c.ConfigSet(ctx, "machine."+name+"."+kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

// Delete deletes machines without prompting.
func (c *Client) Delete(ctx context.Context, names ...string) error {
	return c.run(ctx, append([]string{"delete", "-f"}, names...)...)
}

// RunOptions control a command run in a machine.
type RunOptions struct {
	User    string
	Workdir string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	// ForwardEnv is passed to orb as ORBENV so these macOS variables reach
	// the command.
	ForwardEnv []string
	// Env is extra environment for the orb process itself.
	Env []string
}

// RunArgs returns the orb arguments for running argv in a machine.
func RunArgs(machine string, o RunOptions, argv ...string) []string {
	args := []string{"-m", machine}
	if o.User != "" {
		args = append(args, "-u", o.User)
	}
	if o.Workdir != "" {
		args = append(args, "-w", o.Workdir)
	}
	return append(args, argv...)
}

// Run runs argv in a machine.
func (c *Client) Run(ctx context.Context, machine string, o RunOptions, argv ...string) error {
	cmd := exec.CommandContext(ctx, c.Bin, RunArgs(machine, o, argv...)...)
	cmd.Stdin = o.Stdin
	cmd.Stdout = firstWriter(o.Stdout, c.Stdout)
	cmd.Stderr = firstWriter(o.Stderr, c.Stderr)
	cmd.Env = os.Environ()
	if len(o.ForwardEnv) > 0 {
		cmd.Env = append(cmd.Env, "ORBENV="+strings.Join(o.ForwardEnv, ":"))
	}
	cmd.Env = append(cmd.Env, o.Env...)
	return cmd.Run()
}

// Output runs argv in a machine and returns its stdout.
func (c *Client) Output(ctx context.Context, machine string, o RunOptions, argv ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	o.Stdout = &stdout
	o.Stderr = &stderr
	if err := c.Run(ctx, machine, o, argv...); err != nil {
		return "", fmt.Errorf("%s: %w: %s", strings.Join(argv, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// WaitBoot waits for systemd to finish booting. `orb start` returns before
// boot completes, so services like Docker aren't ready until this returns.
// "degraded" means some unit failed but the system is up, which is fine.
func (c *Client) WaitBoot(ctx context.Context, machine string) error {
	var stdout, stderr bytes.Buffer
	// is-system-running exits non-zero for "degraded", so read stdout
	// whatever the exit status is.
	err := c.Run(ctx, machine, RunOptions{User: "root", Stdout: &stdout, Stderr: &stderr},
		"systemctl", "is-system-running", "--wait")
	state := strings.TrimSpace(stdout.String())
	if state == "running" || state == "degraded" {
		return nil
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return err
	}
	return fmt.Errorf("machine %s did not finish booting (state %q): %s", machine, state, strings.TrimSpace(stderr.String()))
}

func (c *Client) run(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Stdout = c.Stdout
	cmd.Stderr = c.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("orb %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func firstWriter(ws ...io.Writer) io.Writer {
	for _, w := range ws {
		if w != nil {
			return w
		}
	}
	return io.Discard
}
