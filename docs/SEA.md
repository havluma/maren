# The sea: everything that works is a vessel

This is the shape maren is growing into (decided 23 Nov 2026). It replaces a zoo of names
(island, deckhand, crew, chore, session) with one: the **vessel**. It is written for someone who
has never seen maren.

## In five sentences

1. **Everything that works is a vessel**: a folder with a purpose, a memory and a voice
   (the vessel runner's CONCEPT.md). Vessels differ only in
   purpose and lifetime.
2. **Long-lived vessels** keep something: the harbor (the user's companion), a repo vessel per
   repo (shop-api, backend, ...), the lookout. **Short-lived vessels** do one thing: a work
   vessel lives until its pull request lands, then it is washed.
3. **Only a vessel starts a vessel**, through its `spawn` act. The user talks to the harbor; the
   harbor says to a repo vessel; the repo vessel spawns a work vessel with one purpose, in a branch
   and worktree of its repo. One way only.
4. **Knowledge sits where it is used.** The vessel runner says what a vessel is. maren is the sea and
   does mechanics only: run, show, wake, wash, worktrees and branches. GitHub, issues, pull
   requests and a repo's craft belong to the repo vessel.
5. **The child inherits its parent's water**: the repo vessel gives its work vessel a worktree of
   its repo, and the craft from its memory.

## One picture

```
  the user
     │ talks
     ▼
  harbor ──say──▶ shop-api (repo vessel, long-lived: craft, memory, GitHub)
     │                 │ spawn
     │                 ▼
     │            work vessel (short-lived: one purpose, one branch + worktree, one PR)
     │                 │ voice
     └──── hears ◀─────┘
  maren (the sea): runs, shows, wakes and washes them all; makes worktrees and branches
```

## A repo vessel

A folder in the harbor's home, `vessels/<name>/`, in the vessel format:

```toml
[vessel]
name    = "shop-api"
kind    = "keeper"
purpose = "keeps acme's shop-api stable and coherent"

[needs]
repos = ["acme/shop-api"]   # the one repo it keeps and spawns in

[allowed]
acts = ["github", "spawn"]       # issues and pull requests; work vessels
```

with `PURPOSE.md` (who it is, what belongs in the repo, what it never does) and `memory.md` (the
repo's craft: how to build and test, its traps), which today live in maren's per-repo memory and
skills.

## maren's verbs

For the user and the harbor, only four:

| verb                    | what it does                                         |
|-------------------------|------------------------------------------------------|
| `maren`                 | the console: talk to the harbor, see the sea         |
| `maren say <vessel> …`  | tell a vessel something                              |
| `maren list`            | every vessel at work, long- and short-lived          |
| `maren stop <vessel>`   | stop a vessel (a short-lived one is then washed)     |

## From today's words to the new ones

| today                                  | becomes                                            |
|----------------------------------------|----------------------------------------------------|
| island / session (`maren new`)         | work vessel, spawned by a repo vessel              |
| deckhand / chore (`maren chore`)       | short-lived vessel spawned by the harbor           |
| crew (`maren crew`)                    | long-lived vessels (a repo vessel, the lookout)    |
| repo memory and skills (`maren memory`)| the repo vessel's memory.md and craft              |
| `maren issue`, `maren pr`, `merge`     | the repo vessel's `github` act                     |
| `maren auto`                           | how a work vessel runs: always on its own          |
| `maren claim`                          | goes: a vessel belongs to the one that spawned it  |
| `maren wait`, `later`                  | a vessel's own waits (its voice, its wakes)        |
| `maren done`, `tidy`                   | wash, done by the sea when the PR lands; `stop`    |
| `maren vessels`                        | `maren list`                                       |
| `maren say <island>`                   | `maren say <vessel>`                               |
| harbor, tide, friends, seal, oar       | stay: the sea's own mechanics and the harbor       |

## Migration, in order

Each step removes the old as soon as the new works (no fallbacks; git history is enough).

1. **Trial (done)**: `maren say shop-api "<purpose>"` reaches the repo vessel in
   `<home>/vessels/shop-api`; its spawn act starts a work vessel. Underneath it is an
   island (worktree, branch, session, auto run) with the purpose as its task and no GitHub issue.
   It shows in the console and in `maren list` like any island. The repo vessel's voice
   ("made · spawn") is heard in the console's stream.
2. **The repo vessel thinks (done)**: a say becomes a turn of the repo vessel on the oar, with
   `spawn` and `github` as its tools, so it decides itself (spawn, answer, or ask the harbor
   back). It writes what the child must know from its memory into the child's purpose. It hears
   its children land: it remembers what they taught, tells its other children main moved and
   washes the landed one.
3. **The harbor speaks through vessels**: the harbor's `issue_create` and `chore`-for-a-repo tools
   become `say <repo vessel>`. One repo vessel per registered repo (backend, checkout, storefront,
   billing, maren), each made from that repo's memory and skills.
4. **GitHub moves out of maren**: `issue`, `pr`, `merge` and the auto run's PR step become the repo
   vessel's `github` act (gh in the work vessel's worktree). maren keeps watching PR state only to
   wash.
5. **Deckhands and crew become vessels**: `chore` is the harbor spawning a short-lived vessel;
   `crew` folds into long-lived vessels. Their commands go.
6. **Islands become work vessels in name and folder**: a session's folder is a vessel folder
   (it already has `vessel/`); `maren list` shows vessels, parent first, children under it.
7. **The verbs shrink to four (done, cleanup step 11)**: `maren stop` replaced `done`; `new`,
   `auto` and `tidy` live on hidden as mechanics (`spawn`, `auto-run`, `wash`); `brief`, `diff`,
   `notes`, `reply`, `vessels`, `crew` and `chore list/log/stop` went. `say`, `answer`, `wake`,
   `chore`, `claim` and `question` stay while the harbor's and islands' tools call them.

## The trial, as built (step 1)

- `cmd/spawn.go`: a name that is no island but has `vessels/<name>/vessel.toml` in the harbor's
  folder is a repo vessel. Its manifest must allow the act `spawn` and name one repo in
  `[needs] repos`; the repo is found by its whole name or its last part (`acme/shop-api` ->
  `shop-api`). The spawn runs `maren spawn --repo <repo> --auto --goal <purpose> -- <purpose>`
  and says `made · spawn` (or `need · spawn`) in the vessel's voice.
- `maren say <island>`, chores and the harbor's own turns are unchanged: an island or a chore of
  that name still wins.
- Try it: put the folder in `<home>/vessels/shop-api/`, then
  `maren say shop-api "<purpose>"` and `maren list`.

## The repo vessel thinks, as built (step 2)

- `cmd/repovessel.go`: `maren say shop-api "<message>"` puts the message in the vessel's inbox
  (`<home>/vessels/shop-api/run/inbox`, maren's state, not the vessel's own files) and starts
  `maren vessel-turn shop-api` in the background; one turn at a time per vessel (a lock there),
  queued messages follow in order.
- A turn runs on the oar as every vessel does (the vessel command's process, `vessel run --turn`),
  read-only in the repo's main checkout (read, ls, grep, git), with the vessel runner's own intro
  (purpose, PURPOSE.md, memory.md, last words) and the message plus its open work vessels.
  Model: the manifest's; `default` is the newest Sonnet.
- Its tools (the acts, run as `maren vessel-tool <vessel> <act>`): `spawn` (if allowed; `maren spawn
  --repo <its repo> --auto --parent <vessel> --goal`, gives the name), `gh` (if `github`: issue/pr
  view and list only), `say` (its voice; every line also goes to the harbor as news, kind
  `vessel`), `remember` (replace, or `add` at the end), `tell` and `end` (its own work vessels
  only: `maren say <child>`, `maren stop <child>`).
- The link: a work vessel's session has `parent`; when the listener sees its PR merged it ends
  the child (End, below), so the parent hears its learned lines.
- A turn that says nothing still reaches the harbor: its summary is said as `made`.

## The harbor speaks through vessels, as built (step 3)

- The harbor's `say` tool takes `to`: an island, a deckhand, or a registered repo. Its
  `issue_create` tool is gone and `chore` has no `repo`: work in a repo goes to its repo vessel.
- `maren say <repo>`: when no island, deckhand or repo vessel has the name but a registered repo
  does (its name or last part), maren makes the repo vessel in `<home>/vessels/<repo>`
  (vessel.toml, PURPOSE.md, memory.md from the repo's memory and a line per skill), then queues
  the message. Never by hand.
- `maren memory`, `memory learn`, `memory sync/export/import` are gone; the repo vessel keeps what
  its work vessels taught.
- Step 6: `maren wait` and `maren later` are one command, `maren wake` (an island:
  `--for <repo>#<n> merged|green|red|deployed`, `--for "chore <name>"`, `--by`; a deckhand or folder
  vessel waits on a PR by `--by 2m` and looks itself with `gh pr view`, step 3 of the craft cut; the harbor:
  `maren wake harbor "<note>" --at|--in|--when|--after|--for`), and the harbor's `wait` and
  `later` tools are one `wake` tool (who: harbor or an island).
- Step 5: `maren issue`, `issue-start`, `merge` and `notes issue` are gone, and so are the
  harbor's `merge` and `pr` tools. The repo vessel's `gh` tool is the github act: issue
  view|list|create|comment|close, pr view|list|checks|diff|comment|ready|merge (no --web,
  --admin, --delete-branch, --repo). `maren pr` stays as the auto run's landing step.

## One home for vessels, as built (cleanup step 8)

- Every long-lived vessel lives in `<home>/vessels/<name>`: the repo vessels (kind `keeper`) and
  the crew vessels (kind `deckhand`); a repo vessel's inbox, turns and turn lock are in its `run/`.
- `maren migrate vessels` (hidden, repeatable) moved the old homes in, one rename per folder:
  `harbor/vessels/<n>` and `crew/vessels/<n>` to `vessels/<n>`, `repovessels/<n>` to
  `vessels/<n>/run`. It refuses while one of them is at work and does nothing the second time;
  each maren runs it quietly when it starts (so the tide's new one does it first).

## Islands reach the harbor through their repo vessel, as built (step B)

- A work vessel's question (`maren question`, its question tool), its follow-ups and the news that
  its pull request went green are a say to its parent repo vessel (`cmd/islandparent.go`), not the
  harbor's news, notes or state. The repo vessel answers with its `answer` act (`maren answer
  <child> --question <n> --harbor`), tells, spawns or opens an issue, and says to the harbor (kind
  ask) only what is the harbor's or the captain's: irreversible, production data, legal, a big change in
  what customers pay, against a rule the captain set, a pull request ready for the captain's review or merge.
- The captain's rules for answering are read, never written in code: at its making a repo vessel's memory
  gets a section `## The captain's rules for answering`, copied from the harbor's memory (the answering
  rule of "How we work" and the acme section, without lines that look like logins, keys,
  addresses or mails; `rules.md` next to it wins when the harbor keeps one). A vessel made before
  gets the same section in its turn's intro (`cmd/vesselrules.go`).
- Islands with no parent (made before step 2) get their repo's vessel as parent, once, when maren
  starts (the mark `<home>/parents-adopted`).
- The harbor's state has no FOR YOU, Island questions, Handled or Landed: landed islands are left
  out (their repo vessel washes them) and the one list for the captain is "Waits for the captain": what
  the repo vessels said to the harbor with kind ask in the last two days.

## End: how a vessel stops

A vessel **ends**: its last learned lines go to its parent, then its folder is washed.

- Three ways in, one path: the vessel itself (its purpose is fulfilled), its parent (for its own
  reason, e.g. the repo vessel sees its child's pull request merged), or `maren stop <vessel>`.
- The one path:
  1. one last turn, with the prompt *You are ending. What would you do differently next time? At
     most three lines, or the word nothing.*
  2. those lines go to the parent as a say of kind `learned` (none when it said nothing or has no
     parent; the harbor is the parent of deckhands);
  3. the place washes the folder (archived, as today).
- Craft cleanup (an island's worktree and branch) is the place's wash: a deckhand's folder goes
  only after a clean done (no clone with work not pushed), and any ended deckhand's folder is
  archived the day after (the harbor's state shows running deckhands and today's; `chore list` is
  gone for good: it is that state); an island goes when its PR merged, its
  work is on main, or it changed nothing, else it is refused before its last turn.
- A parent that hears `learned`: keeps it in memory if it helps the next child, ripples it to its
  other children if it matters now, and when two children said the same, says it as a fix to make
  at the source and drops it from memory. Noise it lets go.
- Folder vessels, deckhands and islands end this way (`cmd/end.go`). An island's last turn is in its
  own conversation; its parent is its repo vessel (none: the harbor). Its PR merged is the
  parent's reason: the listener starts its end (`maren end <island>`) when it is idle and quiet.

## A child in a folder its parent made, as built (craft step 2)

- `maren spawn --parent <folder vessel> --folder <dir> --name <short> [--allow <cmd>]
  [--write <glob>] "<purpose>"`: the parent made `<dir>` itself (e.g. `git worktree add`); the
  child's state (vessel.toml with `work = <dir>`, PURPOSE.md, memory, voice, `run/` with its
  turn logs and the parent link) lives beside it in `vessels/<parent>.<short>`, so `<dir>` holds
  only the work and `git worktree remove` needs no `--force`. `--allow` gives only commands the
  parent may run itself; `--write` globs (in `<dir>`) give it the edit and write tools.
- A folder vessel whose acts allow `say` says to another vessel with its say tool (`to`), never
  through a shell command; the message reaches it as `[tell from <sayer>]`.
- Its `skills/*/SKILL.md` are named in its prompt. `turn.log` is the latest turn; the ones before
  are kept in `turns.log`. Its say kind `state` (a made line about `state`) is what `maren list`
  shows under VESSEL STATE. On end, the parent hears where the child worked.
- A spawned child's purpose says a turn is its only chance: go on, set a wake (`maren wake <it>
  --by ...`, allowed to it), or end. A turn that ends with no end, no open wait and an empty inbox
  gets one follow-up turn saying so; that turn is never followed up itself (no loop).

## Next

- Known gaps: the vessel's turn has no conversation of its own yet (each turn starts fresh from
  its memory); `gh` is not yet the full `github` act (no comments, no merge: step 4).

## Rules that stay

- One concept, one sentence. If a new idea needs two, it is not ready.
- Remove the old once the new works. No second way of doing a thing.
- A vessel never touches production or secrets; walls are by consequence (see CONCEPT.md).
