# How the harbor hears the sea

The harbor lives as `vessel live <harbor folder>` with `VESSEL_SEA` (maren's vessels folder)
and `VESSEL_HARBOR` (its own folder) in its environment; every vessel maren starts live gets
both too. maren no longer looks at the sea for the harbor (the old `maren listen`, its
`~/.maren/listen` state, the state block with every message, the sea tool and the claim check
are gone).

What reaches the harbor, all in its `run/inbox`:
- **A vessel's need**: vessel's live hears every `need` line in the sea's voices itself and
  puts it in the harbor's inbox; a vessel that says something pokes the harbor (`run/hear.poke`),
  so it hears at once.
- **A child's end**: `vessel end` sends "Your child X ended … Its report: …".
- **Its own wakes**: `maren wake harbor "<note>" --at 17:00 | --in 2h | --for "chore <name>"`
  are the harbor's vessel waits (`run/waits.json` in its folder); its live fires each once. A
  harbor gift carries them to the machine that takes the harbor up.

`maren list` shows each vessel's state line (`run/state`, `vessel.State`), the harbor's and
the deckhands' included.
