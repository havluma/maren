package portable

import (
	"bufio"
	"os"
	"strings"
)

// rebuild reads what the program wrote in the harbor repo's home/rebuild:
// the files that stayed here (lost with the machine) and the secret lines
// stripped on the way (set up again). Only names, never a value.
func (c *checker) rebuild() {
	for _, l := range lines(c.path(stayedFile)) {
		name, why, _ := strings.Cut(l, "\t")
		c.r.add(Lost, "file", name, nil, "%s: only here, it did not go to the harbor remote (%s)", name, why)
	}
	for _, l := range lines(c.path(secretsFile)) {
		c.r.add(Again, "secret", l, nil, "%s: stripped on the way to the remote, set up again", l)
	}
}

// lines are the non-empty lines of a file (none when it is missing).
func lines(p string) []string {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			out = append(out, l)
		}
	}
	return out
}
