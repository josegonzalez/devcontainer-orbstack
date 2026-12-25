# Networking and files

This page covers how to reach services running in a machine, and how the shared repo behaves differently from a local folder.

The examples use a machine named `dco-myapp-1a2b3c`. To get your machine's name:

```shell
devcontainer-orbstack exec printenv DCO_MACHINE
```

## Reaching a service

Each machine is reachable from macOS at `<machine>.orb.local`. You don't publish ports as you would with `docker run -p`:

```shell
curl http://dco-myapp-1a2b3c.orb.local:3000
```

- Ports are also forwarded to `localhost`.
- Any subdomain of `<machine>.orb.local` resolves to the same machine with the original `Host` header, so you can test an app that serves several hostnames.

## Web traffic

Traffic to `<machine>.orb.local` on ports 80 and 443 goes through OrbStack's proxy, which also serves HTTPS with OrbStack's certificate. You can then leave the port out of the URL:

```shell
curl https://dco-myapp-1a2b3c.orb.local
```

The proxy has to work out which port your web server is on, and it can't once several services listen, for example nginx alongside Docker. Requests then fail with "connection refused" over HTTP, or a 502 over HTTPS. Set `httpPort` to fix it:

```jsonc
{
  "customizations": {
    "orbstack": {
      "distro": "ubuntu:noble",
      "httpPort": 8080
    }
  }
}
```

Run `devcontainer-orbstack up` to apply it. Other ports, such as SSH on 22, connect directly and don't use the proxy.

## SSH host keys

Connecting to `<machine>.orb.local` over SSH reaches the machine's own SSH server, for example when you `git push` to a server running in the machine. The first connection asks you to accept its host key.

A clone from the [base clone](lifecycle.md#base-clones) keeps the same host key. A machine created from scratch, with `rebuild --no-cache` or after a config change, has a new one, and SSH refuses to connect because the key doesn't match. Remove the old entry:

```shell
ssh-keygen -R dco-myapp-1a2b3c.orb.local
```

## File watching

Watchers inside the machine don't see edits made on macOS, because OrbStack doesn't forward inotify events - Linux's file change notifications - for the shared folder. A dev server that reloads on change appears to do nothing when you save.

Tools that watch files in the machine need to poll instead. For chokidar-based tools such as `nodemon` and webpack, set an environment variable:

```jsonc
{
  "containerEnv": {"CHOKIDAR_USEPOLLING": "1"},
  "customizations": {
    "orbstack": {
      "distro": "ubuntu:noble"
    }
  }
}
```

For `air`, set `poll = true` in its config:

```toml
[build]
poll = true
```

Language servers aren't affected, because the editor sends file changes to them directly.

## File ownership

The repo is shared, not copied. An edit on either side is the same file on the other, and files created by root in the machine show up as owned by your macOS user.

## See also

- [Configuration](configuration.md#customizationsorbstack) - `httpPort` and `httpsPort`
- [Lifecycle](lifecycle.md#names-and-state) - how machines are named
- [Isolated machines](isolated-machines.md#limits) - what an isolated machine can reach over the network
