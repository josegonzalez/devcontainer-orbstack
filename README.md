# devcontainer-orbstack

Run a repo's `devcontainer.json` environment in an [OrbStack](https://orbstack.dev) Linux machine instead of a Docker container, on macOS.

OrbStack mounts your macOS home directory at the same path inside every machine, so you keep editing the repo locally with your normal editor. Commands that need Linux - language servers, tasks, debuggers, terminals and agents - are sent into the machine through generated shims. Nothing tracked is written into the repo.

## Requirements

- macOS with OrbStack 2.2 or later and its `orb` command on `PATH`
- Go 1.27 or later to build

## Install

Download the archive for your Mac (`darwin_arm64` or `darwin_amd64`) from the [releases page](https://github.com/josegonzalez/devcontainer-orbstack/releases), or build from source:

```shell
go install github.com/josegonzalez/devcontainer-orbstack@latest
```

Each release also attaches the editor extension as `devcontainer-orbstack-<version>.vsix`. `devcontainer-orbstack install-extension` installs the same extension from the binary, so you only need the `.vsix` to install it without the CLI, for example `cursor --install-extension devcontainer-orbstack-<version>.vsix`.

## Usage

From a repo with a devcontainer config:

```shell
devcontainer-orbstack open            # create or start the machine, then open your editor
devcontainer-orbstack up              # create or start the machine and run lifecycle hooks
devcontainer-orbstack exec make test  # run a command in the machine (a login shell if none)
devcontainer-orbstack stop            # stop the machine
devcontainer-orbstack down            # delete the machine, keep the base clone
devcontainer-orbstack down --purge    # also delete the base clone and cached state
devcontainer-orbstack rebuild         # recreate the machine from the base clone
devcontainer-orbstack rebuild --no-cache
devcontainer-orbstack up --isolated   # use a machine that only sees the repo
devcontainer-orbstack open --remote   # open the repo over Remote-SSH
devcontainer-orbstack shell-hook --install  # set up shims for terminals and agents outside the editor
devcontainer-orbstack install-extension     # make repos work when opened normally in VS Code-family editors
```

All commands except `shell-hook` take `--workspace DIR` (default: the current directory) and `--config PATH`. `open` takes `--editor code|cursor|windsurf|codium|zed`. Without it, the editor is `customizations.orbstack.editor`, then `$DCO_EDITOR`, then the first of `cursor`, `code` and `zed` found on `PATH`.

## Configuration

The config is looked up in this order:

1. `--config PATH`
2. `.devcontainer/orbstack/orbstack.json`
3. `.devcontainer/devcontainer.json`

Machines are built from an OrbStack distro, not an image, so `customizations.orbstack.distro` is required. If your existing config builds from an image or Dockerfile, add a separate `.devcontainer/orbstack/orbstack.json` and do the Dockerfile's setup in `onCreateCommand`.

Don't name that file `devcontainer.json`. VS Code and Cursor treat every `.devcontainer/<folder>/devcontainer.json` as a container config and fail to build one that has no image.

```jsonc
{
  "features": {
    "ghcr.io/devcontainers/features/node:1": {"version": "20"}
  },
  "containerEnv": {"GOROOT": "/usr/local/go"},
  "remoteEnv": {"PATH": "/usr/local/go/bin:${containerEnv:PATH}"},
  "remoteUser": "root",
  "onCreateCommand": ".devcontainer/bin/setup",
  "postCreateCommand": "make deps",
  "customizations": {
    "orbstack": {
      "distro": "ubuntu:noble",
      "shims": ["make"],
      "forwardEnv": ["GITHUB_TOKEN"]
    },
    "vscode": {"extensions": ["golang.go"]}
  }
}
```

### Supported keys

- `name`, `containerEnv`, `remoteEnv`, `remoteUser`, `features`, `forwardPorts`
- `initializeCommand` (runs on macOS), `onCreateCommand`, `updateContentCommand`, `postCreateCommand`, `postStartCommand`, `postAttachCommand`, in string, array or object form
- `customizations.vscode.extensions`
- `${localWorkspaceFolder}`, `${localWorkspaceFolderBasename}`, `${localEnv:NAME}` and `${containerEnv:NAME}`

`image`, `build`, `dockerFile`, `runArgs`, `mounts`, `workspaceMount`, `workspaceFolder`, `overrideCommand`, `appPort` and `dockerComposeFile` are ignored with a warning.

Features can be OCI references (credentials come from your Docker config) or local paths relative to the config file. Tarball URLs aren't supported.

### `customizations.orbstack`

| Key | Description |
| --- | --- |
| `distro` | Required. An `orb create` distro, e.g. `ubuntu:noble`. |
| `arch` | `arm64` or `amd64`. |
| `cpus`, `memory`, `disk` | Machine limits, as `orb create` takes them. |
| `httpPort`, `httpsPort` | The machine ports `<machine>.orb.local` sends web traffic to. OrbStack detects the port by default, which fails once several services listen, for example nginx alongside Docker. Set `httpPort` to your web server's port in that case. |
| `shimDirs` | Machine directories to scan for commands to shim. Default: `/usr/local/bin`, `/usr/local/go/bin`, `~/go/bin`, `~/.cargo/bin`, `~/.local/bin`, where `~` is the remote user's home. Directories that features, `containerEnv` or `remoteEnv` add to `PATH` are scanned too. |
| `shims` | Extra commands to shim, such as `make`, that live outside the scanned directories. |
| `noShims` | Commands never to shim. `git`, `ssh`, `sudo`, editors, `open` and shells are never shimmed. |
| `forwardEnv` | macOS environment variables passed into the machine whenever a shim runs, e.g. tokens. They are never written to disk, and can't also be set in `containerEnv` or `remoteEnv`. |
| `tasks` | VS Code task objects added to the generated workspace. |
| `editor` | Default editor for `open`. |
| `isolated` | Use an [isolated machine](#isolated-machines) by default. |
| `mounts` | Extra folders to share with an isolated machine, as `SOURCE[:DEST]`. `SOURCE` can start with `~/`. |
| `isolateNetwork` | Block an isolated machine from your other machines and from macOS over the network. Needs OrbStack 2.3.0 or later, and doesn't fully block containers; see [Limits](#limits). Default: `true`. |
| `forwardSSHAgent` | Let an isolated machine use your SSH agent. Default: `false`. |

## Isolated machines

A normal machine sees your whole macOS home folder. An isolated machine only sees the repo and the folders in `customizations.orbstack.mounts`, and can't run `mac` commands. Use one to contain agents or code you don't trust.

Turn it on for a repo with `"isolated": true` in `customizations.orbstack`, or for yourself with `up --isolated`. Your choice is remembered outside the repo, so editing the config can't turn isolation off; only `--isolated=false` does. It's kept by `down --purge`.

To switch a repo that already has a machine, run `devcontainer-orbstack rebuild --isolated` or `rebuild --isolated=false`. Switching always builds from scratch, so nothing copied from your home folder carries over.

### Approval

Code in the machine can edit the repo's config, so `up`, `open`, `rebuild` and `exec` ask before using settings that reach macOS: `initializeCommand` and the files it names, `mounts`, `forwardEnv`, `${localEnv:NAME}`, the SSH agent, network access, `noShims`, `tasks` and editor extensions. They ask again only when those settings change, and fail if there's no terminal to ask on.

`up` also asks before adding shims for commands it hasn't seen before. Approved shims stay even if the command is deleted in the machine, so it can't quietly run on macOS instead.

### Limits

- Editor extensions still run on macOS. `devcontainer-orbstack open --remote` opens the repo over Remote-SSH instead, so they run in the machine. Shims, `tasks` and `forwardEnv` don't apply in that window.
- Anything on macOS that uses the repo can run code from it: git hooks, editor tasks and commands without a shim. Run git in the machine if you don't trust the code.
- An approved `initializeCommand` can call other files, which can change without a new prompt.
- Shared folders can't be nested inside each other, or overlap another isolated repo's. A worktree inside an isolated repo uses that repo's machine. For one outside it, add the main checkout's `.git` folder to `mounts` so git works.
- `DCO_HOST_HOME` is still set, but only shared folders exist under it.
- `isolateNetwork` needs OrbStack 2.3.0 or later. In testing with OrbStack 2.2.5 a machine with it on could still reach another machine's ports, so `up` warns on older versions.
- `isolateNetwork` doesn't fully block Docker containers. In testing with OrbStack 2.3.1, a machine with it on couldn't reach other machines, macOS, published container ports or `.orb.local` names, but could still reach a container directly by its IP address. The internet stays reachable.

## How it works

### Lifecycle

`up` follows the devcontainer lifecycle:

1. `initializeCommand` runs on macOS.
2. If the machine doesn't exist, it is cloned from a matching base clone, or created from scratch:
   - Create: `orb create`, install features, run `onCreateCommand` and `updateContentCommand`, then save a copy-on-write clone as `<machine>-base`.
   - Clone: `orb clone` the base, then run `updateContentCommand`. This takes about a second.
3. `postCreateCommand` runs once per machine, and `postStartCommand` whenever `up` created or started it.

The base clone is reused while the config hash matches. The hash covers the config file, other files in its directory, and files named in `onCreateCommand`. If the config changes, `up` warns and `rebuild` recreates the machine.

Hooks run as `remoteUser` through a login shell in the repo directory, so `/etc/profile.d/dco.sh` applies. That file holds feature `containerEnv`, then `containerEnv`, then `DCO_MACHINE` and `DCO_HOST_HOME` (your macOS home), then `remoteEnv`, and it's rewritten on every `up`.

Machines are named `dco-<repo>-<hash>`. State lives in `~/.cache/devcontainer-orbstack/<machine>/` (or `$DCO_CACHE_DIR`).

### Editors

#### Opening a repo normally

Run `devcontainer-orbstack install-extension` once. It installs a small companion extension into every VS Code-family editor it finds (`code`, `cursor`, `windsurf`, `codium`), or into one with `--editor`. After that, opening a repo the usual way (File → Open, `cursor .`) works with no extra step:

- When the window's folder has a machine (it's in `~/.cache/devcontainer-orbstack/index.json`), the extension puts its shims first on `PATH` for the extension host as it starts up. Language servers and tools that other extensions launch then run in the machine.
- It adds an **OrbStack machine** terminal profile: a login shell inside the machine, in the same folder. In windows without a machine it opens your normal shell, so it's safe as a global default. The first time you open a repo with a machine, the extension offers to make it your default terminal (`terminal.integrated.defaultProfile.osx`), and the command "devcontainer-orbstack: Open terminals in the OrbStack machine by default" does the same later.
- Other terminals and tasks get the shims first on `PATH`, re-applied after shell startup so macOS's `path_helper` doesn't undo it.
- The status bar shows the machine name; click it for a shell in the machine.
- It turns off the Dev Containers "Reopen in Container" prompt (`dev.containers.showReopenInContainerPrompt`) for the repo, which would otherwise offer its Docker `devcontainer.json`. The setting goes in the folder's `.vscode/settings.json`: silently if git ignores that file, after asking once if it doesn't. The prompt may still show the first time a repo opens, because both extensions start together.
- For an isolated machine, the status bar says so. "devcontainer-orbstack: Switch between isolated and normal machine" rebuilds it in the other mode, and "devcontainer-orbstack: Open in machine over Remote-SSH" runs `open --remote`.
- If the repo has `.devcontainer/orbstack/orbstack.json` but no machine yet, the status bar offers to start one. When the machine appears or goes away, the extension offers to reload the window.

The extension starts as early as the editor allows, before other extensions' language servers normally start. If a language server still ran on macOS (for example after installing the extension into an open window), reload the window.

#### `devcontainer-orbstack open`

`open` launches the editor with the shim directory first on `PATH`.

For VS Code, Cursor, Windsurf and VSCodium, it opens a generated `.code-workspace` from the cache directory. That file:

- makes new terminals open a login shell inside the machine (the "OrbStack machine" profile)
- turns off the Dev Containers "Reopen in Container" prompt
- puts the shims first on `PATH` in any other terminal
- runs shell tasks and debug terminals through `orb-sh`, so tasks like `make test` run in the machine even when the command isn't shimmed
- adds `customizations.orbstack.tasks` and recommends `customizations.vscode.extensions` (which `open` also installs)

The editor asks you to trust the workspace once, because terminal settings are restricted.

Language servers started by extensions inherit the shim `PATH`, so for example the Go extension runs `gopls` in the machine against the same file paths.

Zed is opened with `zed -n <repo>` and the same `PATH`.

### Terminals and agents

For terminals and command-line agents outside the editor, run `devcontainer-orbstack shell-hook --install`. It writes the hook and adds a line loading it to both `~/.zshenv` and `~/.zprofile` (in `$ZDOTDIR` if set), skipping files that already load it. Without `--install` it only prints the line, so you can add it yourself:

- `~/.zshenv` covers every zsh, including non-login `zsh -c` shells such as Cursor's agent.
- `~/.zprofile` runs after macOS's `path_helper`, so login shells (`zsh -lc`, used by agents like Claude Code) keep the shims first.

The hook puts a workspace's shims first on `PATH` while you're inside it and removes them when you leave. Only zsh is supported.

If Cursor's agent doesn't pick up the shims, configure a Cursor `preToolUse` hook that runs agent commands through `devcontainer-orbstack exec`.

## Notes

### File watching

Watchers inside the machine don't see edits made on macOS (OrbStack doesn't forward inotify events for the shared mount). Tools that watch files in the machine need polling, for example `CHOKIDAR_USEPOLLING=1` for chokidar-based tools such as `nodemon` and webpack, or `poll = true` in `air`'s config. Language servers aren't affected, because the editor sends file changes to them directly.

### Networking

Each machine is reachable from macOS at `<machine>.orb.local`, and any subdomain of it resolves to the same machine with the original `Host` header. Ports are also forwarded to `localhost`.

Web traffic to `<machine>.orb.local` on ports 80 and 443 goes through OrbStack's proxy, which also serves HTTPS with OrbStack's certificate. If it can't tell which port your web server is on, requests fail with "connection refused" over HTTP or a 502 over HTTPS; set `customizations.orbstack.httpPort`. Other ports, such as SSH on 22, connect directly.

### SSH host keys

Connecting to `<machine>.orb.local` over SSH (for example `git push` to a server running in the machine) reaches the machine's own sshd. The first connection asks you to accept its host key. A clone from the base keeps the same host key, but a machine created from scratch (`rebuild --no-cache`, or after a config change) has a new one, so remove the old entry with `ssh-keygen -R <machine>.orb.local`.

### Files

The repo is shared, not copied. Files created by root in the machine show up as owned by your macOS user.

## Releasing

Releases are cut from `main` by the Release workflow: Actions → Release → Run workflow, choosing a patch, minor or major bump. It runs the tests, tags the tested commit with the next version, builds the macOS archives and the `.vsix` with GoReleaser, and attests them. Release notes are grouped by pull request label, which the pr-labels workflow sets from each pull request title's semantic prefix.

To try the build locally without publishing:

```shell
go run github.com/goreleaser/goreleaser/v2@v2.20.3 release --snapshot --clean
```
