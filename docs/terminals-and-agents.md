# Terminals and agents

This page explains how a command you type on macOS ends up running in the machine, and how to get the same behavior in terminals and command-line agents outside your editor.

## Shims

A shim is a small script on macOS with the same name as a command in the machine. Running it runs the real command in the machine, in the same directory and with the same arguments. Tools that know nothing about OrbStack can then use the machine, because all they do is look up a command on `PATH`.

On every `up`, devcontainer-orbstack scans the machine for commands and writes a shim for each one. To see them, run this from the repo:

```shell
ls ~/.cache/devcontainer-orbstack/"$(devcontainer-orbstack exec printenv DCO_MACHINE)"/bin
```

System directories such as `/usr/bin` aren't scanned by default. Name the ones you want in `shims`, and use `noShims` for commands that should stay on macOS:

```jsonc
{
  "customizations": {
    "orbstack": {
      "distro": "ubuntu:noble",
      "shims": ["make"],
      "noShims": ["gh"]
    }
  }
}
```

- The scanned directories are listed under [`shimDirs`](configuration.md#customizationsorbstack).
- If you install a new command in the machine, run `up` again to get its shim.
- A command without a shim runs on macOS, or isn't found.

### Commands that are never shimmed

Some commands always run on macOS, even if you list them in `shims`:

- `git`, `ssh`, `sudo` and `open`
- editors: `code`, `cursor`, `windsurf`, `codium` and `zed`
- shells: `sh`, `bash`, `zsh`, `dash`, `fish`, `ksh`, `csh` and `tcsh`
- OrbStack's own commands: `orb`, `orbctl`, `mac` and `macctl`
- `devcontainer-orbstack`

To run one of these in the machine, use `exec`:

```shell
devcontainer-orbstack exec git status
```

## Shell hook

Editors opened as described in [Editors](editors.md) already have the shims on `PATH`. For terminals and command-line agents outside the editor, install the zsh hook:

```shell
devcontainer-orbstack shell-hook --install
```

The hook puts a workspace's shims first on `PATH` while you are inside it, and removes them when you leave. Open a new terminal for it to take effect. Only zsh is supported.

`--install` adds a line loading the hook to both `~/.zshenv` and `~/.zprofile`, or to the same files in `$ZDOTDIR` if it is set. It skips files that already load it. One file isn't enough:

- `~/.zshenv` covers every zsh, including non-login `zsh -c` shells such as Cursor's agent.
- `~/.zprofile` runs after macOS's `path_helper`, which reorders `PATH` in login shells. Loading the hook there keeps the shims first for `zsh -lc`, used by agents like Claude Code.

If you manage your dotfiles yourself, leave out `--install`. The hook is still written, but the line is only printed, so you can add it to both files:

```shell
devcontainer-orbstack shell-hook
```

## Checking where a command runs

If a command behaves as if it were on macOS, check which file your shell finds:

```shell
command -v node
```

A path under `~/.cache/devcontainer-orbstack/` is a shim. Any other path means the command runs on macOS.

## Cursor's agent

If Cursor's agent doesn't pick up the shims, configure a Cursor `preToolUse` hook that runs agent commands through `exec`:

```shell
devcontainer-orbstack exec make test
```

## Agents you don't trust

Shims decide where a command runs. They don't contain it: a normal machine can see your whole macOS home folder. To limit what an agent can reach, run the agent itself inside an [isolated machine](isolated-machines.md).

## See also

- [Configuration](configuration.md#customizationsorbstack) - `shimDirs`, `shims`, `noShims` and `forwardEnv`
- [Editors](editors.md) - how editors get the shims
- [Isolated machines](isolated-machines.md#approval) - approving new shims
- [Command reference](command-reference.md#exec) - how `exec` runs a command
