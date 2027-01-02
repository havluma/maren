# The oar: maren's own agent

maren has one line for "an agent" (`agent.Driver` in `internal/agent/driver.go`): start a turn
with its events streaming as they come, add a message to a running turn, stop it, read its
conversation, compact it. Two drivers sit behind it:

- **pi** (`agent.Pi`): pi run as a process, as maren always did (headless with its JSON stream,
  or RPC mode when messages can be added). The default everywhere.
- **the oar** (`agent.Oar`, driving the module `github.com/havluma/oar`): maren's own, in Go, in
  the same binary, no npm.

## The module `github.com/havluma/oar`

The oar lives in its own repo, with its
history (it was `oar/` in this repo until #178). It imports only Go's standard library and nothing
of maren (maren imports it, never the other way; `TestImportsNothingOfMaren` guards that); maren
requires a version of it in `go.mod` (a tag, or a commit as a pseudo-version). Since #190 the oar
stands on its own (its own `cmd/oar` command, home and login) and knows nothing of maren, so maren
sets what it leaves to its caller: `Config.Trusted` (`agent.Trusted`: `maren` and `maren` count as
only looking in the islands' worktrees), `Config.AskHow` (`agent.AskHow`: the question tool is
`maren question`) and `Subscription.Relogin` (`maren oar login`). Its API is small (see the package doc):

- `oar.Open(ctx, oar.Config{Dir, Model, File, Guide, Skills, Env, Ask, ...})` starts a session in a
  folder, going on from its conversation file. An error means it did not start.
- `session.Turn(ctx, prompt, add, on)` runs one turn: its `oar.Event`s go to `on` as they happen
  (text, tool calls and results, an added message arriving, a compaction), each `oar.Added` on
  `add` reaches the running turn, and cancelling `ctx` stops it.
- `session.Compact(ctx)` compacts now; `oar.Ask(ctx, cfg, system, prompt)` gets one answer with no
  tools (the whale, the girl).
- `oar.Line` is the conversation format; `oar.Model` is the model it talks to: `oar.Anthropic`
  (the default), `oar.OpenAI` (any OpenAI-compatible `/chat/completions` endpoint), and
  `oar.PlainTools` / `oar.WithToolFallback` for models without native tool calling.
- `oar.Credentials` (`Apply(req)`, `Name()`) authorizes each request to Anthropic: the driver never
  knows where a key lives. `oar.Key` is an API key from one place, `oar.First(...)` tries sources
  in order; `Config.Auth` sets them (nil: `ANTHROPIC_API_KEY` of the session's environment). Another
  way to authorize plugs in as another implementation.

### Building maren with a private fork

If you use a private fork of the oar (or of maren's other modules), set `GOPRIVATE` to its module
path (`go env -w GOPRIVATE=<your module path>/*`) and give git access to it, so Go fetches it with
git instead of the public proxy and checksum database.

### Changing the oar

1. A PR in the oar's repo (its CI runs `go vet` and `go test` on ubuntu and windows).
2. Once merged, tag the next version on its main: `git tag v0.2.1 && git push origin v0.2.1`.
3. In maren: `go get github.com/havluma/oar@v0.2.1 && go mod tidy`, and a PR as usual. (The
   dependency tide's `go get -u ./...` also picks up a newer tag.)

The oar is public: maren pins it at v0.2.0 (`go get github.com/havluma/oar@v0.2.0`), and fetching
it needs no `GOPRIVATE`.

To work on both at once, clone both side by side and make a Go workspace in their parent folder
(never committed): `go work init ./maren ./oar`. maren then builds with your local oar; tag and bump
as above before maren's PR, since CI and the tide build without the workspace.

`agent.Oar` in maren fills the `oar.Config` from the driver's `Spec` (maren's guide, skills and
paths; a model family such as `sonnet` resolved to its newest model) and renders the oar's events
as pi's are rendered.

## Providers and roles (#142)

> **Gone since WINDOW 11 (Nov 2026).** maren keeps no roles, `harbor_model`,
> `agent_driver`, `allow_old_models` or `[providers]`: each vessel names its model in its
> `vessel.toml` (`[needs] model`, and `[provider]` if not Anthropic), and the oar turns
> an alias (`opus`, `sonnet`, `haiku`) into the newest of its family (`oar.ModelAliases`).
> No model or `"default"` is the oar's default, the newest Sonnet. A chore writes its
> `--model` (else `sonnet`) into its deckhand's `vessel.toml`; `vessel spawn` writes
> `sonnet` when the staged one has none. This section and "Choosing the driver" below
> are history.

Every role picks its model as `provider:model`:

```sh
maren config set model.deckhand anthropic:opus     # the oar on Anthropic, with an API key
maren config set model.talk vant:qwen3:8b          # the oar on friend vant's Ollama (over Tailscale)
maren config set model.talk ollama:llama3.2        # a free-named role, this machine's Ollama
maren config set model.deckhand claude-code:opus   # the official Claude Code CLI, signed in by you
maren config set model.harbor pi:<model>           # pi as pi, with the providers configured in pi
maren config set model.harbor oar                  # the harbor on the oar (see "The harbor on the oar")
maren config set model.whale -              # back to the older settings or the default
maren config get                            # roles, providers, where they run, keys (names only), a ping
maren chore --model vant:qwen3:8b "..."     # one chore on a given model
```

The providers are drivers of four kinds:

- **anthropic**: the oar on Anthropic's Messages API with your own API key, from two sources in
  order: the keyring's `anthropic` entry (`maren seal set anthropic`: maren's keyring in the system's
  secret store), then `ANTHROPIC_API_KEY`. Nothing else: the oar never reads
  another tool's login files, and the commands its tools run never see a model key.
- **openai**: the oar on any OpenAI-compatible endpoint with tools: built in are `openai`,
  `openrouter`, `ollama` (localhost:11434), `lmstudio`, `llamacpp`, and every friend under its own
  name (its Ollama on port 11434). Tools go the native way; a model without them (Ollama says
  "does not support tools") is asked through a plain JSON protocol instead: the tools are described
  in the system prompt and the model writes a ` ```tool ` block, which never shows as text.
- **claude-code**: the official, unmodified Claude Code CLI (`claude -p --output-format
  stream-json`) run as a process, one turn at a time, signed in by you with your own account or
  API key through Anthropic's own flow. maren never reads, stores or passes on its credentials,
  never changes the binary and never presents itself as another client. The oar's guards do not
  hold there: Claude Code's own permission rules do (a chore may use Bash, Read, Edit, Write, Glob
  and Grep, in its folder and the folders given with `--add-dir`). Its model: `claude-code:opus`,
  `claude-code:sonnet` ..., or `claude-code` for its own default. It runs only when a role or a
  chore names it; not signed in or expired, the turn fails and says to run `claude login`. `command` and `args` in
  `[providers.claude-code]` point at another installation.
- **pi**: pi as pi, with the providers configured in pi; only a `pi:` model goes to it. It is not a
  way to use a Claude subscription: see below.

More providers, or changes to the built-in ones, go in `config.toml`:

```toml
[providers.azure]
kind = "openai"
base_url = "https://my-res.openai.azure.com/openai/v1"
key = "AZURE_OPENAI_KEY"     # the key's name (keyring, else environment), never the key
key_header = "api-key"

[providers.vant]             # a friend's llama.cpp instead of its Ollama
friend = "vant"
port = 8080
tools = "json"               # the plain JSON protocol from the start
```

Roles: `harbor`, `deckhand`, `whale`, `girl`, `island`, and any free name (`talk`). Their
settings live in `[roles]`. A role without one keeps the older settings (`harbor_model`,
`[agent_driver]`), else its default: the newest Anthropic model with
an API key (so with a key the whale and the girl are billed to it too; `maren config get` says
which roles run on it). Every role on the oar, whether named (`maren config set model.<role>
anthropic:...`, a provider's model, a chore's `--model`), a default or an older setting, keeps its
turns on the oar (#166): when the oar cannot start (no login, a provider's key missing) or answer
in time, it says so plainly with what to do (`maren oar login`, or `maren config set model.<role> ...`),
and neither pi nor Claude Code takes the turn. So a machine without the oar's login (or an
Anthropic key) needs one for its deckhands, the whale and the girl, or gives them a `pi:` model
(or `[agent_driver] deckhands = "pi"`). Claude Code never takes over by itself: it runs only for a role that names it
(`claude-code:...`), and when its login is missing or expired the turn fails with a plain
"run 'claude login'". The islands run on pi, on the oar or on Claude Code, after their model
(`pi:`, `anthropic:`/`oar` or any oar provider, `claude-code:`), and new islands take `[roles] island`
when their template names no model (see "Islands on the oar" and "Islands on Claude Code" below).
The harbor and the islands run on pi unless their role (or model) names another (below).

Small local models are never picked by default. They are meant for roles that look things up and
talk (the whale, the girl, `talk`); `maren config set model.<role>` says so when one is given to a role that acts.
The oar's tools hold the same lines (`oar.Guard`) whichever model drives them (Claude Code and pi
have their own rules), and every sign
(UTF-8) comes back as written on each driver. `go test ./oar -run Live` runs a real tool turn on an
endpoint (`MAREN_LIVE_OPENAI=http://vant:11434/v1 MAREN_LIVE_MODEL=qwen3:8b`).

## Claude accounts: only through Claude Code itself

Anthropic's terms for Claude Code
([code.claude.com/docs/en/legal-and-compliance](https://code.claude.com/docs/en/legal-and-compliance),
"Authentication and credential use", read 11 Nov 2026) say:

> Anthropic does not permit third-party developers to offer Claude.ai login into their own
> applications, or to route requests through Free, Pro, Max, or Ultra plan credentials on behalf
> of their users. Moreover, developers may not collect, store, or intermediate Claude.ai
> credentials or session tokens — sign-in to a Claude account must complete through Anthropic's
> own flow.

> Nor does it prevent an end user from signing in to the unmodified Claude Code binary with their
> own Claude subscription [...]

and, for running Claude Code inside a product:

> The Claude Code binary must not be modified. Claude Code must be installed and run as published
> by Anthropic, and customers may not remove, disable, or restrict any authentication method built
> into it (including methods that permit signing in with a Claude account or the user's own API
> key).

So maren uses Anthropic's models in two ways only: the oar with your own API key, and the
unmodified `claude` CLI that you signed in to yourself. maren does not offer a Claude login, does
not read, store or pass on Claude credentials or tokens (the oar no longer reads pi's `auth.json`,
which can hold them), does not route requests through a subscription in any other tool, and does
not present itself as another client. pi stays as pi, with the providers configured in pi; maren
never hands it an Anthropic model of a role (only `pi:` models).

### The exception: the oar's own Claude login (`maren oar login`, #146)

Going against the terms above was a deliberate choice: the oar can also sign in to your own
Claude subscription (Claude Pro/Max). It is opt-in: nothing changes until you run
`maren oar login`. The account is yours, and so is the risk Anthropic's terms put on it.

- `maren oar login` runs Anthropic's sign-in (OAuth with PKCE, Claude Code's client) in your
  browser, with a small server on this machine for the answer; `--manual` where there is no
  browser: sign in anywhere and paste the code Anthropic shows. `maren oar status`. In the console, type `!!maren oar login`: it gets the whole terminal
  (paste the code there) and nothing of it is kept.
- The login is kept in the oar's own file: `OAR_AUTH_FILE`, else `oar/auth.json` in your config
  folder (`%AppData%`, `~/Library/Application Support`, `~/.config`), readable by you only, never
  in maren's home and never another tool's file (`providers.AuthFile`). Its token is refreshed by
  itself when due, under a lock on the file, so the deckhands running at once share one login.
- The standalone `oar` command logs in on its own (`oar login`); maren's vessels use
  `maren oar login`, and maren ignores `OAR_HOME` (the oar command's own folder).
- It is one `oar.Credentials` source (`oar.Subscription`), first in the anthropic provider's
  `oar.First(...)`: the login, then the keyring's `anthropic`, then `ANTHROPIC_API_KEY`. Without a
  login it has nothing to give and the next source counts, as before.
- With it the oar presents itself as Claude Code, which a subscription requires: bearer token,
  Claude Code's betas and user agent, and its line first in the system prompt.

## Choosing the driver (the older setting)

```toml
# ~/.maren/config.toml
[agent_driver]
deckhands = "oar"   # the harbor's background chores (maren chore); the default
whale     = "oar"   # the whale's words
girl      = "pi"    # the girl in the red dress
# default = "oar"   # every use not named
```

Uses: `harbor`, `deckhands`, `whale`, `girl`, `islands`. The deckhands take the oar by default
(#131; `deckhands = "pi"` keeps them on pi), every other use pi. This older setting moves only
the deckhands, the whale and the girl; the harbor goes to the oar only through its role
(`maren config set model.harbor oar`), and the islands go to the oar or Claude Code only through
their model (below), whatever the setting says. When the oar cannot start (no login or key),
nothing else takes the chore (#166): it fails and says what helps.

## What the oar is

- **Model:** Anthropic's Messages API or an OpenAI-compatible endpoint, streamed, retried when
  overloaded. Its model is the role's (see above): the chore's `--model`, else `[roles] deckhand`,
  else `harbor_model`, else the newest Sonnet; the whale's and the girl's likewise; on Anthropic a
  family (`haiku`) means its newest model, elsewhere the model id is taken as it is.
  An old fixed Claude id (`claude-opus-4-1`) moves up to the newest of its family, and an id the API
  answers 404 for is tried once more with it; the turn log and a chore's report say so, and an
  island's setting becomes the family (`opus`). `allow_old_models = true` keeps ids as they are (#239).
- **Login:** through `oar.Credentials`: Anthropic's from the oar's own Claude login when you made
  one (`maren oar login`, see above), then the keyring's `anthropic`, then `ANTHROPIC_API_KEY`;
  another provider's by the name in its settings. It never reads another tool's login files.
  Without credentials the turn does not start and says so; nothing else takes it (#166).
- **Tools:** `bash`, `read` (text, and pictures: png, jpg, gif, webp, shown to the model; one too
  large is scaled down), `edit` (exact text replacement, unique and not overlapping, several in
  one call), `write`, `grep` and `glob` for islands (#171), and `question` where there is a session to ask for (`maren question` as a
  tool). `bash` runs in bash: on Windows Git for Windows' bash (found beside `git`, or in Program
  Files; never WSL's `bash.exe`), else `cmd`; `OAR_SHELL` names another. Its timeout is the
  call's `timeout` in seconds (default 30 minutes).
  The paths are kept inside the working folder by the tools themselves (links followed;
  `..`, `~` and absolute paths outside are refused); a deckhand with a repo reads the user's
  checkout but changes only its own work folder. `bash` refuses `rm -rf` (and its Windows forms),
  force-pushes, global git config and printing the environment or a secret variable outright.
- **The vessel holds the harbor's lines itself** (`oar.Guard`; a guard on what a command says,
  not a sandbox): for a deckhand maren's home (`~/.maren`, and `~/.maren` when it is there) is
  *protected*: `write`, `edit` and `bash` (a redirection into it, or a command that changes files
  naming it) are refused there, except the deckhand's own work folder; reading it is fine. Even
  the shared words (`harbor/WORDS.md`) are the harbor's alone: a deckhand suggests a word with a
  `WORD: <word>: <meaning>` line in its answer, and the harbor's state shows it for the harbor to
  add (`oar.Guard.Allow` exists for callers that want to open a file, maren opens none). Secrets files are never read or written by any
  tool: `.env*` (not `.env.example`), keys and certificates, `auth.json`, `.netrc`, `.npmrc`,
  credentials, anything in `.ssh`, `.gnupg`, `.aws`, `.azure`, gh's config, and maren's
  `server-token`.
- **Limits:** a turn makes at most 200 model calls and uses at most 2M tokens (read and written,
  cached or not; a deckhand's chore is one turn: `chore_max_tokens = "500k"` in config.toml, or
  `maren config set chore_max_tokens 1M`, `none` for no limit). At a limit it stops cleanly: its
  last tool results go with one request to call no more tools and say what is done and what is
  left, and that is its answer (`oar.ErrLimit`). The chore reports it as stuck ("stopped at its
  limit, after 2M tokens …: <what it says>"), not as a failure.
- **Steering:** a message added to a running turn goes into the next step, and is marked as
  arrived (`agent.AddedMark`), like pi's steer; one that comes after the last answer starts
  another step.
- **Instructions:** maren's guide for the work (with the repo's memory and the brief in it, and
  the shared words of `~/.maren/harbor/WORDS.md` as a short legend), the skills as a list to read
  when a task matches, and the project's `AGENTS.md` / `CLAUDE.md`.
- **Every sign carried:** text goes through as UTF-8 byte for byte (the conversation file keeps
  `<`, `>` and `&` as written; output cut at a limit never splits a character). Only the console
  takes control characters out where it shows a line.
- **"I don't know":** a deckhand may end with `UNSURE: …` (shown as unsure, not as a failure); the
  question tool takes `sure: unsure | dont_know`, as `maren question --unsure / --dont-know` does.
  Such a question is never answered with its suggestion by itself: it goes to the harbor.
- **Compaction keeps the decisions:** from 150k tokens of context the conversation is replaced
  by its brief: the task as first given and every decision on the way (messages added, questions
  answered) word for word, then the model's own summary of what is done and what is left.
  The harbor compacts as pi did (`Config.Checkpoint`): a checkpoint in pi's format (goal,
  constraints & preferences, progress, key decisions, next steps, critical context), updated
  from the one before, with its latest turns (about 20k tokens) kept word for word; during a
  turn the turn's message follows the checkpoint word for word.
- **Thinking:** on Anthropic's models the oar can think before it answers (`Config.Thinking`:
  minimal, low, medium, high as pi counts them, or the level after the model, `opus:high`). The
  thinking streams to the console as pi's does and is kept, with its signature, in the
  conversation. The deckhands, the whale and the girl do not think (as before); the harbor does.

## Its conversation

One JSON object per line, one line per event, short plain keys, in
`<agent dir>/<id>.oar.jsonl` (a deckhand: `~/.maren/chores/<name>/agent/chore-<name>.oar.jsonl`):

```
{"at":"…","ev":"start","model":"claude-sonnet-5-6","dir":"/home/me/api"}
{"at":"…","ev":"user","text":"Your chore, handed to you by the harbor …"}
{"at":"…","ev":"assistant","text":"I merge 131 first.","thoughts":[{"text":"…","sig":"…"}],"calls":[{"id":"t1","tool":"bash","args":{"command":"gh pr merge 131"}}],"stop":"tool_use"}
{"at":"…","ev":"usage","in":5120,"out":64,"cache_read":4800,"cost":0.0031}
{"at":"…","ev":"result","id":"t1","tool":"bash","text":"✓ Merged","error":false}
{"at":"…","ev":"added","text":"skip 134, it waits for review"}
{"at":"…","ev":"compaction","summary":"This conversation was compacted. Your task …"}
```

maren's readers (`agent.Transcript`, `ReadStats`, `LastState`, `TurnsSince`) read `oar.Line` as they
read pi's, so costs and states work on it as they are.

## The harbor's own part

`~/.maren/harbor/SELF.md` is the harbor's alone: maren reads it into the harbor's instructions
under the heading "My own part" and never writes it (a deckhand's tools cannot either). Only its
first 8 KB are read; when it is longer, the harbor's state carries a warning so it shortens it.

## The harbor on the oar (#149)

```sh
maren config set model.harbor oar             # the oar on Anthropic: harbor_model's family, else the newest Sonnet
maren config set model.harbor oar:opus:high   # a model, with its thinking level
maren config set model.harbor anthropic:opus  # the same, written out (any oar provider works)
maren config set model.harbor -               # back to pi, as before (one command)
```

pi stays the default: without `[roles] harbor` (or with a `pi:` model) nothing changes. Set to the
oar, every turn of the harbor runs on it, in maren's own process:

- **Console turns** (`maren harbor <message>` from the console's input line): streamed into the
  harbor's pane as pi's are, its thinking and tool calls drawn the same way; what you add while it
  answers reaches the running turn.
- **Listening turns** ("news from the sea") and the morning catch-up run on it too; an answer of
  their words show dimmed as the harbor's thinking; it speaks to the captain with its answer tool (a line to the captain in its voice, which the console follows).
- **Instructions:** the same as pi gets: maren's harbor guide (with our memory, the journal,
  SELF.md and WORDS.md), the skills as a list, the folder's `AGENTS.md`/`CLAUDE.md`. Only the first
  line differs ("You are the harbor ... running on the oar").
- **Guards:** the deckhands' lines, held by the tools: `rm -rf` (and its Windows forms),
  force-push, global git config and printing secrets are refused; maren's home is changed by hand
  only in the harbor's own folder (memory, journal, SELF.md, WORDS.md, its view) and the
  skills folders (`repos/<repo>/skills`), the rest only through maren's commands. Unlike a
  deckhand the harbor may look into the islands' worktrees (`oar.Guard.Look`): `cd` there, `git
  status/log/diff/show/blame ...`, `ls`, `cat`, `grep`, `find`, `gh pr view` and other commands
  that only read; once a command has gone into a worktree, anything that may change files
  (`rm`, `git commit`, `sed -i`, `npm install`, a redirection into a file, `bash -c ...`) is
  refused. It may read your home, maren's home, the temp folder and every repo's checkout;
  secrets files never. (A guard on what a command says, not a sandbox.)
- **The state as a change:** every message carries maren's state of the work (~30 KB). On the
  oar the first message of the conversation gets it whole (drawn by the harbor's `VIEW.tmpl`, or
  the default view), later ones only what changed since the harbor's last message: per section,
  `new:`, `changed:` and `gone:` lines (a line that changed only with the clock, "last activity
  5m ago", did not change), or "Nothing changed.". The whole state comes again after a compaction
  and when the conversation went on elsewhere (another machine, pi). What it last got is kept
  beside the conversation (`<agent id>.state.json`). The `sea` tool gives the state fresh: all of
  it, one section (`todo`, `needs`, `working` ...) or one island (its name or ref). pi still gets
  the whole state with every message.
- **Anchors:** `~/.maren/harbor/ANCHORS.md` (the harbor writes it, at most 4 KB) holds the lines
  that must never be summarised away: the harbor's own lines, the captain's standing rules. Every
  compaction puts them word for word above its summary (`oar.Config.Anchors`), as they are in the
  file at that moment; the summary is written around them, never instead of them. Past 4 KB only
  the start is kept and the harbor's state warns it.
- **Marks (`keep`, #198):** the harbor and the islands on the oar have the oar's `keep` tool: the
  agent marks a short text of a kind (`decision` with its reason, `promise`, `open` thread,
  `lesson`), with an optional `until` (`2026-12-01`, `3h`, `2d`), and drops marks it no longer
  needs. Every compaction keeps the live marks word for word: the anchors first, then the marks by
  kind, then the summary; just before a compaction the agent gets one short turn to drop marks.
  Together they hold at most 4 KB (a mark past that is refused, never cut). The harbor's marks are
  `~/.maren/harbor/harbor.keep.json`: in its ignore list, so never in its git or on
  `harbor_remote` (their text may hold customer details), and they travel between machines with
  its conversation. An island's are beside its conversation in its session
  (`<agent dir>/<agent id>.keep.json`) and go with it. Deckhands, Utter, the whale and the girl
  have no `keep`. To look: `oar keep list --file ~/.maren/harbor/harbor.keep.json` (`--drop k3`
  lets one go).- **Conversation:** `<harbor agent dir>/<agent id>.oar.jsonl`, beside pi's. The first time the
  oar takes the harbor it starts from pi's conversation: pi's latest checkpoint and what was said
  after it (the newest 40 KB), so it goes on where it was. It travels between machines with the
  harbor as pi's did (`maren harbor --where`): the oar's is compared with the oar's, pi's with
  pi's, and the newer wins whole.
- **Credentials:** the anthropic provider's `oar.Credentials` as set up on the machine (the oar's
  own login, the keyring's `anthropic`, `ANTHROPIC_API_KEY`). When none is there (or the provider's
  key is missing), the oar does not start and nothing is sent; the console says so plainly
  ("the oar could not start: ..."), and nothing else takes the turn (#166). `maren config get` names the credential it really uses: "your
  Claude login (oar)", or "your API key (<where>)" only when a key is used.
- **Time limits (#166):** a turn in which nothing moves for `harbor_oar_wait` (default 2m: no
  word from the model, no tool, no compaction, no login refresh) or that runs longer than
  `harbor_oar_limit` (default 20m) is stopped; the console says "the oar did not answer in N s:
  <where it stood>". Nothing else takes the turn: the message is kept to be sent again (the
  console's history, Ctrl+Up) and the harbor's queued messages go back in its queue. The same
  for a turn that fails (the model refuses, the login is gone). The oar never waits for pi to name a model (`models.NewestNow`).
- **Its log:** `maren harbor --log [--last N]` shows the harbor's turns on the oar from
  `<harbor agent dir>/harbor-turns.log`: when, model, credential, the size of each request, when
  the model took it, its first token, its usage, retries and why, tools and how long they took,
  compactions, login refreshes, errors, and how the turn ended. Never what was said, never a
  secret (error texts are scrubbed).

- **maren's commands as tools (#151):** `say`, `answer`, `later`, `wait`, `chore` and `claim` are typed
  tools. Each runs maren's own binary with its words as
  arguments, never through a shell (no quoting, no `cygpath`), long text (a message, an answer, a
  chore, an issue's body) on its standard input (`--file -`, `--body-file -`), and answers with a
  small JSON result: `{"status":"delivered"}` or `queued`, `{"status":"created","number":152,"url":…}`,
  `{"status":"merged","sha":"ea30abe1"}`, `{"status":"started","deckhand":…}`, always with what the
  command `said`. A command that fails is the tool's error, with its output.
- **Its spinner (#157):** while the harbor answers on the oar's loop (an `anthropic:` or `openai:`-kind
  model) the console shows its own swell `∙ ∘ ○ ◯ ○ ∘`; on `pi:` or `claude-code:` maren's own spinner,
  the sea `~ ≈ ≋ ≈` (as everywhere else it spins), both at one speed. Picked from `[roles] harbor` once per turn.
- **Talking while work runs:** the harbor's `bash` and these tools run as jobs (`oar.Jobs`): each
  in a runner of its own (`maren harbor-job <folder>`, hidden), its files in
  `<harbor agent dir>/jobs/<id>/` (`job.json`, `in`, `out`, `done.json`). A call waits for its job up
  to a minute; past that the job goes on away, on its own in the background, and the turn gets its handle and
  its output so far at once, so the harbor answers the captain. When the job ends its result (how it ended,
  the end of its output, where the rest is) comes back as news of kind `back`, which wakes the
  harbor for a listening turn at the server's next look, like its own tides (also with
  `harbor_listen = false`; `maren wake harbor --when back` waits for it). Stopping a turn stops a job that
  has not gone away; one that went away runs to its end or its timeout. Folders of jobs that ended
  are removed after a week.
- **Recall:** `recall` searches the harbor's folder: every markdown file (journal, memory,
  VESSEL.md, SELF.md, WORDS.md, ANCHORS.md ...) cut into passages (a list item with its lines, a
  paragraph, under its heading), and its git history (the lines commits changed or took out, the
  commit messages). Plain word search: the question's words without the small ones, cut to their
  stem, rarer words counting more, the newer first among equals. It gives about eight short
  passages, each with its date (from its text, its heading, the journal's day and time, or the
  commit) and where it is.

What the oar does not do for the harbor (pi does):

- `maren harbor` without a message (pi's own terminal) is refused while the harbor is on the oar:
  it would open pi's older conversation. Talk to it in the console.
- No extensions, no web search or fetch, no MCP, no `/` commands, no model switching inside a turn.
- The two conversations are not merged: going back to pi (`maren config set model.harbor -`) goes on from
  pi's own conversation, as it was when the oar took over, and the oar, set again, goes on from
  its own file (what was said on pi meanwhile it does not see). Our memory and journal hold what
  lasts, on both.
- Stopping a turn from the console ends maren's process; a command the harbor started in bash at
  that moment may run on (as with pi).

## The harbor on Claude Code (#154)

```sh
maren config set model.harbor claude-code:opus     # the newest Opus, through your own Claude login
maren config set model.harbor claude-code:sonnet   # the newest Sonnet
maren config set model.harbor pi                   # back to pi (or anthropic:opus for the oar): one command
```

`maren config get` says it plainly: the harbor runs on Claude Code (your Claude login). Every turn
of the harbor (console turns, listening turns, the catch-up) runs the official `claude` program
headless (`claude -p --output-format stream-json`), signed in by you; maren never touches its login.
It runs without `ANTHROPIC_API_KEY` and `ANTHROPIC_AUTH_TOKEN`, so it always uses that login and
never bills an API key (deckhands on Claude Code keep their environment as it is).

- **One session:** the first turn starts a Claude Code session, every later one goes on with it
  (`--resume <id>`). A copy of its transcript is kept beside pi's and the oar's conversations
  (`<harbor agent dir>/<agent id>.claude.jsonl`), so it travels with the harbor between machines
  (compared with Claude Code's only) and survives restarts; before a turn it is put back where
  Claude Code looks for it (`~/.claude/projects/<folder>/`, or `CLAUDE_CONFIG_DIR`) when it is not
  there. When the session cannot be resumed at all, a new one starts, with the earlier talk in brief
  and the whole state. A new session starts from pi's or the oar's latest conversation in brief.
- **Instructions:** the harbor's guide (memory, journal, SELF.md, WORDS.md), the skills and
  ANCHORS.md go to Claude Code's system prompt every turn (`--append-system-prompt-file`), so
  Claude Code's own compaction never loses the anchors.
- **The state as a change**, as on the oar: whole on the session's first turn and after a
  compaction, then what changed; `maren harbor-tool sea [section|island]` gives it fresh.
- **Guards:** Claude Code's tools (Bash, Read, Edit, Write, Glob, Grep) under the harbor's lines on
  the oar: a PreToolUse hook (`maren harbor-tool guard`) judges every call with `oar.Guard`
  (rm -rf, force-push, global git config, secrets refused; writes in maren's home only in the
  harbor's own folder and the skills; the islands' worktrees read-only, also for a later command
  while Claude Code's shell is still in one: `oar.Guard.CommandAt`), permission rules deny the
  same commands, and WebFetch, WebSearch and Task are not allowed. The settings and the guard are
  written to the harbor's agent folder each turn (`claude-settings.json`, `claude-guard.json`).
- **Streaming:** the answer, tool calls and failures are drawn in the harbor's pane message by
  message. What you add while it answers goes in after the turn.
- **Missing:** without `claude` on PATH, not signed in, or a Claude Code too old for these options,
  nothing is sent and pi takes the turn; the pane says why.

## Islands on Claude Code (#156)

```sh
maren config set model.island claude-code:opus     # new islands: the newest Opus, your own Claude login
maren config set island.<island>.model claude-code:sonnet # one island (from its next turn)
maren config set island.<island>.model pi:<model>      # back to pi for that island
```

or per template, in `repo.toml` / `config.toml`:

```toml
[templates.default]
model = "claude-code:opus"
```

An island whose model is `claude-code` or `claude-code:<model>` runs the official, unmodified
`claude` program, signed in by you; every other model stays pi's. maren never reads, stores or
passes on Claude Code's credentials: its `claude` runs without `ANTHROPIC_API_KEY` and
`ANTHROPIC_AUTH_TOKEN`, so it uses your Claude login (as `maren config get` says).

- **One session per island**, resumed turn after turn and after restarts (`--resume`). A new one
  gets its id from maren (`--session-id`), written before the turn in the island's agent folder
  (`<agent id>.claude`: the session and its folder), so the console follows Claude Code's own
  transcript (`~/.claude/projects/<worktree>/<session>.jsonl`, or `CLAUDE_CONFIG_DIR`) while it is
  written: working or waiting, the conversation's size, the model that answered, follow-ups,
  the island's states. After every turn a copy is kept beside it (`<agent id>.claude.jsonl`); it is put back where Claude Code looks when it is not there (another
  machine). A session that cannot be resumed at all is started again with the earlier talk in
  brief.
- **Instructions:** maren's guide for the work (the repo's memory, the brief, WORDS.md, as pi gets
  them) and the skills as a list go to Claude Code's
  system prompt every turn (`--append-system-prompt-file`, from `<session folder>/claude-system.md`),
  so its own compaction never loses them. The skill folders are added with `--add-dir`.
- **Tools:** Claude Code's own (Bash, Read, Edit, MultiEdit, Write, Glob, Grep, LS, TodoWrite,
  NotebookEdit, WebFetch, WebSearch) under Claude Code's permission rules, in the worktree and the
  skill folders.
- **Guard:** every tool call goes by maren's guard hook first (a PreToolUse hook,
  `maren harbor-tool guard`, hidden; its settings in `<session folder>/claude-settings.json`), the
  harbor's on Claude Code: no recursive force delete (`rm -rf` and its Windows forms), no
  force-push, no global git config, no secrets read or printed (secret files, maren's token and
  keyring, the whole environment). Unlike the harbor's it keeps no folders. It holds headless turns,
  `attach` and the look back of `refresh`/`learn`. Islands on pi have no such guard.
- **Headless turns** (an auto run's work, review and checks, the PR's text) run
  `claude -p`, rendered as pi's. Messages queued for it (`say`, `answer`) go in first.
- **Its background agent** (`say`, `answer`,
  `refresh --start`) is `maren claude-island <island>` (hidden): it speaks pi's RPC to the server
  and runs a Claude Code turn per message. A message that comes while it works is queued and goes
  in when the turn ends: Claude Code takes no message in the middle of a turn, so `--steer` waits
  too. Questions go through `maren question`, as on pi.
- **Opening it** (the console) runs `claude --resume <its session>` in its
  worktree (the first time `claude --session-id <id>` with its first prompt), its instructions
  with `--append-system-prompt`; when you close it, the copy is kept.
- **`refresh` and `learn`** ask a fork of its session (`--resume <id> --fork-session`, read-only
  tools); the fork is removed after.
- **On a friend:** the friend's own `claude` and its own login. A new island sent to a friend
  (`maren <friend>: new ...`, or placed there) gets this machine's `claude-code:` island model when
  no `--model` is given; placing checks the friend has `claude` (not pi).
- **Missing:** without `claude`, not signed in or too old, the island says so plainly ("run
  'claude login'", "install Claude Code", "claude update") and its queued messages stay queued.
  Nothing takes over: no pi fallback.

## maren without pi (#156) and without Claude Code (#171)

pi stays supported for every role that names it, and is the default where nothing is set (the
harbor, the islands). A machine whose roles all run elsewhere needs no pi at all, and with every
role on the oar neither pi nor Claude Code:

```sh
maren config set model.harbor anthropic:opus       # or claude-code:opus
maren config set model.island anthropic:opus       # or claude-code:opus
maren config set model.deckhand anthropic:sonnet   # or claude-code:sonnet
maren config set model.talk anthropic:haiku
maren config set model.girl anthropic:sonnet
```

- Where pi would be needed and is not installed (a role or an island on pi, `review --fresh`, `issue create --draft`), maren says plainly that pi is optional and how to run
  the work on Claude Code instead, rather than "pi not found".
- The whale, the girl, the deckhands and the islands on the oar never fall back to pi (#166,
  #171): the oar's own reason is said (no login or key) and nothing else is tried.
- A friend's pi is shown as "- (optional)" in `maren friend list` when no role here runs
  on pi, and a friend for islands on Claude Code needs `claude`, not pi.

## Islands on the oar (#171)

```sh
maren config set model.island anthropic:opus       # new islands (oar, oar:opus:high, any oar provider)
maren config set island.<island>.model anthropic:sonnet # one island, from its next turn
# or per template: model = "anthropic:opus"
```

An island whose model names one of the oar's providers runs on the oar's own loop, in maren's own
binary, as the harbor does (#149, #166): one loop, one set of guards, one log, no pi and no
`claude` needed, and no fallback.

- **Credentials:** only through the provider's `oar.Credentials`, as set up on the machine (the
  oar's own login, the keyring's `anthropic`, `ANTHROPIC_API_KEY`; another provider's key by its
  name). Nothing new: the commands its tools run never see a model key.
- **Tools** in its worktree: `bash` (each command a job in a runner of its own, `maren island-job`;
  one that runs longer than 20 minutes goes on away from the turn and its result comes back to the
  island as a message, as `maren say` brings one; an auto run waits for it), `read`, `edit`,
  `write`, `grep`, `glob`, and `question` (`maren question`, run in its worktree).
- **Guard** (`oar.Guard`, held by the tools themselves): changes only in its worktree; maren's home
  (`~/.maren`, `~/.maren`) only through maren's commands; the harbor's never-run commands (recursive
  force delete and its Windows forms, force-push, global git config) and no secrets read or
  printed. It reads the skills' folders.
- **Instructions:** maren's guide for the work (the repo's memory, the brief, WORDS.md, as pi gets
  them), the skills
 as a list, the project's
  `AGENTS.md`/`CLAUDE.md`; its first line says it is island X running on the oar.
- **Conversation:** `<island agent dir>/<agent id>.oar.jsonl`, resumed every turn, after restarts and
  on a friend. The first time
  the oar takes an island that ran on pi or Claude Code (or a forked or received conversation), it
  starts from that conversation in brief. From 150k tokens it compacts itself, keeping the task and
  every decision word for word (as `refresh` keeps the early decisions). Its size and working or
  waiting state show as for any island (`maren list`, the console).
- **Turns:** `start`, `say` (with `--steer` a message reaches the running turn; else it waits for
  the next one), `answer`: its background agent is `maren oar-island <island>`
  (hidden), speaking pi's RPC to the server. Headless turns (an auto run's work, review, checks and
  PR text) run in maren's process. `refresh` and `learn` ask a copy of its conversation
  with tools that only look (`read`, `ls`, `grep`, `git log/status/diff`); its own stays as it was.
  `done` and `tidy` are as for any island.
- **Opening it** (the console's open) shows its conversation in maren's own view
  and takes what you type, one turn per message, streamed there (a line ending in a backslash goes
  on in the next; `/compact`, `/exit`); the first time it starts with its first prompt. Ctrl+C
  stops a turn.
- **Time limits (#166):** a turn in which nothing moves for `oar_wait` (default 2m; a tool that
  runs does not count as quiet) or that runs longer than `oar_limit` (default 2h) is stopped.
- **No fallback:** when the oar cannot start (no login or key), fails, or does not answer in
  time, the island says so plainly, its message is kept (queued for its next turn) and neither pi
  nor Claude Code takes the turn.
- **On a friend:** the friend runs it with its own maren and credentials; a new island sent to a
  friend gets this machine's oar island model when no `--model` is given, and placing asks the
  friend for maren, not pi.

## One log for all (#171)

```sh
maren oar --log                          # the latest turns of every vessel on the oar
maren oar --log --role island --last 5   # one role's
maren oar --log --island api-perf        # one island's (or one chore's)
maren harbor --log                       # the harbor's, as before
```

Every vessel on the oar (the harbor, the islands, the deckhands, the whale and the girl) writes its
turns to one file, `oar/turns.log` in maren's home: per turn its role (and island or chore), when,
the model, the credential's name, the size of each request, when the model took it, its first
token, its usage, retries and why, tools and how long they took, compactions, login refreshes,
errors, and how it ended. Never what was said and never a secret (error texts are scrubbed). The
deckhands, the whale and the girl have the time limits too (`oar_wait`, `oar_limit`; the whale
and the girl 5 minutes unless `oar_limit` says otherwise).

## Utter (#159, gone)

Utter, the oar's pet on a small local model, was a test of the oar and is done: it left maren on
20 Nov 2026 (its command, role and `internal/utter`). It may return as a vessel of its own.
