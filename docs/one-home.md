# One home on any machine

What a fresh machine needs to bring the harbor and the work back, and how each part travels
today. Customer data and secrets never go to GitHub: secrets go through the safe (`maren seal`,
friend to friend only) or are entered again (logins).

| Part | Where it lives | How it travels |
|---|---|---|
| SELF, ANCHORS, WORDS, memory, journal, vessel notes | `harbor/` | harbor git → private remote, and to friends |
| Conversation (with its checkpoints) | `sessions/harbor/harbor/agent` | friends only (the harbor's gift after each change) |
| Keep marks, ledger | `harbor/harbor.keep.json`, `harbor/ledger.jsonl` | friends only (gitignored) |
| Settings, friends, repo settings | `config.toml`, `hosts.toml`, `repos/*/repo.toml` | harbor git as `home/` (paths as tokens, secret lines stripped and named in `home/rebuild/secrets.txt`) |
| Saga, the sea's files | `saga/`, `sea/` | harbor git as `home/` (a file that looks like customer data stays, named in `home/rebuild/stayed.txt`) |
| Vessels and their maps | `vessels/*` | harbor git as `home/crew` |
| Skills, tools, learned memory | `repos/*/skills`, `repos/*/tools`, `repos/*/memory.md` (`_all` for all work) | memory sync to friends |
| Island work | worktrees | GitHub when pushed; uncommitted or unpushed work is lost |
| Which repos and islands to rebuild, programs | `home/rebuild/*.tsv`, `programs.txt` | harbor git |
| Secrets, logins | keyring, `server-token`, env files, gh / claude logins | the safe (`maren seal send`) or log in again |
| Notes, listen, chores, archive | `notes.toml`, `listen/`, `chores/`, `archive/` | not at all (may hold customer data) |
| Caches, clones, tide builds | `cache/`, `clones/`, `tide/` | rebuilt |

`maren home check` lists what this machine would lose now and exits 1 when anything would be
lost; `maren home bootstrap --dry-run` prints the steps for a new machine. Both only read.

*Many homes, one voice.* A machine can die, be switched off or be replaced. The harbor's thinking,
its tools and its knowledge, and the islands' work, must then wake whole on another machine.

## 1. Inventory in detail: what lives in `~/.maren`

The home is `~/.maren` (`$MAREN_HOME`; `$OWEN_HOME` and
`~/.owen` still work). Travels says how a kind reaches another machine today:

- **harbor remote**: committed in the harbor repo and pushed to its private remote
  (`harbor_remote`).
- **friends**: given to the user's other machines when the harbor moves or after a commit, as a
  git bundle plus files over their own connection.
- **on demand**: copied to and from friends only by `memory sync`.
- **GitHub**: pushed branches.
- **no**: does not travel at all.
- **rebuilt**: made again on a new machine.
- **again**: entered again on a new machine (logins and secrets).
- **local**: true of one machine only.

| Path | What | Travels | Secrets / customer data |
|---|---|---|---|
| `harbor/` | the harbor repo: SELF, ANCHORS, WORDS, memory, journal, vessel notes, `where.log`, and `home/` (below) | harbor remote + friends | customer data (secret-looking text is scrubbed before each commit) |
| `sessions/harbor/harbor/agent/` | the harbor's conversation, with its checkpoints inside it | friends; the harbor remote only with `harbor_remote_conversation = true` (scrubbed, up to 50 MB) | both |
| `harbor/harbor.keep.json` | the harbor's keep marks | friends only, with the conversation (git-ignored on purpose) | customer data |
| `harbor/ledger.jsonl` | the ledger: answers to islands and what came of them | friends only (git-ignored; appended, merged line by line) | customer data |
| `sessions/<repo>/<name>/` | island state: `session.toml`, `prompt.md`, the agent's conversation, runs | no (`send` moves one island by hand) | both |
| `worktrees/<repo>/<name>/` | island worktrees | GitHub, for pushed commits only; uncommitted and unpushed work does not travel | customer data |
| `config.toml` | global settings (`harbor_remote` among them) | harbor remote, as `harbor/home/config` (secret lines stripped, named in `home/rebuild/secrets.txt`) | no (keys live in the keyring) |
| `repos/<repo>/repo.toml` | personal settings per repo | harbor remote, as `harbor/home/repos` | no |
| `repos/<repo>/memory.md`, `repos/*/skills/`, `repos/*/tools/` (`_all` for all work) | what islands learned; skills; live tools | friends, on demand (`memory sync`) | customer data |
| `repos/<repo>/envs/` | environments: dotenv files and their own files | again (`send` copies chosen ones to a friend) | secrets |
| `notes.toml`, `notes-archive.toml` | notes and reminders | no | customer data |
| `chores/` | deckhands' chores: logs, conversations, `work/out` outputs | no (outputs copied into `harbor/` with `--out` travel with it) | customer data |
| `vessels/` | vessels (crew and repo vessels): purpose, manifest, map (`memory.md`), voice | harbor remote, as `harbor/home/crew` | no |
| `sea/` | the sea repo: seed, ideas, names | harbor remote, its files as `harbor/home/sea` (text only) | no |
| `saga/` | every island that ever was | harbor remote, as `harbor/home/saga` | no |
| `listen/`, `land/` | listening; per-environment landing state and the ship log | no | customer data |
| `archive/`, `attachments/` | removed sessions; pasted files | no | both / customer data |
| `hosts.toml` | friends: addresses, server tokens | harbor remote, as `harbor/home/hosts` (tokens stripped: again) | secrets |
| `keyring/` | the keyring file, when the system store is not used | again (the Windows Credential Manager store is per machine too) | secrets |
| `server-token`, `access.toml` | this machine's server token; access rules | again / no | secrets / no |
| `safe/` | secrets sealed to the friends' keys and a recovery key | friends only (`maren seal send`) | secrets |
| `harbor/home/rebuild/stayed.txt` | files of the kinds above that stayed here (too big, not text, or looking like customer data); `maren home check` lists them as lost | harbor remote | no |
| `harbor-where.json`, `harbor-remote.json`, `friends.json` | where the harbor is awake; how the remote and friends went | local | no |
| `clones/`, `workspaces/`, `cache/`, `tide/` | clones, workspace folders, caches, builds | rebuilt | customer data (clones) |
| logs: `weight/`, `usage.json`, `oar/turns.log`, `console.log`, … | measures and logs | local | may hold customer data |
| `~/.vessel/` | the vessel's own home: waits, currents, stream | no | customer data |

Outside the home, per machine: Go, git, the GitHub CLI and its login, Node and Claude Code with
its login (`~/.claude`, including Claude Code transcripts), the oar's own login
(`%AppData%\oar\auth.json`), pi and its login, the keyring entries, `PATH`, and SSH keys for the
friends. None of these travel, and none should be copied.

### Gaps found on the first run (16 Nov 2026, the author's PC, one friend)

`maren home check` reported 21 things that would be lost. In short:

- The harbor's conversation, keep marks and ledger had changed since their last copy to the
  friend (16 to 35 minutes earlier). They go only to friends, so with the friend off, nothing has
  them.
- Island work: 4 islands with commits on no remote, 3 with uncommitted files, 2 folders that are
  no longer git worktrees but still hold files.
- The conversations and prompts of 21 open islands.
- The sea repo: 200 commits, with no remote.
- `config.toml`, the personal `repo.toml` of 10 repos, `notes.toml`, `chores/` (about 9 500
  files), `islands/`, `saga/`, `listen/`, `archive/`.

## 2. Design: one way for everything to travel

There is one rule: **what is thought syncs, what is secret is entered again, what is built is
rebuilt.**

### Syncs continuously

There are two ways, and every kind of state goes both ways where it may:

1. **The private harbor remote**, a git repo that is always on, even when every machine sleeps. It
   holds what may leave the user's machines, scrubbed of secrets.
2. **The friends**, the user's own machines over their own connection. They carry everything the
   remote may not hold (customer data, the whole conversation), and only while at least one of
   them is awake.

| What | To the remote | To friends |
|---|---|---|
| harbor repo (memory, journal, home/) | ✓ already, on every commit | ✓ already |
| harbor conversation and checkpoint | opt-in today. Should be on by default, scrubbed | ✓, but only after a commit. Should be after every turn |
| keep marks, ledger | no: they hold customer data (keep it so) | ✓, but only after a commit. Should be after every turn |
| `config.toml`, `repo.toml` files, `hosts.toml` without tokens | should: into the harbor repo under `home/` | should |
| notes, memory per repo, skills | should: into the harbor repo (memory with customer data stays friends-only) | should be continuous, not on demand |
| island state (`session.toml`, `prompt.md`, conversation) | no: it holds customer data | should: with every island turn, like the harbor's |
| island commits | should: every island's branch pushed as a WIP ref after each turn (no force, no PR) | via GitHub |
| chore outputs, saga, sea, listen | sea and saga should get a remote of their own; chore outputs that matter go to `harbor/` | should |
| `~/.vessel` (waits, currents) | no | should, with the harbor |

### Stripped

- **Secrets never travel by copy.** That covers keyring values, server tokens in `hosts.toml`,
  `server-token`, environments (`envs/`), logins (gh, Claude Code, the oar, pi) and SSH keys. What
  travels is their *names*, so a new machine can say "enter these again". Secret-looking text in
  anything else is scrubbed before it leaves (as the harbor repo is scrubbed today).
- **Customer data never goes to the remote.** That covers the keep marks, the ledger, island
  conversations, chore logs, notes and listen. They go to friends only, which are the user's own
  machines. A machine without a friend awake is a gap, and the check says so.

### Rebuilt, not copied

- Island worktrees: made again with `git worktree add` from the pushed branch (or the WIP ref).
- Clones, workspaces, caches, tide builds, `models.txt`: made on first use.
- Tools: installed from their sources of truth (winget, the release install script,
  `go install`), never copied from another machine's disk.
- Machine-local state (`harbor-where.json`, `friends.json`, logs) starts fresh.

### The check as the gate

`maren home check` exits 1 while anything would be lost. Running it at quiet moments (and
before a machine is switched off) turns each gap into a push, a sync or a commit. When it exits 0,
the machine can die.

## 3. Bring-up: a fresh Windows machine

`maren home bootstrap --dry-run` prints these steps, filled in from this home: the tools
missing here, the friends to add again, and each open island's rebuild command (or why it cannot
be rebuilt yet).

1. **Tools:** `winget install` Git, Go, the GitHub CLI and Node; `npm install -g
   @anthropic-ai/claude-code`; the program's install script; `go install
   github.com/havluma/vessel/cmd/vessel@latest`.
2. **Logins, entered again:** `gh auth login`, `claude login`, `maren oar login`, and `maren key
   set <name>` for each key name.
3. **Settings and friends:** `maren config set harbor_remote …`, then `maren friend add …` for
   each friend, with its token entered again. Once settings travel, this step disappears.
4. **Wake the harbor:** `maren harbor` fetches the harbor repo from its remote, then takes the
   newest conversation, marks and ledger from an awake friend. `maren memory sync` brings memory
   and skills.
5. **Islands:** clone each repo and `git worktree add <path> <branch>` for each open island whose
   branch is pushed.
6. **Check:** `maren setup` and `maren home check`.

The goal is one command, `maren home bootstrap`, that runs these steps and stops only for
the logins. Until the program can bring its settings and island state from the remote and the
friends, only the dry run exists: running it without `--dry-run` refuses.

The worktree paths in the plan are this machine's. On a machine with another user name they move
with the home.
