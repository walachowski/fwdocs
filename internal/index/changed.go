package index

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Touched is an element affected by a change, with the changed files that affect it.
type Touched struct {
	Key   Key
	Files []string
}

// Changed returns the files changed against base (tracked changes plus untracked
// files) and the elements they touch. References are read from both the current
// and the base version of each file, so removed annotations and deleted files count.
func Changed(root, base string) ([]string, []Touched, error) {
	// Without renames a moved file is listed under both paths, so the old
	// version's references are still read.
	diff, err := git(root, "diff", "--name-only", "--no-renames", "--relative", base, "--")
	if err != nil {
		return nil, nil, err
	}
	untracked, err := git(root, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return nil, nil, err
	}
	files := append(lines(diff), lines(untracked)...)
	sort.Strings(files)

	touched := map[Key]map[string]bool{}
	mark := func(k Key, file string) {
		if touched[k] == nil {
			touched[k] = map[string]bool{}
		}
		touched[k][file] = true
	}
	for _, f := range files {
		if k, ok := pageKey(f); ok {
			mark(k, f)
		}
		var versions [][]byte
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f))); err == nil {
			versions = append(versions, data)
		}
		if old, err := git(root, "show", base+":./"+f); err == nil {
			versions = append(versions, []byte(old))
		}
		for _, data := range versions {
			if isBinary(data) {
				continue
			}
			for _, r := range Parse(f, data) {
				mark(r.Target, f)
			}
		}
	}

	result := make([]Touched, 0, len(touched))
	for k, fs := range touched {
		t := Touched{Key: k}
		for f := range fs {
			t.Files = append(t.Files, f)
		}
		sort.Strings(t.Files)
		result = append(result, t)
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i].Key, result[j].Key
		if a.Type != b.Type {
			return typeOrder(a.Type) < typeOrder(b.Type)
		}
		return a.ID < b.ID
	})
	return files, result, nil
}

func typeOrder(t Type) int {
	for i, x := range Types {
		if x == t {
			return i
		}
	}
	return len(Types)
}

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return string(out), nil
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}
