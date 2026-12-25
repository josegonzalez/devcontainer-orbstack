# Configuration

devcontainer-orbstack reads a `devcontainer.json`-style file from your repo. This page covers where that file goes and which settings it can hold.

## Where the config lives

The first of these that exists is used:

1. The path given to `--config`
2. `.devcontainer/orbstack/orbstack.json`
3. `.devcontainer/devcontainer.json`

Machines are built from an OrbStack distro, not an image, so `customizations.orbstack.distro` is required. If your existing `devcontainer.json` already gets everything from features and hooks, you can add that setting to it. If it builds from an image or a Dockerfile, add a separate `.devcontainer/orbstack/orbstack.json` and do the Dockerfile's setup in `onCreateCommand`.

Don't name the separate file `devcontainer.json`. VS Code and Cursor treat every `.devcontainer/<folder>/devcontainer.json` as a container config, and fail to build one that has no image.

## Example

This config installs Node.js as a feature, runs a setup script when the machine is created, and passes a token from macOS. Comments and trailing commas are allowed.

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

## Supported keys

| Key | Description |
| --- | --- |
| `name` | Accepted, but the machine is [named after the repo](lifecycle.md#names-and-state). |
| `features` | Reusable install scripts. See [Features](#features). |
| `containerEnv`, `remoteEnv` | Environment variables for every login shell in the machine. `remoteEnv` is applied last, so it can build on `containerEnv`. |
| `remoteUser` | The machine user that hooks, shims and `exec` run as. Without it, OrbStack's default user is used. |
| `forwardPorts` | Printed by `up` as a reminder. OrbStack already makes [every port reachable](networking-and-files.md#reaching-a-service). |
| `initializeCommand` | Runs on macOS. The other hooks run in the machine. |
| `onCreateCommand`, `updateContentCommand`, `postCreateCommand`, `postStartCommand`, `postAttachCommand` | Commands that prepare the machine. See [Lifecycle](lifecycle.md#order-of-events) for when each one runs. |
| `customizations.vscode.extensions` | Editor extensions that `open` installs. |
| `customizations.orbstack` | Settings specific to devcontainer-orbstack. See [below](#customizationsorbstack). |

These keys only make sense for containers and are ignored with a warning: `image`, `build`, `dockerFile`, `runArgs`, `mounts`, `workspaceMount`, `workspaceFolder`, `overrideCommand`, `appPort` and `dockerComposeFile`. The top-level `mounts` is not the same as `customizations.orbstack.mounts`, which is supported.

## Command forms

Each hook can be a string, an array or an object. The form decides whether a shell parses the command, and whether several commands run at once:

```jsonc
{
  "onCreateCommand": "apt-get update && apt-get install -y make",
  "postCreateCommand": ["make", "deps"],
  "postStartCommand": {
    "web": "make start-web",
    "worker": ["make", "start-worker"]
  },
  "remoteUser": "root",
  "customizations": {"orbstack": {"distro": "ubuntu:noble"}}
}
```

- A string is run by a shell, so `&&`, pipes and variables work.
- An array is a command and its arguments, passed on without shell parsing.
- An object holds named commands that run in parallel. The hook fails if any of them fails.

## Variables

Use variables for values that differ between Macs, such as the repo's path.

| Variable | Value |
| --- | --- |
| `${localWorkspaceFolder}` | The repo's absolute path, which is the same on macOS and in the machine. |
| `${localWorkspaceFolderBasename}` | The repo's folder name. |
| `${localEnv:NAME}` | The macOS environment variable `NAME`, or an empty string if it isn't set. `${localEnv:NAME:default}` gives a default instead. |
| `${containerEnv:NAME}` | The variable `NAME` in the machine. |

The `local` variables work in `containerEnv`, `remoteEnv`, the hooks and `customizations.orbstack.mounts`. `${containerEnv:NAME}` works in `containerEnv` and `remoteEnv`.

Values read with `${localEnv:NAME}` into `containerEnv` or `remoteEnv` are written to a file in the machine. For tokens, use `forwardEnv` instead, which never writes them to disk.

## Features

A feature is a packaged install script published to a container registry, so you don't have to write the install steps yourself. The key names the feature and the value sets its options:

```jsonc
{
  "features": {
    "ghcr.io/devcontainers/features/node:1": {"version": "20"},
    "./features/internal-tools": {}
  },
  "customizations": {"orbstack": {"distro": "ubuntu:noble"}}
}
```

- Registry features use the credentials in your Docker config.
- Local features start with `./` or `../`, relative to the config file.
- Tarball URLs aren't supported.
- Features install in the order you list them, unless a feature says it must be installed after another one in the list.
- If a feature depends on one you haven't listed, `up` warns but doesn't add it for you.

## customizations.orbstack

| Key | Description |
| --- | --- |
| `distro` | Required. An `orb create` distro, e.g. `ubuntu:noble`. |
| `arch` | `arm64` or `amd64`. |
| `cpus`, `memory`, `disk` | Machine limits, as `orb create` takes them. |
| `httpPort`, `httpsPort` | The machine ports `<machine>.orb.local` sends web traffic to. OrbStack detects the port by default, which fails once several services listen, for example nginx alongside Docker. Set `httpPort` to your web server's port in that case. |
| `shimDirs` | Machine directories to scan for commands to [shim](terminals-and-agents.md#shims). Default: `/usr/local/bin`, `/usr/local/go/bin`, `~/go/bin`, `~/.cargo/bin`, `~/.local/bin`, where `~` is the remote user's home. Directories that features, `containerEnv` or `remoteEnv` add to `PATH` are scanned too. |
| `shims` | Extra commands to shim, such as `make`, that live outside the scanned directories. |
| `noShims` | Commands never to shim, in addition to the [built-in list](terminals-and-agents.md#commands-that-are-never-shimmed). |
| `forwardEnv` | macOS environment variables passed into the machine whenever a shim or `exec` runs, e.g. tokens. They are never written to disk, and can't also be set in `containerEnv` or `remoteEnv`. |
| `tasks` | VS Code task objects added to the workspace that [`open`](editors.md#opening-with-devcontainer-orbstack-open) generates. |
| `editor` | Default editor for `open`. |
| `isolated` | Use an [isolated machine](isolated-machines.md) by default. |
| `mounts` | Extra folders to share with an isolated machine, as `SOURCE[:DEST]`. `SOURCE` can start with `~/`. |
| `isolateNetwork` | Block an isolated machine from your other machines and from macOS over the network. Needs OrbStack 2.3.0 or later, and doesn't fully block containers; see [Limits](isolated-machines.md#limits). Default: `true`. |
| `forwardSSHAgent` | Let an isolated machine use your SSH agent. Default: `false`. |

`mounts`, `isolateNetwork` and `forwardSSHAgent` only apply to isolated machines. `up` warns if you set them for a normal one.

## See also

- [Lifecycle](lifecycle.md) - when each hook runs, and which config changes need a rebuild
- [Terminals and agents](terminals-and-agents.md#shims) - what shims do
- [Isolated machines](isolated-machines.md) - which of these settings need your approval
- [Command reference](command-reference.md) - flags that override the config
