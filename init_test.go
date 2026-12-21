package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/walachowski/fwdocs/internal/index"
)

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInitFreshProject(t *testing.T) {
	dir := t.TempDir()
	if err := runInit(dir, io.Discard); err != nil {
		t.Fatal(err)
	}
	folders := []string{"general"}
	for _, typ := range index.Types {
		folders = append(folders, typ.Folder())
	}
	for _, f := range folders {
		if _, err := os.Stat(filepath.Join(dir, "docs", f, ".gitkeep")); err != nil {
			t.Errorf("docs/%s: %v", f, err)
		}
	}
	agents := read(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.Contains(agents, blockStart) || !strings.Contains(agents, "### Workflow") {
		t.Errorf("AGENTS.md missing block:\n%s", agents)
	}
	if got := read(t, filepath.Join(dir, "CLAUDE.md")); got != "@AGENTS.md\n" {
		t.Errorf("CLAUDE.md = %q", got)
	}
}

func TestInitKeepsExistingContentAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# My project\n\nOwn rules.\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("Use tabs.\n"), 0o644)
	for i := 0; i < 2; i++ {
		if err := runInit(dir, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	agents := read(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.HasPrefix(agents, "# My project\n\nOwn rules.\n\n"+blockStart) || strings.Count(agents, blockStart) != 1 {
		t.Errorf("AGENTS.md:\n%s", agents)
	}
	if got := read(t, filepath.Join(dir, "CLAUDE.md")); got != "Use tabs.\n\n@AGENTS.md\n" {
		t.Errorf("CLAUDE.md = %q", got)
	}
}

// The template is scanned as an ordinary file in user projects, so it must not
// contain anything that reads as a reference.
func TestTemplateHasNoReferences(t *testing.T) {
	if refs := index.Parse("AGENTS.md", []byte(agentsTemplate)); len(refs) > 0 {
		t.Errorf("template contains references: %+v", refs)
	}
}
