package hosts

import (
	"strings"
	"testing"
)

func TestToolsFor(t *testing.T) {
	got := ToolsFor([]string{
		"dotnet test Api.sln",
		"cd web && npm ci && npx playwright test",
		"GOFLAGS=-count=1 go test ./...",
		`./node_modules/.bin/pnpm lint; echo done`,
		"./scripts/check.sh",
		"",
	})
	if strings.Join(got, ",") != "dotnet,go,node,pnpm" {
		t.Errorf("ToolsFor = %v", got)
	}
}

func TestReadyAnswer(t *testing.T) {
	script := ReadyScriptFor("maren", []string{"go"}, "https://github.com/havluma/maren.git", "havluma/maren")
	for _, want := range []string{"for t in git maren gh go;", "git ls-remote -q https://github.com/havluma/maren.git HEAD", "gh repo view havluma/maren", `echo "ready=ok"`} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q:\n%s", want, script)
		}
	}
	out := "tool.git=/usr/bin/git\ntool.maren=/home/e/bin/maren\ntool.gh=/usr/bin/gh\ntool.go=\ngh.login=ok\nready=ok\n"
	a, ok := ParseReady(out)
	if !ok {
		t.Fatal("not ok")
	}
	m := strings.Join(a.MissingFor("maren", []string{"go"}, "https://github.com/havluma/maren.git"), "\n")
	for _, want := range []string{"go is missing", "cannot reach the repo"} {
		if !strings.Contains(m, want) {
			t.Errorf("missing lacks %q:\n%s", want, m)
		}
	}
	if strings.Contains(m, "GitHub is not logged in") {
		t.Errorf("gh is logged in:\n%s", m)
	}
	if _, ok := ParseReady("tool.git=/usr/bin/git\n"); ok {
		t.Error("an unfinished look is not an answer")
	}
	a, _ = ParseReady("tool.git=/usr/bin/git\ntool.maren=/mnt/c/Users/e/maren\ntool.gh=/usr/bin/gh\ngh.login=ok\nrepo=ok\nready=ok")
	if m := a.MissingFor("maren", nil, "x"); len(m) != 1 || !strings.Contains(m[0], "only the Windows one") {
		t.Errorf("windows maren: %v", m)
	}
}

func TestPlaceProblem(t *testing.T) {
	well := Health{Reachable: true, Version: "v1.0.0", DiskFree: 40 << 30, Load: 0.5, CPUs: 4}
	if why := well.PlaceProblem("v1.0.0"); why != "" {
		t.Errorf("well friend: %s", why)
	}
	for name, c := range map[string]struct {
		h    Health
		want string
	}{
		"silent":      {Health{}, "does not answer"},
		"no maren":    {Health{Reachable: true, DiskFree: 40 << 30, CPUs: 4}, "not installed"},
		"old":         {Health{Reachable: true, Version: "v0.9.0", Old: true, DiskFree: 40 << 30, CPUs: 4}, "older maren"},
		"little room": {Health{Reachable: true, Version: "v1.0.0", DiskFree: 3 << 30, CPUs: 4}, "little room"},
		"working":     {Health{Reachable: true, Version: "v1.0.0", DiskFree: 40 << 30, Load: 4, CPUs: 4}, "working already"},
	} {
		if why := c.h.PlaceProblem("v1.0.0"); !strings.Contains(why, c.want) {
			t.Errorf("%s: %q, want %q", name, why, c.want)
		}
	}
	idle := Health{CPUs: 8, Load: 1}
	if idle.Spare() <= well.Spare() {
		t.Error("more idle CPUs should spare more")
	}
	if !OlderVersion("0.9.9", "v0.10.0") || OlderVersion("1.0.0", "1.0.0") || OlderVersion("dev", "1.0.0") {
		t.Error("OlderVersion")
	}
}
