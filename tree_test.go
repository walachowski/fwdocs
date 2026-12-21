package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/walachowski/fwdocs/internal/index"
)

// treeProject writes a project with every case the element trees handle: a requirement
// in two features, one in no feature, one implemented only by a plain file, one with
// only a test, and a node that implements nothing.
func treeProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"docs/features/admin.md":    "# Admin\n\n- @requirement keep-audit-log\n",
		"docs/features/checkout.md": "# Checkout\n\n- @requirement pay-by-card\n- @requirement send-receipt\n- @requirement keep-audit-log\n- @requirement tls-only\n",
		"src/card.go":               "// @node card-gateway\n// @requirement pay-by-card\n",
		"src/mail.go":               "// @node mailer\n// @requirement send-receipt\n",
		"src/audit.go":              "// @node audit-log\n// @requirement keep-audit-log\n// @requirement export-csv\n",
		"src/cli.go":                "// @node cli\n",
		"config/tls.yaml":           "# @requirement tls-only\n",
		"test/card_test.go":         "// @verifies @requirement pay-by-card\n// @verifies @node mailer\n",
	}
	for _, id := range []string{"pay-by-card", "send-receipt", "keep-audit-log", "tls-only", "export-csv"} {
		files["docs/requirements/"+id+".md"] = "# " + id + "\n"
	}
	for _, id := range []string{"card-gateway", "mailer", "audit-log", "cli"} {
		files["docs/nodes/"+id+".md"] = "# " + id + "\n"
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// flatten prints a tree one node per line, indented by depth; * marks the current element, + an open branch.
func flatten(ns []*treeNode, depth int) []string {
	var out []string
	for _, n := range ns {
		line := strings.Repeat("  ", depth) + n.Label
		if n.Current {
			line += " *"
		}
		if n.Open {
			line += " +"
		}
		out = append(out, line)
		out = append(out, flatten(n.Children, depth+1)...)
	}
	return out
}

func trees(t *testing.T, current string) map[string][]string {
	t.Helper()
	ix, err := index.Build(treeProject(t))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, v := range elementTrees(ix, current) {
		out[v.ID] = flatten(v.Roots, 0)
	}
	return out
}

func wantTree(t *testing.T, name string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s view:\ngot\n  %s\nwant\n  %s", name, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestFeatureNodeRequirementTree(t *testing.T) {
	wantTree(t, "feature-node", trees(t, "")["feature-node"], []string{
		"Admin",
		"  audit-log",
		"    keep-audit-log",
		"Checkout",
		"  audit-log",
		"    keep-audit-log",
		"  card-gateway",
		"    pay-by-card",
		"  mailer",
		"    send-receipt",
		"  (no node)",
		"    tls-only",
		"(no feature)",
		"  audit-log",
		"    export-csv",
	})
}

func TestNodeFeatureRequirementTree(t *testing.T) {
	wantTree(t, "node-feature", trees(t, "")["node-feature"], []string{
		"audit-log",
		"  Admin",
		"    keep-audit-log",
		"  Checkout",
		"    keep-audit-log",
		"  (no feature)",
		"    export-csv",
		"card-gateway",
		"  Checkout",
		"    pay-by-card",
		"cli",
		"mailer",
		"  Checkout",
		"    send-receipt",
		"(no node)",
		"  Checkout",
		"    tls-only",
	})
}

func TestFeatureRequirementNodeTree(t *testing.T) {
	wantTree(t, "feature-req", trees(t, "")["feature-req"], []string{
		"Admin",
		"  keep-audit-log",
		"    audit-log",
		"Checkout",
		"  pay-by-card",
		"    card-gateway",
		"  send-receipt",
		"    mailer",
		"  keep-audit-log",
		"    audit-log",
		"  tls-only",
		"    (no node)",
		"(no feature)",
		"  export-csv",
		"    audit-log",
	})
}

func TestTreeMarksEveryOccurrenceOfCurrent(t *testing.T) {
	wantTree(t, "feature-node", trees(t, "/e/requirement/keep-audit-log")["feature-node"], []string{
		"Admin +",
		"  audit-log +",
		"    keep-audit-log *",
		"Checkout +",
		"  audit-log +",
		"    keep-audit-log *",
		"  card-gateway",
		"    pay-by-card",
		"  mailer",
		"    send-receipt",
		"  (no node)",
		"    tls-only",
		"(no feature)",
		"  audit-log",
		"    export-csv",
	})
}

func TestSidebarTreeSwitch(t *testing.T) {
	h := newServer(treeProject(t))
	_, body := get(t, h, "/e/node/cli")
	mustContain(t, body,
		`<select id="tree-view"`,
		`<option value="feature-node">Feature → node → requirement</option>`,
		`<div class="tree" data-view="feature-node">`,
		`<div class="tree" data-view="node-feature" hidden>`,
		`<div class="tree" data-view="feature-req" hidden>`,
		`localStorage`,
		`<li><a href="/e/node/cli" title="cli" class="id current">cli</a></li>`,
		`<span class="group">(no feature)</span>`,
	)
	// The example has no feature-less requirement and no orphan node: no groups for them.
	_, body = get(t, newServer(example), "/")
	mustContain(t, body, `<a href="/e/feature/refunds" title="Refunds">Refunds</a>`)
	if strings.Contains(body, "(no feature)") || strings.Contains(body, "(no node)") {
		t.Error("example shows an empty group")
	}
}

func TestNoTreeWithoutFeaturesOrRequirements(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "src"), 0o755)
	os.WriteFile(filepath.Join(dir, "src/a.go"), []byte("// @node a\n"), 0o644)
	_, body := get(t, newServer(dir), "/elements")
	if strings.Contains(body, "tree-view") {
		t.Error("tree shown for a project without features or requirements")
	}
}
