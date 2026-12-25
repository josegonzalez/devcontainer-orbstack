# Getting started

This page explains what devcontainer-orbstack does, installs it, and takes you through a first machine.

## Why devcontainer-orbstack

A `devcontainer.json` file describes a repo's development environment: the tools to install, the environment variables to set, and the commands that prepare it. Dev container tooling normally builds that environment as a Docker container. devcontainer-orbstack builds it in an [OrbStack](https://orbstack.dev) Linux machine instead.

OrbStack mounts your macOS home directory at the same path inside every machine, so you keep editing the repo locally with your normal editor. Commands that need Linux - language servers, tasks, debuggers, terminals and agents - are sent into the machine through generated scripts called [shims](terminals-and-agents.md#shims). Nothing tracked is written into the repo.

The tradeoff is that a machine is built from a Linux distro, not from an image. If your existing config uses an image or a Dockerfile, you need to move that setup into a [separate config](configuration.md#where-the-config-lives).

## Requirements

- macOS with OrbStack 2.2 or later, and its `orb` command on `PATH`
- Go 1.27 or later, only if you build from source

Blocking network access from [isolated machines](isolated-machines.md#limits) needs OrbStack 2.3.0 or later.

## Installation

Each release has an archive for Apple silicon (`darwin_arm64`) and for Intel (`darwin_amd64`) on the [releases page](https://github.com/josegonzalez/devcontainer-orbstack/releases). With the GitHub CLI, on Apple silicon:

```shell
gh release download --repo josegonzalez/devcontainer-orbstack --pattern '*_darwin_arm64.tar.gz'
tar -xzf devcontainer-orbstack_*_darwin_arm64.tar.gz devcontainer-orbstack
sudo mkdir -p /usr/local/bin
sudo mv devcontainer-orbstack /usr/local/bin/
```

Or build from source:

```shell
go install github.com/josegonzalez/devcontainer-orbstack@latest
```

`go install` puts the binary in `$(go env GOPATH)/bin` unless `GOBIN` is set. That directory needs to be on your `PATH`.

Check that it runs:

```shell
devcontainer-orbstack version
```

### Editor extension

The [companion extension](editors.md#opening-a-repo-normally) lets you open a repo in a VS Code-family editor the usual way. The binary contains it, so this is all you need:

```shell
devcontainer-orbstack install-extension
```

Each release also attaches the same extension as `devcontainer-orbstack-<version>.vsix`. You only need that file to install the extension without the CLI, for example in Cursor:

```shell
cursor --install-extension devcontainer-orbstack-0.1.0.vsix
```

## Your first machine

Create `.devcontainer/orbstack/orbstack.json` in your repo. The only required setting is `distro`, the Linux distribution to build from:

```jsonc
{
  "features": {
    "ghcr.io/devcontainers/features/node:1": {"version": "20"}
  },
  "customizations": {
    "orbstack": {
      "distro": "ubuntu:noble"
    }
  }
}
```

`features` lists reusable install scripts. This one installs Node.js 20.

From the repo, create the machine:

```shell
devcontainer-orbstack up
```

The first run creates the machine from scratch and then saves a copy of it, so later rebuilds are faster. When it finishes, it prints the machine's name followed by `is ready`.

Run a command in the machine to confirm it is Linux:

```shell
devcontainer-orbstack exec uname -a
```

Then open the repo in your editor:

```shell
devcontainer-orbstack open
```

`open` runs `up` first, so from now on it is the only command you need to start work.

## Stopping and removing a machine

Stop the machine when you are done for the day. `up` or `open` starts it again:

```shell
devcontainer-orbstack stop
```

Delete the machine, its saved copy and its cached state when you no longer need them:

```shell
devcontainer-orbstack down --purge
```

The repo itself is shared with the machine, not copied into it, so deleting the machine leaves the repo alone.

## See also

- [Command reference](command-reference.md) - every command and flag
- [Configuration](configuration.md) - the settings you can put in the config file
- [Lifecycle](lifecycle.md) - what `up` does, step by step
- [Editors](editors.md) - opening repos without running `open`
