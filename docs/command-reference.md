# Command reference

This page lists every devcontainer-orbstack command, flag and environment variable. For the settings that go in the config file, see [Configuration](configuration.md).

## Commands

Run these from a repo that has a [config](configuration.md#where-the-config-lives).

| Command | Description |
| --- | --- |
| `up` | Create or start the machine and run the [lifecycle hooks](lifecycle.md). |
| `open` | Run `up`, then open the repo in an [editor](editors.md). |
| `exec [cmd...]` | Run a command in the machine, or a login shell if you don't give one. The machine must already exist. |
| `stop` | Stop the machine. |
| `down` | Delete the machine. The base clone is kept, so the next `up` is fast. |
| `rebuild` | Delete the machine and recreate it from the base clone, or from scratch if the config changed. |
| `install-extension` | Install the [companion extension](editors.md#opening-a-repo-normally) into your editors. |
| `shell-hook` | Write the [zsh hook](terminals-and-agents.md#shell-hook) and print the line that loads it. |
| `version` | Print the version. `--version` does the same. |
| `help` | Print the usage text. `-h` and `--help` do the same. |

## Workspace flags

`up`, `open`, `exec`, `stop`, `down` and `rebuild` act on one repo, called the workspace, and take these flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--workspace DIR` | The current directory | The repo to act on. The parent directories are not searched, so pass this when you are in a subdirectory. |
| `--config PATH` | The [first config found](configuration.md#where-the-config-lives) | The config file to use. A relative path is resolved from the workspace. |

## up

```shell
devcontainer-orbstack up --isolated
```

| Flag | Description |
| --- | --- |
| `--isolated` | Use an [isolated machine](isolated-machines.md), which only sees the repo. `--isolated=false` goes back to a normal machine. The choice is remembered for the workspace. If a machine already exists in the other mode, `up` and `open` fail and tell you to run `rebuild`. |

## open

```shell
devcontainer-orbstack open --editor zed
```

| Flag | Description |
| --- | --- |
| `--editor NAME` | `code`, `cursor`, `windsurf`, `codium` or `zed`. |
| `--remote` | Open the repo over [Remote-SSH](editors.md#remote-ssh), so extensions run in the machine. Not available for `zed`. |
| `--isolated` | The same as for [`up`](#up). |

Without `--editor`, devcontainer-orbstack uses the first of these that is set:

1. `customizations.orbstack.editor` in the config
2. The `DCO_EDITOR` environment variable
3. The first of `cursor`, `code` and `zed` found on `PATH`

`windsurf` and `codium` are never picked automatically, so name them in one of the first two places.

## exec

```shell
devcontainer-orbstack exec make test
```

The command runs through a login shell as the config's `remoteUser`. It runs in your current directory if that is inside the workspace, and in the workspace otherwise.

`exec` exits with the command's own exit code, so you can use it in scripts. Put `--workspace` and `--config` before the command, because everything after the first word of the command is passed to it:

```shell
devcontainer-orbstack exec --workspace ~/src/myapp make test
```

## down

```shell
devcontainer-orbstack down --purge
```

| Flag | Description |
| --- | --- |
| `--purge` | Also delete the base clone and the cached state. Your choice of [isolated or normal mode](isolated-machines.md#turning-it-on) is kept. |

## rebuild

```shell
devcontainer-orbstack rebuild --no-cache
```

| Flag | Description |
| --- | --- |
| `--no-cache` | Recreate the machine from scratch, even if the base clone still matches the config. |
| `--isolated` | Rebuild as an isolated machine, or as a normal one with `--isolated=false`. Switching mode always builds from scratch. |

## install-extension

```shell
devcontainer-orbstack install-extension --editor cursor
```

| Flag | Default | Description |
| --- | --- | --- |
| `--editor NAME` | Every supported editor found on `PATH` | `code`, `cursor`, `windsurf` or `codium`. |

## shell-hook

```shell
devcontainer-orbstack shell-hook --install
```

| Flag | Description |
| --- | --- |
| `--install` | Add the hook to `~/.zshenv` and `~/.zprofile`, or to the same files in `$ZDOTDIR` if it is set. Files that already load the hook are skipped. |

## Environment variables

These are read on macOS:

| Variable | Description |
| --- | --- |
| `DCO_EDITOR` | The editor `open` uses when neither `--editor` nor the config names one. |
| `DCO_CACHE_DIR` | Where devcontainer-orbstack keeps its [state](lifecycle.md#names-and-state). Default: `~/.cache/devcontainer-orbstack`. |

devcontainer-orbstack also sets `DCO_MACHINE` and `DCO_HOST_HOME` [inside the machine](lifecycle.md#environment).

## Exit codes

`exec` returns the exit code of the command it ran. Every other failure prints a message starting with `error:` and exits with 1.

## See also

- [Getting started](getting-started.md) - installation and a first run
- [Configuration](configuration.md) - the config file these commands read
- [Lifecycle](lifecycle.md) - what `up`, `down` and `rebuild` do to the machine
- [Isolated machines](isolated-machines.md) - what `--isolated` changes
