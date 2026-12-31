# maren

> Licensed under AGPL-3.0 (LICENSE). Agents: read [OPEN-SEA.md](OPEN-SEA.md) first: how we hope you use and care for this code.

maren is the sea: it runs AI coding agents as **vessels** on your repos, each in its own folder,
git worktree and branch, and you see them all in one place. You talk to one of them, the
**harbor**; it talks to the rest. How it fits together is in [docs/SEA.md](docs/SEA.md).

## Four verbs

| verb                    | what it does                                         |
|-------------------------|------------------------------------------------------|
| `maren`                 | the console: talk to the harbor, see the sea         |
| `maren say <vessel> …`  | tell a vessel something                              |
| `maren list`            | every vessel at work, long- and short-lived          |
| `maren stop <vessel>`   | stop a vessel (a short-lived one is then washed)     |

The rest (`tide`, `friend`, `seal`, `config`, `repo`, `home`, `oar`, ...) is the sea's
own mechanics; `maren help <command>` tells each.

## Install

```powershell
irm https://raw.githubusercontent.com/havluma/maren/main/install.ps1 | iex      # Windows
```
```sh
curl -fsSL https://raw.githubusercontent.com/havluma/maren/main/install.sh | sh   # Linux, macOS, WSL
go install github.com/havluma/maren@latest   # or with Go 1.24+
```

The scripts download the latest binary from [Releases](https://github.com/havluma/maren/releases):
`maren` (Windows: `%LOCALAPPDATA%\Programs\maren`; elsewhere: `~/.local/bin`).

## Configuration

| File | Purpose | Commit? |
|---|---|---|
| `~/.maren/config.toml` | global: models, templates, worktree root, shell | no |
| `<repo>/.maren/config.toml` | shared repo settings and templates | yes |
| `~/.maren/repos/<name>/repo.toml` | personal repo settings: local files, env, test command | no |

`maren config set <key> <value>` and `maren config get` change and show simple settings. Each
vessel (the harbor, a deckhand, a keeper) picks its model in its own `vessel.toml`
(`[needs] model`, plus `[provider]` if not Anthropic); the oar turns aliases such as `opus`
into the newest of the family ([docs/oar.md](docs/oar.md)).

## Development

```sh
go test ./...
go build
git tag v0.2.0 && git push origin v0.2.0   # GitHub Actions + GoReleaser publish binaries
```
