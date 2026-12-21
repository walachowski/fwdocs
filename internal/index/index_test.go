package index

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func build(t *testing.T) *Index {
	t.Helper()
	ix, err := Build("../../testdata/example")
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

// related formats an element's relationships as "kind other path:line [via id]".
func related(e *Element) []string {
	var out []string
	for _, r := range e.Related {
		other := "-"
		if r.Other != (Key{}) {
			other = r.Other.String()
		}
		s := fmt.Sprintf("%d %s %s:%d", r.Kind, other, r.Path, r.Line)
		if r.Via != (Key{}) {
			s += " via " + r.Via.ID
		}
		out = append(out, s)
	}
	return out
}

func TestRefPattern(t *testing.T) {
	cases := map[string][]string{
		"// @node refund-service":                      {"", "node", "refund-service"},
		"// @verifies @requirement refund-window":      {"@verifies ", "requirement", "refund-window"},
		"- `@adr stripe-payments`":                     {"", "adr", "stripe-payments"},
		"mail me at bob@node example":                  nil,
		"@nodes are cool":                              nil,
		"# @concept Idempotency (uppercase is not id)": nil,
	}
	for line, want := range cases {
		m := refPattern.FindStringSubmatch(line)
		if want == nil {
			if m != nil {
				t.Errorf("%q: unexpected match %q", line, m)
			}
			continue
		}
		if m == nil || m[1] != want[0] || m[2] != want[1] || m[3] != want[2] {
			t.Errorf("%q: got %q, want %q", line, m, want)
		}
	}
}

func TestNodeLookup(t *testing.T) {
	e, ok := build(t).Lookup(Key{Node, "refund-service"})
	if !ok {
		t.Fatal("not found")
	}
	if e.Page != "docs/nodes/refund-service.md" || len(e.Defs) != 1 || e.Defs[0].Path != "src/refund/service.go" {
		t.Errorf("page/defs: %q %v", e.Page, e.Defs)
	}
	want := []string{
		"0 @requirement refund-window src/refund/service.go:4",
		"0 @requirement refund-to-original-method src/refund/service.go:7",
		"0 @concept idempotency src/refund/service.go:8",
		"1 - test/refund_test.go:3",
	}
	if got := related(e); !slices.Equal(got, want) {
		t.Errorf("related:\n got %q\nwant %q", got, want)
	}
}

func TestRelationshipsAreSymmetric(t *testing.T) {
	e, _ := build(t).Lookup(Key{Requirement, "refund-window"})
	want := []string{
		"2 @feature refunds docs/features/refunds.md:7",
		"0 @node refund-service src/refund/service.go:4",
		"1 - test/refund_test.go:4",
	}
	if got := related(e); !slices.Equal(got, want) {
		t.Errorf("related:\n got %q\nwant %q", got, want)
	}
}

func TestFeatureLookupIncludesRequirementCode(t *testing.T) {
	e, _ := build(t).Lookup(Key{Feature, "refunds"})
	want := []string{
		"0 @node refund-service src/refund/service.go:4 via refund-window",
		"0 @node refund-service src/refund/service.go:7 via refund-to-original-method",
		"1 - test/refund_test.go:4 via refund-window",
	}
	if got := related(e); !slices.Equal(got, want) {
		t.Errorf("related:\n got %q\nwant %q", got, want)
	}
}

func TestADRLookupIncludesPlainFilesAndDocs(t *testing.T) {
	ix := build(t)
	e, _ := ix.Lookup(Key{ADR, "stripe-payments"})
	want := []string{
		"0 - config/payments.yaml:1",
		"2 @concept idempotency docs/concepts/idempotency.md:3",
		"0 @node payment-gateway src/payment/gateway.go:2",
	}
	if got := related(e); !slices.Equal(got, want) {
		t.Errorf("related:\n got %q\nwant %q", got, want)
	}
	if _, ok := ix.Owner("config/payments.yaml"); ok {
		t.Error("config file must not belong to an element")
	}
}

func TestGeneralPagesAreDocReferences(t *testing.T) {
	e, _ := build(t).Lookup(Key{Node, "payment-gateway"})
	got := related(e)
	for _, want := range []string{
		"2 - docs/general/01-architecture/01-context.md:3",
		"2 - docs/general/01-architecture/01-context.md:9",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestList(t *testing.T) {
	got := build(t).List(Node)
	if len(got) != 2 || got[0].Key.ID != "payment-gateway" || got[1].Key.ID != "refund-service" {
		t.Errorf("got %+v", got)
	}
}

func TestUnknownElement(t *testing.T) {
	if _, ok := build(t).Lookup(Key{Node, "nope"}); ok {
		t.Error("expected not found")
	}
}

func TestCheck(t *testing.T) {
	var got []string
	for _, is := range build(t).Check() {
		got = append(got, is.Problem+": "+is.Subject)
	}
	want := []string{
		NoTest + ": @requirement refund-to-original-method",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestChangedReadsOldAndNewVersions(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun := gitRepo(t, dir)
	write("a.go", "// @node a\n// @concept old\n")
	write("gone.yaml", "# @adr removed\n")
	write("moved.go", "// @node m\n// @concept moved-away\n")
	gitRun("add", "-A")
	gitRun("commit", "-qm", "init")
	write("a.go", "// @node a\n// @requirement new\n")
	os.Remove(filepath.Join(dir, "gone.yaml"))
	write("docs/features/f.md", "# F\n")
	gitRun("mv", "moved.go", "renamed.go")
	write("renamed.go", "// @node m\n")

	files, touched, err := Changed(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.go", "docs/features/f.md", "gone.yaml", "moved.go", "renamed.go"}; !slices.Equal(files, want) {
		t.Errorf("files %q, want %q", files, want)
	}
	var keys []string
	for _, tc := range touched {
		keys = append(keys, tc.Key.String())
	}
	want := []string{"@node a", "@node m", "@feature f", "@requirement new", "@adr removed", "@concept moved-away", "@concept old"}
	if !slices.Equal(keys, want) {
		t.Errorf("touched %q, want %q", keys, want)
	}
}

func TestDeletedPageIsMissing(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitRun := gitRepo(t, dir)
	os.MkdirAll(filepath.Join(dir, "docs/requirements"), 0o755)
	os.WriteFile(filepath.Join(dir, "docs/requirements/r.md"), []byte("# R\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("// @requirement r\n"), 0o644)
	gitRun("add", "-A")
	gitRun("commit", "-qm", "init")
	os.Remove(filepath.Join(dir, "docs/requirements/r.md"))

	ix, err := Build(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := ix.Pages[Key{Requirement, "r"}]; ok {
		t.Errorf("deleted page still indexed: %s", p)
	}
	if slices.Contains(ix.Files, "docs/requirements/r.md") {
		t.Error("deleted file still listed")
	}
}

// gitRepo initializes a repository in dir and returns a runner for git commands
// that ignores the user's signing and identity configuration.
func gitRepo(t *testing.T, dir string) func(args ...string) {
	t.Helper()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	run("init", "-q")
	return run
}

func TestRequirementInNoFeature(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"docs/features/f.md":          "# F\n\n- @requirement listed\n",
		"docs/requirements/listed.md": "# Listed\n",
		"docs/requirements/loose.md":  "# Loose\n",
		"docs/general/overview.md":    "Mentions @requirement loose, which doesn't put it in a feature.\n",
		"a.go":                        "// @requirement listed\n// @requirement loose\n// @requirement no-page\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ix, err := Build(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, is := range ix.Check() {
		if is.Problem == NoFeature {
			got = append(got, is.Subject+" "+strings.Join(is.Where, ","))
		}
	}
	want := []string{"@requirement loose docs/requirements/loose.md", "@requirement no-page "}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if reqs := ix.FeatureRequirements()[Key{Feature, "f"}]; !slices.Equal(reqs, []Key{{Requirement, "listed"}}) {
		t.Errorf("feature f lists %v", reqs)
	}
}
