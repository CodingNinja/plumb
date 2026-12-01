# Plumb

*Keep your repository's knowledge true.*

Plumb is a native Mac app that reads the documents in your local git repositories and checks them against the code.
It works out what each document is, which one is the source of truth, what it claims and on what evidence, what was
decided and rejected, and what has drifted. Then it tells you, in plain words, when a document stops being true.

The same knowledge is there for your AI agents: Plumb serves it over MCP, a command line (`plumb`) and Claude Code
hooks, so an agent can check what was decided before it changes something.

Website and documentation: [plumb.dmann.dev](https://plumb.dmann.dev) · [docs/](docs/)

## Status

**Pre-release. There is no download yet; you can build it from source (below).**

Built: the background service that indexes your repositories and finds drift, the Mac app's screens for reading
and reviewing what it found, and the command line and MCP server for agents.

Not finished yet:
- a signed, notarised download with automatic updates;
- end-to-end testing on screen (many screenshot tests are still unreviewed);
- some v1 features, including Undo after applying a proposed change, adding several repositories at once, and
  some Settings panes.

The iPhone and iPad companion is planned for after v1. [PROGRESS.md](PROGRESS.md) has the detailed state.

## Privacy

No uploads, no telemetry, no account. Plumb never writes to your repositories on its own.

## Requirements

macOS 26, Xcode 26.6 or 27, Homebrew, git 2.36 or newer (2.45 recommended). Go is installed by `make bootstrap`.

## Build

```bash
make doctor      # what is missing
make bootstrap   # brew bundle, xcodegen, package resolve, fixtures
make install     # build Plumb, put it in /Applications and start it (REPO=<folder> also adds a repository)
```

`make install` signs the app ad hoc, links the `plumb` command into `~/.local/bin`, and registers Plumb's MCP server
with Claude Code (and Codex). `make uninstall` undoes all of it and keeps your Plumb data unless you pass
`DELETE_DATA=1`.

For development:

| Target | What it does |
|---|---|
| `make gen` | regenerate `Plumb.xcodeproj` from `clients/apple/project.yml` |
| `make test` | backend, package and Mac tests |
| `make test-apple-pkg` / `test-mac` | one test layer |
| `make ui SUITE=…` | XCUITest suites |
| `make spike-hook` | Go `plumb-hook` latency check |
| `make daemon-stop` | stop this worktree's `plumbd` LaunchAgent |
| `make lint` | token lint, DesignLint, stub lint, formatting, catalogs, zero warnings |
| `make clean` | remove build products (never your Plumb data) |

## Setting up a project

[Setting up a project so Plumb reads it well](docs/plumb-ready-repository.md) says how to lay out a project so Plumb
reads it well, for people and for agents.

## More

[Architecture](docs/ARCHITECTURE.md), [decision records](docs/adr/), [the spec](design/APP_DESIGN.md),
[PROGRESS.md](PROGRESS.md), [every decision](DECISIONS.md) and [every handoff](handoffs/index.md).

## License

[MIT](LICENSE).
