package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/walachowski/fwdocs/internal/index"
)

const example = "testdata/example"

func get(t *testing.T, h http.Handler, url string) (*http.Response, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
	res := rec.Result()
	body, _ := io.ReadAll(res.Body)
	return res, string(body)
}

func mustContain(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(body, p) {
			t.Errorf("missing %q", p)
		}
	}
}

func TestGeneralTreeOrderAndTitles(t *testing.T) {
	ix, err := index.Build(example)
	if err != nil {
		t.Fatal(err)
	}
	root := generalTree(ix)
	if !root.HasPage {
		t.Error("root index.md should be the home page")
	}
	var got []string
	var walk func(n *navNode, depth int)
	walk = func(n *navNode, depth int) {
		for _, c := range n.Children {
			got = append(got, strings.Repeat("  ", depth)+c.Title+" "+c.URL)
			walk(c, depth+1)
		}
	}
	walk(root, 0)
	want := []string{
		"Architecture /g/01-architecture/",
		"  System context /g/01-architecture/01-context.md",
		"  Flows /g/01-architecture/02-flows.md",
		"Operating guide /g/02-guide.md",
		"Notes /g/notes/",
		"  Alpha /g/notes/alpha.md",
		"  Zeta notes /g/notes/zeta.md",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("tree:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestGeneralPageRendering(t *testing.T) {
	h := newServer(example)
	res, body := get(t, h, "/g/01-architecture/01-context.md")
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	mustContain(t, body,
		// relative links lead to this website
		`href="/g/01-architecture/02-flows.md#refunds"`,
		`href="/e/adr/stripe-payments"`,
		`href="/f/src/payment/gateway.go#L2"`,
		`href="/g/02-guide.md"`,
		`href="/g/notes/"`,
		`href="/">Home`,
		`href="https://example.com/x.md"`,
		`src="/g/img/rack.svg"`,
		// references become links
		`<a href="/e/node/payment-gateway">@node payment-gateway</a>`,
		// diagrams are drawn by the bundled Mermaid
		`<pre class="mermaid">`,
		`<script src="/assets/mermaid.min.js">`,
		// and open in the zoomable viewer
		`<script src="/assets/diagrams.js">`,
		// code colors
		`class="chroma"`,
		// table of contents: ## and ###
		`<li class="l2"><a href="#diagram">Diagram</a>`,
		`<li class="l3"><a href="#links">Links</a>`,
		// sidebar: current page highlighted, its folder open
		`class="current">System context</a>`,
		`<details open><summary><a href="/g/01-architecture/">Architecture</a>`,
		`<title>System context · example</title>`,
	)
	// The diagram source must reach Mermaid unchanged, without links inside.
	diagram := regexp.MustCompile(`(?s)<pre class="mermaid">(.*?)</pre>`).FindStringSubmatch(body)
	if diagram == nil || strings.Contains(diagram[1], "<a ") || !strings.Contains(diagram[1], "@node payment-gateway") {
		t.Errorf("diagram source changed: %q", diagram)
	}

	_, guide := get(t, h, "/g/02-guide.md")
	if strings.Contains(guide, "mermaid.min.js") || strings.Contains(guide, "diagrams.js") {
		t.Error("page without diagrams loads Mermaid")
	}
}

func TestGeneralRoutes(t *testing.T) {
	h := newServer(example)
	cases := []struct {
		url      string
		status   int
		contains string
	}{
		{"/", 200, "<h1 id=\"example-shop-docs\">Example shop docs</h1>"},
		{"/elements", 200, "payment-gateway"},
		{"/g/01-architecture/", 200, "The big picture of the shop."},
		{"/g/01-architecture", 301, ""},
		{"/g/01-architecture/index.md", 301, ""},
		{"/g/notes/", 200, `<a href="/g/notes/alpha.md">Alpha</a>`},
		{"/g/missing.md", 404, ""},
		{"/g/missing/", 404, ""},
		{"/g/../../go.mod", 404, ""},
		{"/g/%2e%2e/%2e%2e/go.mod", 404, ""},
		{"/e/node/payment-gateway", 200, `<h2 id="rel-implements">`},
		{"/e/node/payment-gateway", 200, `<a href="/g/01-architecture/01-context.md">System context</a>`},
		{"/assets/mermaid.min.js", 200, "mermaid"},
		{"/assets/diagrams.js", 200, "mermaid.run"},
	}
	for _, c := range cases {
		res, body := get(t, h, c.url)
		if res.StatusCode != c.status && !(c.status == 404 && res.StatusCode >= 300 && res.StatusCode < 400) {
			t.Errorf("%s: status %d, want %d", c.url, res.StatusCode, c.status)
		}
		if c.contains != "" && !strings.Contains(body, c.contains) {
			t.Errorf("%s: missing %q", c.url, c.contains)
		}
	}

	res, body := get(t, h, "/g/img/rack.svg")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/svg+xml" || !strings.Contains(body, "<svg") {
		t.Errorf("image: %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Error("svg served without sandbox")
	}
}

func TestHomeWithoutGeneralPages(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "docs", "nodes"), 0o755)
	os.WriteFile(filepath.Join(dir, "docs", "nodes", "api.md"), []byte("# API\n"), 0o644)
	res, body := get(t, newServer(dir), "/")
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	mustContain(t, body, "<h1>Elements</h1>", `href="/e/node/api"`)
	if strings.Contains(body, "<h4>Docs</h4>") {
		t.Error("sidebar shows an empty Docs section")
	}
}

func TestLinkRewriterLeavesOtherLinksAlone(t *testing.T) {
	ix, err := index.Build(example)
	if err != nil {
		t.Fatal(err)
	}
	lr := newLinkRewriter(ix, "docs/general/02-guide.md")
	for _, dest := range []string{"#local", "https://x.y/z", "mailto:a@b.c", "/absolute", "nope.md", "../../../../outside.md"} {
		if got := lr.rewrite(dest); got != dest {
			t.Errorf("%q rewritten to %q", dest, got)
		}
	}
}
