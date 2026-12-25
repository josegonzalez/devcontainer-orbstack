# Development

This page is for working on devcontainer-orbstack itself: building it, running the tests and cutting a release.

## Building

You need Go 1.27 or later. From a checkout of the repo:

```shell
go build .
```

This writes a `devcontainer-orbstack` binary to the current directory. To run your changes without keeping a binary:

```shell
go run . help
```

## Testing

CI runs these checks on every pull request, on Linux and macOS. Run them locally first:

```shell
go mod tidy -diff
gofmt -l .
go vet ./...
go test -race ./...
```

`gofmt -l .` lists files that need formatting, so no output means it passed. The shell hook tests are skipped if zsh isn't installed.

The editor extension is plain JavaScript with its own tests, which need Node.js:

```shell
cd extension
node --check extension.js
node --test lib.test.js
```

CI also runs `govulncheck`, on pull requests and once a week, because new advisories appear without code changes.

## Building the extension

The extension is embedded in the binary, and `install-extension` installs it from there. The release build uses a hidden command to write it to a file instead:

```shell
go run . extension-vsix --output devcontainer-orbstack.vsix --version 0.1.0
```

- `--output` is required.
- `--version` is the version stamped into the extension.

## Releasing

Releases are cut from `main` by the Release workflow: Actions → Release → Run workflow, choosing a patch, minor or major bump. It:

1. runs the tests
2. tags the tested commit with the next version, so a failed test run leaves no tag behind
3. builds the macOS archives and the `.vsix` with GoReleaser
4. attests them

Release notes are grouped by pull request label, which the pr-labels workflow sets from the semantic prefix of each pull request's title.

To try the release build locally without publishing:

```shell
go run github.com/goreleaser/goreleaser/v2@v2.20.3 release --snapshot --clean
```

The results are in `dist/`.

## See also

- [Getting started](getting-started.md#installation) - installing a released version
- [Command reference](command-reference.md) - the commands users see
- [Editors](editors.md#opening-a-repo-normally) - what the extension does
