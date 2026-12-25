# Lifecycle

A dev container config can name commands, called hooks, to run at different points in a machine's life. This page explains when each one runs, and how devcontainer-orbstack avoids repeating the slow ones.

## Order of events

`devcontainer-orbstack up` follows the dev container lifecycle:

1. `initializeCommand` runs on macOS, on every `up`.
2. If the machine doesn't exist, it is cloned from a matching [base clone](#base-clones), or created from scratch:
   - **Create:** `orb create`, install features, run `onCreateCommand` and `updateContentCommand`, then save the base clone.
   - **Clone:** `orb clone` the base, then run `updateContentCommand`. This takes about a second, plus the time your command takes.
3. `postCreateCommand` runs once per machine.
4. `postStartCommand` runs whenever `up` created or started the machine. It doesn't run if the machine was already running.

`devcontainer-orbstack open` does all of this, then runs `postAttachCommand` before it launches the editor. No other command runs `postAttachCommand`.

Choosing the right hook decides how much a rebuild costs. Put slow installs that don't depend on the repo's contents in `onCreateCommand`, because the base clone keeps their result:

```jsonc
{
  "remoteUser": "root",
  "onCreateCommand": "apt-get update && apt-get install -y make",
  "updateContentCommand": "make deps",
  "postStartCommand": "make start-services",
  "customizations": {"orbstack": {"distro": "ubuntu:noble"}}
}
```

Hooks in the machine run as `remoteUser` through a login shell, in the repo directory.

## Base clones

After building a machine from scratch, devcontainer-orbstack saves a copy-on-write clone of it, named `<machine>-base`. Without it, every rebuild would download and install your features again.

`down` keeps the base clone, and `rebuild` starts from it:

```shell
devcontainer-orbstack rebuild
```

The clone is taken before `postCreateCommand` runs, so that hook's results aren't in it.

To ignore the base clone and build a new one:

```shell
devcontainer-orbstack rebuild --no-cache
```

## Config changes

The base clone is only reused while your config matches the one it was built from. devcontainer-orbstack compares a hash of these files:

- the config file
- the other files in the config file's directory, not including subdirectories
- files in the repo that `onCreateCommand` names

If the hash changes while the machine exists, `up` prints a warning and keeps using the old machine. Run `rebuild` to apply the change:

```shell
devcontainer-orbstack rebuild
```

A file that your `onCreateCommand` script calls, but that `onCreateCommand` doesn't name, isn't covered by the hash unless it is next to the config file. Use `rebuild --no-cache` after changing one.

## Environment

The machine's environment variables live in `/etc/profile.d/dco.sh`, which every login shell reads. It is rewritten on every `up`, so don't edit it. Changes to `containerEnv` and `remoteEnv` therefore apply without a rebuild, although `up` still warns that the config changed.

Variables are set in this order, so later ones can use earlier ones:

1. `containerEnv` from each feature
2. `containerEnv` from your config
3. `DCO_MACHINE`, the machine's name, and `DCO_HOST_HOME`, your macOS home directory
4. `remoteEnv` from your config

To see the result:

```shell
devcontainer-orbstack exec cat /etc/profile.d/dco.sh
```

## Names and state

Machines are named `dco-<repo>-<hash>`. The hash is 6 characters taken from the repo's full path, so two checkouts of the same repo get separate machines. Moving a repo gives it a new machine and leaves the old one behind.

State lives in `~/.cache/devcontainer-orbstack/`, or in `$DCO_CACHE_DIR` if it is set:

```text
~/.cache/devcontainer-orbstack/
├── index.json                    which repo uses which machine
├── isolation.json                isolated mode choices and approvals
├── hook.zsh                      the hook written by shell-hook
└── dco-myapp-1a2b3c/
    ├── bin/                      the shims
    ├── dco-myapp-1a2b3c.code-workspace
    └── state.json
```

`down --purge` deletes the machine's own directory and its entry in `index.json`. It leaves `isolation.json` alone.

## See also

- [Configuration](configuration.md#command-forms) - the forms a hook can take
- [Command reference](command-reference.md#rebuild) - flags for `rebuild` and `down`
- [Terminals and agents](terminals-and-agents.md#shims) - what is in the `bin/` directory
- [Networking and files](networking-and-files.md#ssh-host-keys) - how rebuilding affects SSH host keys
