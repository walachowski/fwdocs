package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/walachowski/fwdocs/internal/index"
)

//go:embed template/AGENTS.md
var agentsTemplate string

const (
	blockStart = "<!-- fwdocs:start -->"
	blockEnd   = "<!-- fwdocs:end -->"
	claudeLine = "@AGENTS.md"
)

// runInit sets up dir for the framework: the docs folders (one per type, and general), the fwdocs block in
// AGENTS.md (replaced on re-run, other content kept) and a CLAUDE.md that imports it.
func runInit(dir string, w io.Writer) error {
	folders := []string{"general"}
	for _, t := range index.Types {
		folders = append(folders, t.Folder())
	}
	for _, name := range folders {
		folder := filepath.Join(dir, "docs", name)
		entries, err := os.ReadDir(folder)
		if err == nil && len(entries) > 0 {
			continue
		}
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		// git doesn't track empty folders.
		if err := os.WriteFile(filepath.Join(folder, ".gitkeep"), nil, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(w, "created docs/%s/\n", name)
	}

	block := blockStart + "\n" + strings.TrimSpace(agentsTemplate) + "\n" + blockEnd + "\n"
	agents := filepath.Join(dir, "AGENTS.md")
	old, err := os.ReadFile(agents)
	switch {
	case os.IsNotExist(err):
		err = os.WriteFile(agents, []byte(block), 0o644)
		fmt.Fprintln(w, "created AGENTS.md")
	case err != nil:
	default:
		s := string(old)
		start, end := strings.Index(s, blockStart), strings.Index(s, blockEnd)
		if start >= 0 && end > start {
			s = s[:start] + block + strings.TrimPrefix(s[end+len(blockEnd):], "\n")
			fmt.Fprintln(w, "updated fwdocs section in AGENTS.md")
		} else {
			s = strings.TrimRight(s, "\n") + "\n\n" + block
			fmt.Fprintln(w, "added fwdocs section to AGENTS.md")
		}
		err = os.WriteFile(agents, []byte(s), 0o644)
	}
	if err != nil {
		return err
	}

	claude := filepath.Join(dir, "CLAUDE.md")
	old, err = os.ReadFile(claude)
	switch {
	case os.IsNotExist(err):
		err = os.WriteFile(claude, []byte(claudeLine+"\n"), 0o644)
		fmt.Fprintln(w, "created CLAUDE.md (imports AGENTS.md)")
	case err != nil:
	case !hasLine(string(old), claudeLine):
		err = os.WriteFile(claude, []byte(strings.TrimRight(string(old), "\n")+"\n\n"+claudeLine+"\n"), 0o644)
		fmt.Fprintln(w, "added AGENTS.md import to CLAUDE.md")
	}
	return err
}

func hasLine(s, line string) bool {
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
}
