# thread1: each turn's cause in the console

What changed: a turn's head (draft, report, made/answer) shows why it ran, "↳ <cause>" in sea
grey, whole, from the vessel's About "turn · by: <cause>" (vessel cb99c65); the captain's turns keep
the captain's starter label as the cause ("↳ a ping"), none when it has none.

The frame at 100 columns (`TestTurnHeadsSayTheirCause`, internal/deck/cause_test.go), blank
top rows left out:

```
    09:41  tell
    shop-api ▸ harbor: the ledger is closed

harbor  09:42  ~ draft  ↳ shop-api tell
noting the ledger

shop-api  09:42  ~ draft  ↳ wake 3
looking again at the queue

shop-api  09:42  report  ↳ wake 3
the queue is empty

ada  09:42
▌ how is the sea

harbor → Ada  09:42  ~ draft
looking at the sea
Enter speaks · Alt+Enter new line · Tab names · Ctrl+S keep · Ctrl+D saved · F2 view: all · F3 width
╭─────────────────────────────────────────────────────────────────────────────────────────────────╮
│                                                                                                 │
│  ⚓ › tell the harbor…                                                                          │
│                                                                                                 │
╰─────────────────────────────────────────────────────────────────────────────────────────────────╯
```
