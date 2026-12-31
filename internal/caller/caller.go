// Package caller says who runs a maren command: the captain, or one of maren's own
// callers (the harbor, the sea, a deckhand, an island agent, a session's
// agent, the server).
package caller

// Internal is set in the environment of every process maren starts, so
// maren's own calls (server, agents, harbor, sea, islands) are told apart
// from the captain's.
const Internal = "MAREN_INTERNAL"

// Callers: who ran a command. You is the captain; the others are maren's own.
const (
	You      = "you"
	Harbor   = "harbor"
	Sea      = "sea"
	Deckhand = "deckhand" // a chore's deckhand (the girl's chores too)
	Island   = "island"   // an island's agent
	Agent    = "agent"    // a session's agent (auto, a task)
	Server   = "server"   // maren itself: the server and what it starts
)

// Origin says who runs this process, from its environment: "" for a
// command the console runs. getenv is os.Getenv outside tests.
func Origin(getenv func(string) string) string {
	switch {
	case getenv("MAREN_IN_CONSOLE") != "" || getenv("MAREN_TUI") != "":
		return ""
	case getenv("MAREN_ISLAND") != "": // before the session: islands inherit the sea's
		return Island
	case getenv("MAREN_CHORE") != "":
		return Deckhand
	}
	switch s := getenv("MAREN_SESSION"); s {
	case "":
	case "harbor/harbor":
		return Harbor
	case "sea/sea":
		return Sea
	default:
		return Agent
	}
	if getenv(Internal) != "" {
		return Server
	}
	return You
}
