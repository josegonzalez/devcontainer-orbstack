# devcontainer-orbstack

Run a repo's `devcontainer.json` environment in an [OrbStack](https://orbstack.dev) Linux machine instead of a Docker container, on macOS. You keep editing the repo locally with your normal editor, while commands that need Linux run in the machine.

## Installation

With OrbStack 2.2 or later installed, download the latest release archive (use `darwin_amd64` on an Intel Mac):

```shell
gh release download --repo josegonzalez/devcontainer-orbstack --pattern '*_darwin_arm64.tar.gz'
tar -xzf devcontainer-orbstack_*_darwin_arm64.tar.gz devcontainer-orbstack
sudo mkdir -p /usr/local/bin
sudo mv devcontainer-orbstack /usr/local/bin/
```

Or build from source, with Go 1.27 or later:

```shell
go install github.com/josegonzalez/devcontainer-orbstack@latest
```

See the [Getting started](docs/getting-started.md#installation) guide for all distribution channels.

Once installed, run `devcontainer-orbstack` from a repo with a [config](docs/configuration.md#where-the-config-lives).

## Usage

Create or start the machine, then open your editor:

```shell
devcontainer-orbstack open
```

Create or start the machine without opening an editor:

```shell
devcontainer-orbstack up
```

Run a command in the machine, or a login shell if you don't give one:

```shell
devcontainer-orbstack exec make test
```

Stop the machine:

```shell
devcontainer-orbstack stop
```

Recreate the machine after a config change:

```shell
devcontainer-orbstack rebuild
```

Delete the machine:

```shell
devcontainer-orbstack down
```

Use a machine that only sees the repo, for agents or code you don't trust:

```shell
devcontainer-orbstack up --isolated
```

Make repos work when you open them normally in VS Code-family editors:

```shell
devcontainer-orbstack install-extension
```

Set up terminals and agents outside the editor:

```shell
devcontainer-orbstack shell-hook --install
```

See the [command reference](docs/command-reference.md) for all flags and options.

## Documentation

- [Getting started](docs/getting-started.md) - why devcontainer-orbstack, installation, and your first machine
- [Command reference](docs/command-reference.md) - all commands, flags and environment variables
- [Configuration](docs/configuration.md) - where the config lives, supported keys, and the `customizations.orbstack` settings
- [Lifecycle](docs/lifecycle.md) - when each hook runs, how base clones speed up rebuilds, and where state is kept
- [Editors](docs/editors.md) - the companion extension, `open`, and Remote-SSH
- [Terminals and agents](docs/terminals-and-agents.md) - how shims work, and using them outside the editor
- [Isolated machines](docs/isolated-machines.md) - machines that only see the repo, what needs approval, and the limits
- [Networking and files](docs/networking-and-files.md) - reaching services, SSH host keys, file watching and ownership
- [Development](docs/development.md) - building, testing and releasing devcontainer-orbstack

## License

[MIT](LICENSE)
