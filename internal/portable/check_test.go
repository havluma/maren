package portable

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git on PATH")
	}
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "test")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "test@example.com")
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := RunGit(dir, args...)
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return out
}

func write(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repo makes a git repo in dir with one commit.
func repo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "README.md"), "hi\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "one")
}

// pushed gives dir a bare remote with everything pushed.
func pushed(t *testing.T, dir string) {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	git(t, filepath.Dir(bare), "init", "-q", "--bare", bare)
	git(t, dir, "remote", "add", "origin", bare)
	git(t, dir, "push", "-q", "origin", "HEAD")
}

func find(r *Report, kind, sub string) *Finding {
	for i := range r.Findings {
		if r.Findings[i].Kind == kind && strings.Contains(r.Findings[i].Say, sub) {
			return &r.Findings[i]
		}
	}
	return nil
}

func check(t *testing.T, home string) *Report {
	t.Helper()
	r, err := Check(Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func want(t *testing.T, r *Report, l Level, kind, sub string) {
	t.Helper()
	f := find(r, kind, sub)
	if f == nil || f.Level != l {
		var all []string
		for _, f := range r.Findings {
			all = append(all, string(f.Level)+" "+f.Kind+": "+f.Say)
		}
		t.Fatalf("want %s %s %q, got:\n%s", l, kind, sub, strings.Join(all, "\n"))
	}
}

func TestEmptyHome(t *testing.T) {
	r := check(t, t.TempDir())
	if len(r.Lost()) != 0 || len(r.Again()) != 0 {
		t.Fatalf("an empty home loses nothing: %+v", r.Findings)
	}
	if _, err := Check(Options{Home: filepath.Join(t.TempDir(), "none")}); err == nil {
		t.Fatal("a missing home is an error")
	}
}

func TestHarborRepo(t *testing.T) {
	needGit(t)
	home := t.TempDir()
	h := filepath.Join(home, "harbor")
	write(t, filepath.Join(h, "memory.md"), "- x\n")
	want(t, check(t, home), Lost, "harbor", "not a git repo")

	repo(t, h)
	want(t, check(t, home), Lost, "harbor", "no remote")

	pushed(t, h)
	r := check(t, home)
	want(t, r, Safe, "harbor", "on its remote")

	write(t, filepath.Join(h, "journal", "today.md"), "x\n")
	want(t, check(t, home), Lost, "harbor", "1 changed file in the harbor not committed")

	git(t, h, "add", "-A")
	git(t, h, "commit", "-q", "-m", "two")
	want(t, check(t, home), Lost, "harbor", "1 commit of the harbor on no remote")

	// a friend got it after the commit
	write(t, filepath.Join(home, "harbor-remote.json"), `{"mirrored_to":{"pc2":"`+time.Now().Add(time.Hour).Format(time.RFC3339)+`"}}`)
	want(t, check(t, home), Safe, "harbor", "a friend got them")
}

func TestHarborConversationMarksLedger(t *testing.T) {
	home := t.TempDir()
	talk := filepath.Join(home, "vessels", "harbor", "agent", "owen-harbor-harbor.jsonl")
	write(t, talk, `{"type":"session"}`+"\n")
	write(t, filepath.Join(home, "harbor", "harbor.keep.json"), "[]")
	write(t, filepath.Join(home, "harbor", "ledger.jsonl"), "{}\n")
	r := check(t, home)
	want(t, r, Lost, "conversation", "is only here")
	want(t, r, Lost, "harbor", "keep marks: only here")
	want(t, r, Lost, "harbor", "the ledger")

	// a friend, synced before the talk changed
	write(t, filepath.Join(home, "hosts.toml"), "[hosts.pc2]\ntype = \"api\"\ntoken = \"s3cret-token\"\n")
	old := time.Now().Add(-2 * time.Hour)
	write(t, filepath.Join(home, "harbor-remote.json"), `{"mirrored_to":{"pc2":"`+old.Format(time.RFC3339)+`"}}`)
	r = check(t, home)
	want(t, r, Lost, "conversation", "after its last sync")
	if len(r.Friends) != 1 || r.Friends[0] != "pc2" {
		t.Fatalf("friends: %v", r.Friends)
	}
	want(t, r, Safe, "file", "friends: their addresses")

	// synced after every change
	for _, p := range []string{talk, filepath.Join(home, "harbor", "harbor.keep.json"), filepath.Join(home, "harbor", "ledger.jsonl")} {
		if err := os.Chtimes(p, old.Add(-time.Hour), old.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	r = check(t, home)
	want(t, r, Safe, "conversation", "was synced")
	want(t, r, Safe, "harbor", "a friend has the latest")

	// a talk kept aside is not the conversation
	write(t, talk+".aside-pc1-20261116.jsonl", "{}\n")
	want(t, check(t, home), Safe, "conversation", "was synced")

	// asleep here: the live one is elsewhere
	write(t, filepath.Join(home, "harbor-where.json"), `{"awake":false}`)
	write(t, talk, "{}\n")
	want(t, check(t, home), Safe, "conversation", "asleep here")
}

func TestConversationToRemote(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "vessels", "harbor", "agent", "a.jsonl"), "{}\n")
	write(t, filepath.Join(home, "config.toml"), "harbor_remote = \"https://user:tok123@github.com/me/harbor.git\"\nharbor_remote_conversation = true # yes\n")
	write(t, filepath.Join(home, "harbor-remote.json"), `{"pushed":"`+time.Now().Add(time.Hour).Format(time.RFC3339)+`"}`)
	r := check(t, home)
	want(t, r, Safe, "conversation", "was synced")
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "tok123") {
		t.Fatalf("a token in the remote's URL is printed: %s", b)
	}
	if r.Remote != "https://github.com/me/harbor.git" {
		t.Fatalf("remote: %q", r.Remote)
	}
}

func TestIslands(t *testing.T) {
	needGit(t)
	home := t.TempDir()
	main := filepath.Join(t.TempDir(), "proj")
	repo(t, main)
	pushed(t, main)

	wt := filepath.Join(t.TempDir(), "wt one")
	git(t, main, "worktree", "add", "-q", "-b", "issue/1", wt)
	sess := filepath.Join(home, "vessels", "proj.issue-1", "session.toml")
	// Windows paths in TOML basic strings are escaped
	write(t, sess, "name = \"issue-1\"\nworktree = \""+strings.ReplaceAll(wt, `\`, `\\`)+"\"\nbranch = \"issue/1\"\n")
	// a landed session whose worktree is gone, and a moved one
	write(t, filepath.Join(home, "vessels", "proj.gone", "session.toml"), "worktree = \"/nowhere/at/all\"\n")
	write(t, filepath.Join(home, "vessels", "proj.moved", "session.toml"), "worktree = \""+strings.ReplaceAll(wt, `\`, `\\`)+"\"\nmoved_to = \"pc2:proj/moved\"\n")

	r := check(t, home)
	want(t, r, Safe, "island", "proj/issue-1: everything pushed")
	want(t, r, Lost, "sessions", "1 open island live only here: proj/issue-1")
	if len(r.Islands) != 1 {
		t.Fatalf("islands: %+v", r.Islands)
	}

	write(t, filepath.Join(wt, "new.go"), "package x\n")
	want(t, check(t, home), Lost, "island", "proj/issue-1: 1 file not committed")
	git(t, wt, "add", "-A")
	git(t, wt, "commit", "-q", "-m", "work")
	r = check(t, home)
	want(t, r, Lost, "island", "proj/issue-1: 1 commit on no remote")

	steps := Plan(r)
	var cmds string
	for _, s := range steps {
		cmds += strings.Join(s.Commands, "\n") + "\n"
	}
	if !strings.Contains(cmds, "proj/issue-1: cannot be rebuilt") {
		t.Fatalf("plan rebuilds an unpushed island:\n%s", cmds)
	}
	git(t, wt, "push", "-q", "origin", "issue/1")
	steps = Plan(check(t, home))
	cmds = ""
	for _, s := range steps {
		cmds += strings.Join(s.Commands, "\n") + "\n"
	}
	if !strings.Contains(cmds, `worktree add "`+wt+`" issue/1`) {
		t.Fatalf("plan does not rebuild the pushed island:\n%s", cmds)
	}
}

func TestTable(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "notes.toml"), "[[notes]]\nid = 1\n")
	write(t, filepath.Join(home, "notes-archive.toml"), "") // empty: nothing to lose
	write(t, filepath.Join(home, "repos", "vessel", "memory.md"), "- x\n")
	write(t, filepath.Join(home, "repos", "vessel", "envs", "dev.env"), "A=b\n")
	write(t, filepath.Join(home, "cache", "sea.json"), "{}")
	r := check(t, home)
	want(t, r, Lost, "file", "notes and reminders: only here")
	if find(r, "file", "done and pruned notes") != nil {
		t.Fatal("an empty file is reported")
	}
	want(t, r, Lost, "file", "what islands learned, per repo (vessel): only here (no friend")
	want(t, r, Again, "file", "environments")
	want(t, r, Safe, "file", "caches")

	write(t, filepath.Join(home, "hosts.toml"), "[hosts.\"pc-2\"]\ntype = \"wsl\"\n")
	r = check(t, home)
	want(t, r, Safe, "file", "friends have it after a memory sync")
	if len(r.Friends) != 1 || r.Friends[0] != "pc-2" {
		t.Fatalf("friends: %v", r.Friends)
	}
}

func TestVesselHome(t *testing.T) {
	home, vh := t.TempDir(), t.TempDir()
	r, err := Check(Options{Home: home, VesselHome: vh})
	if err != nil || len(r.Lost()) != 0 {
		t.Fatalf("an empty vessel home: %v %+v", err, r.Findings)
	}
	write(t, filepath.Join(vh, "timekeeper.json"), "{}")
	r, _ = Check(Options{Home: home, VesselHome: vh})
	want(t, r, Lost, "vessel", "timekeeper.json")
}

func TestUnreadableWorktree(t *testing.T) {
	home := t.TempDir()
	wt := t.TempDir()
	write(t, filepath.Join(wt, ".git"), "gitdir: /elsewhere\n")
	write(t, filepath.Join(home, "vessels", "p.s", "session.toml"), "worktree = '"+wt+"'\n")
	r, err := Check(Options{Home: home, Git: func(string, ...string) (string, error) { return "", errors.New("boom") }})
	if err != nil {
		t.Fatal(err)
	}
	want(t, r, Lost, "island", "p/s: its worktree cannot be read")
}

func TestPlanTools(t *testing.T) {
	defer func(f func(string) (string, error)) { LookPath = f }(LookPath)
	LookPath = func(n string) (string, error) {
		if n == "gh" {
			return "", errors.New("no")
		}
		return "/bin/" + n, nil
	}
	steps := Plan(&Report{Friends: []string{"pc2"}})
	if steps[0].Done || len(steps[0].Commands) != 1 || !strings.Contains(steps[0].Commands[0], "GitHub.cli") {
		t.Fatalf("tools: %+v", steps[0])
	}
	LookPath = func(n string) (string, error) { return "/bin/" + n, nil }
	if s := Plan(&Report{})[0]; !s.Done {
		t.Fatalf("all tools here: %+v", s)
	}
}

func TestReadTOML(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.toml")
	write(t, p, `# c
top = "a \"q\" \\ b" # comment
lit = 'C:\x\y'
on = true # yes
[hosts.pc]
token = "t"
[[notes]]
id = 1
`)
	m, err := readTOML(p)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"top": `a "q" \ b`, "lit": `C:\x\y`, "on": "true", "hosts.pc.token": "t", "notes.id": "1"} {
		if m[k] != v {
			t.Errorf("%s = %q, want %q", k, m[k], v)
		}
	}
	if m, err := readTOML(filepath.Join(t.TempDir(), "none")); err != nil || len(m) != 0 {
		t.Fatalf("missing file: %v %v", m, err)
	}
}

func TestLeftFolderAndSeaSession(t *testing.T) {
	home := t.TempDir()
	left := t.TempDir()
	write(t, filepath.Join(left, "a.txt"), "x")
	write(t, filepath.Join(home, "vessels", "p.left", "session.toml"), "worktree = '"+left+"'\n")
	write(t, filepath.Join(home, "vessels", "p.empty", "session.toml"), "worktree = '"+t.TempDir()+"'\n")
	write(t, filepath.Join(home, "vessels", "sea.sea", "session.toml"), "worktree = '"+left+"'\n")
	r := check(t, home)
	want(t, r, Lost, "island", "p/left: its folder is no longer a git worktree; 1 file only here")
	if find(r, "island", "p/empty") != nil || find(r, "island", "sea/sea") != nil {
		t.Fatalf("an empty left folder or the sea's session is reported: %+v", r.Findings)
	}
}

func TestCrewCopy(t *testing.T) {
	home := t.TempDir()
	src := filepath.Join(home, "vessels", "deck", "memory.md")
	cp := filepath.Join(home, "harbor", "home", "crew", "deck", "memory.md")
	write(t, src, "map")
	r := check(t, home)
	want(t, r, Lost, "crew", "deck/memory.md") // no copy yet
	write(t, cp, "map")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(src, old, old); err != nil {
		t.Fatal(err)
	}
	r = check(t, home)
	want(t, r, Safe, "crew", "every file is in the harbor repo")
	if f := find(r, "crew", ""); f == nil || f.Level != Safe {
		t.Fatalf("a copied crew must not cry wolf: %+v", r.Lost())
	}
	if err := os.Chtimes(cp, old.Add(-time.Hour), old.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	want(t, check(t, home), Lost, "crew", "deck/memory.md") // changed after its copy
}
