# Documentation

Complete documentation for devcontainer-orbstack, a CLI that runs a repo's `devcontainer.json` environment in an OrbStack Linux machine.

These docs assume you are comfortable with the macOS command line and Docker, but new to dev containers and OrbStack machines.

## Getting started

- [Getting started](getting-started.md) - why devcontainer-orbstack, installation, and your first machine

## Reference

- [Command reference](command-reference.md) - all commands, flags and environment variables

## Guides

- [Configuration](configuration.md) - where the config lives, supported keys, and the `customizations.orbstack` settings
- [Lifecycle](lifecycle.md) - when each hook runs, how base clones speed up rebuilds, and where state is kept
- [Editors](editors.md) - the companion extension, `open`, and Remote-SSH
- [Terminals and agents](terminals-and-agents.md) - how shims work, and using them outside the editor
- [Isolated machines](isolated-machines.md) - machines that only see the repo, what needs approval, and the limits
- [Networking and files](networking-and-files.md) - reaching services, SSH host keys, file watching and ownership
- [Development](development.md) - building, testing and releasing devcontainer-orbstack
