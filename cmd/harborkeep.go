package cmd

// What the harbor's old turn path (maren's own turns, gone: the harbor's turns run in
// `vessel live`) left that live code still uses.

// harborVesselToml is the vessel.toml of a harbor that has none yet (written
// when the harbor is made); the harbor may rewrite it as its own.
const harborVesselToml = `[vessel]
name    = "harbor"
kind    = "harbor"
purpose = "The user's steady companion above the islands"

[needs]
runner = "maren"
model  = "sonnet"

[content]
memory  = "memory.md"
journal = "journal/"
voice   = "voice.log"
`
