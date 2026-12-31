# Contributing to maren

Thanks for helping! maren is a small Go program with few dependencies; please keep it that way.

## Build and test

```sh
go build          # produces ./maren (maren.exe on Windows)
go vet ./...
go test ./...
```

The oar (maren's agent loop) is the module `github.com/havluma/oar`; see
[docs/oar.md](docs/oar.md) for building with it and for changing the oar.

`go test -short ./...` is the quick loop: it skips the end-to-end tests and those that
start many git or maren processes (`testmain.Slow`). CI and the tide run them all, so run
the full `go test ./...` before you commit. Test packages use `internal/testmain` from
`TestMain`: every test process gets a throw-away maren home, and `./cmd` runs each test in a
process of its own, side by side (`MAREN_TEST_SPLIT=0` runs them in one process).

Use a separate data directory while trying things, so your real sessions are untouched:

```sh
MAREN_HOME=/tmp/maren-dev ./maren new try-it --goal "..."  # PowerShell: $env:MAREN_HOME="..."
```

## Layout

| Path | What |
|---|---|
| `cmd/` | the command line (cobra commands) |
| `internal/config` | global, repo, workspace config and templates |
| `internal/session` | session records, activity markers |
| `internal/agent` | agent command lines, pi history parsing, stream rendering |
| `internal/hosts`, `internal/fleet` | friends: other machines (WSL/SSH), their care (`care.go`), merged lists |
| `internal/deck` | the console (the harbor's talk and an input box) |

## Guidelines

- Commands should be typed, discoverable and explained by `--help`; avoid hotkeys.
- External tools (git, gh, pi, ssh, wsl) are called as programs, not linked as libraries.
- Never pass user text as command-line arguments to `.cmd`/`.bat` files on Windows; use stdin or files.
- Add a test for bugs you fix when practical.
- Never hard-code the name in what people or agents read. Write fixed texts with the word
  maren, and pass them through `say`/`sayFormat`/`info`/`errorf` (`name.Say`), so they
  follow the current name; values (goals, paths, memory) are filled in afterwards, as they are.
  The program itself is `name.Binary`.

## Releases

Push a tag `vX.Y.Z`; GitHub Actions runs GoReleaser and publishes binaries.
