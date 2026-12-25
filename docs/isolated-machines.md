# Isolated machines

A normal machine sees your whole macOS home folder. An isolated machine only sees the repo and the folders in `customizations.orbstack.mounts`, and can't run `mac` commands, which is how a normal machine runs commands on macOS. Use one to contain agents or code you don't trust.

Isolation has [limits](#limits). Read them before you rely on it.

## Turning it on

To isolate a repo for yourself:

```shell
devcontainer-orbstack up --isolated
```

To make it the default for everyone who uses the repo, set `isolated` in the config:

```jsonc
{
  "customizations": {
    "orbstack": {
      "distro": "ubuntu:noble",
      "isolated": true
    }
  }
}
```

Code in the machine can edit the repo, including this config. Your choice is therefore remembered outside the repo, and editing the config can't turn isolation off. Only `--isolated=false` does. The first of these that applies decides the mode:

1. The `--isolated` flag
2. The remembered choice, which `down --purge` keeps
3. Whether the existing machine is isolated
4. `isolated` in the config

## Switching an existing machine

A machine can't change mode in place. If one already exists, rebuild it:

```shell
devcontainer-orbstack rebuild --isolated
```

Or go back to a normal machine:

```shell
devcontainer-orbstack rebuild --isolated=false
```

Switching always builds from scratch, so nothing copied from your home folder carries over.

## Sharing more folders

An isolated machine has no access to files outside the repo, such as a shared cache or a sibling repo. List the folders it needs in `mounts`, as `SOURCE[:DEST]`:

```jsonc
{
  "customizations": {
    "orbstack": {
      "distro": "ubuntu:noble",
      "isolated": true,
      "mounts": ["~/src/shared-protos"]
    }
  }
}
```

- Without `DEST`, the folder has the same path in the machine as on macOS. Shims only work in folders shared that way.
- Paths must be absolute, or start with `~/` for `SOURCE`, and can't contain a comma or colon.
- Shared folders can't be nested inside each other, or overlap another isolated repo's.
- `rebuild` applies changes to `mounts`.

A git worktree inside an isolated repo uses that repo's machine. For a worktree outside it, add the main checkout's `.git` folder to `mounts` so git works.

## Approval

Some settings reach macOS, and code in the machine can edit the config that holds them. `up`, `open`, `rebuild` and `exec` therefore ask before using:

- `initializeCommand` and the files it names
- `mounts`
- `forwardEnv` and `${localEnv:NAME}`
- the SSH agent (`forwardSSHAgent`)
- network access (`isolateNetwork` set to `false`)
- `noShims`
- `tasks` and editor extensions

They ask again only when those settings change, and fail if there is no terminal to ask on. Run `up` in a terminal once before you use `exec` from a script.

Two settings are restricted further in an isolated machine: editor extensions must be `publisher.name` IDs, not `.vsix` files, and local features must be inside the repo.

### New shims

`up` also asks before adding [shims](terminals-and-agents.md#shims) for commands it hasn't seen before. If you decline, those commands run on macOS. Add them to `noShims` to stop being asked.

Approved shims stay even if the command is deleted in the machine, so it can't quietly run on macOS instead.

## Limits

**Editor extensions still run on macOS.** `devcontainer-orbstack open --remote` opens the repo over [Remote-SSH](editors.md#remote-ssh) instead, so they run in the machine. Shims, `tasks` and `forwardEnv` don't apply in that window.

**Anything on macOS that uses the repo can run code from it.** That includes git hooks, editor tasks and commands without a shim. Run git in the machine if you don't trust the code:

```shell
devcontainer-orbstack exec git status
```

**An approved `initializeCommand` can call other files.** Those can change without a new prompt.

**`DCO_HOST_HOME` is still set.** Only shared folders exist under it.

**`isolateNetwork` needs OrbStack 2.3.0 or later.** In testing with OrbStack 2.2.5, a machine with it on could still reach another machine's ports, so `up` warns on older versions.

**`isolateNetwork` doesn't fully block Docker containers.** In testing with OrbStack 2.3.1, a machine with it on couldn't reach other machines, macOS, published container ports or `.orb.local` names, but could still reach a container directly by its IP address. The internet stays reachable.

## See also

- [Configuration](configuration.md#customizationsorbstack) - `isolated`, `mounts`, `isolateNetwork` and `forwardSSHAgent`
- [Editors](editors.md#remote-ssh) - running extensions in the machine
- [Lifecycle](lifecycle.md#names-and-state) - where choices and approvals are stored
- [Command reference](command-reference.md#up) - the `--isolated` flag
