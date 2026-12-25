# Editors

Your editor runs on macOS and edits the repo directly, while the language servers and tasks it starts run in the machine. This page covers the three ways to set that up: a companion extension, the `open` command, and Remote-SSH.

An editor finds tools by searching `PATH`. Opened the usual way, it would find the macOS versions, or none at all. The extension and `open` both put the machine's [shims](terminals-and-agents.md#shims) first on `PATH`, so for example the Go extension runs `gopls` in the machine against the same file paths.

## Opening a repo normally

Use the companion extension if you want File → Open or `cursor .` to work with no extra step. It supports the VS Code family: VS Code, Cursor, Windsurf and VSCodium. Install it once:

```shell
devcontainer-orbstack install-extension
```

This installs it into every one of those editors whose command (`code`, `cursor`, `windsurf`, `codium`) is on your `PATH`. Pass `--editor` to pick one. Reload any windows that are already open.

The extension starts as early as the editor allows, before other extensions' language servers normally start. If a language server still ran on macOS, for example after installing the extension into an open window, reload the window.

### Language servers and tools

When the window's folder has a machine, the extension puts its shims first on `PATH` for the extension host as it starts up. Language servers and tools that other extensions launch then run in the machine.

It finds the machine in `~/.cache/devcontainer-orbstack/index.json`. When the machine appears or goes away, the extension offers to reload the window.

### Terminals

The extension adds an **OrbStack machine** terminal profile: a login shell inside the machine, in the same folder. In windows without a machine it opens your normal shell, so it is safe as a global default.

The first time you open a repo with a machine, the extension offers to make this your default terminal (`terminal.integrated.defaultProfile.osx`). To do it later, run "devcontainer-orbstack: Open terminals in the OrbStack machine by default" from the command palette.

Other terminals and tasks get the shims first on `PATH`. This is applied again after the shell starts, so macOS's `path_helper` doesn't undo it.

### Status bar

The status bar shows the machine's name. Click it for a shell in the machine. If the repo has `.devcontainer/orbstack/orbstack.json` but no machine yet, it offers to start one.

For an [isolated machine](isolated-machines.md), the status bar says so.

### The "Reopen in Container" prompt

If your repo also has a Docker `devcontainer.json`, the Dev Containers extension offers to reopen the repo in it. The companion extension turns that prompt off for the repo by setting `dev.containers.showReopenInContainerPrompt` in the folder's `.vscode/settings.json`:

- If git ignores that file, the setting is added silently.
- If git doesn't ignore it, the extension asks once first.

The prompt may still show the first time a repo opens, because both extensions start together.

### Commands

These are in the command palette, each starting with `devcontainer-orbstack:`.

| Command | Description |
| --- | --- |
| Start machine | Run `up` in a terminal. |
| Open shell in machine | Open a login shell in the machine. |
| Open terminals in the OrbStack machine by default | Make the machine's terminal profile your default. |
| Switch between isolated and normal machine | [Rebuild](isolated-machines.md#switching-an-existing-machine) the machine in the other mode. |
| Open in machine over Remote-SSH | Run `open --remote`. |

## Opening with devcontainer-orbstack open

Use `open` if you don't want to install the extension, if you use Zed, or if you want `customizations.orbstack.tasks` in the editor. It runs `up`, then launches the editor with the shims first on `PATH`:

```shell
devcontainer-orbstack open
```

See the [command reference](command-reference.md#open) for how the editor is chosen.

### VS Code family

For VS Code, Cursor, Windsurf and VSCodium, `open` installs the extensions in `customizations.vscode.extensions`, then opens a generated `.code-workspace` file. The file is in the cache directory, not in your repo. It:

- makes new terminals open a login shell inside the machine
- puts the shims first on `PATH` in any other terminal
- runs shell tasks and debug terminals in the machine, so tasks like `make test` work even when the command isn't shimmed
- adds `customizations.orbstack.tasks`, and recommends `customizations.vscode.extensions`
- turns off the Dev Containers "Reopen in Container" prompt

The editor asks you to trust the workspace once, because terminal settings are restricted.

### Zed

Zed doesn't read `.code-workspace` files, so `open` runs `zed -n <repo>` with the shims first on `PATH`. The workspace settings above don't apply.

## Remote-SSH

With the two approaches above, editor extensions themselves still run on macOS. To run them in the machine, open the repo over SSH:

```shell
devcontainer-orbstack open --remote
```

This matters most for [isolated machines](isolated-machines.md#limits), where an extension running on macOS isn't contained.

- It needs a VS Code-family editor.
- Shims, `tasks` and `forwardEnv` don't apply in that window.
- `open` doesn't install `customizations.vscode.extensions` there. It lists them so you can install the ones you need.

## See also

- [Terminals and agents](terminals-and-agents.md) - using the machine outside the editor
- [Command reference](command-reference.md#open) - flags for `open` and `install-extension`
- [Configuration](configuration.md#customizationsorbstack) - the `editor`, `tasks` and shim settings
- [Networking and files](networking-and-files.md#file-watching) - why a file watcher may miss your edits
