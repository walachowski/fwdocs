package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"go.abhg.dev/goldmark/mermaid"

	"github.com/walachowski/fwdocs/internal/index"
)

// Mermaid 13.0.0 (MIT, see assets/mermaid.LICENSE), bundled so diagrams render offline.
//
//go:embed assets/mermaid.min.js
var mermaidJS []byte

// The diagram viewer: renders the page's diagrams and opens them with zoom and pan.
//
//go:embed assets/diagrams.js
var diagramsJS []byte

// serve renders the docs as a website. The index is rebuilt on every request,
// so pages always reflect the current state of code and docs.
func serve(root, addr string) error {
	return http.ListenAndServe(addr, newServer(root))
}

func newServer(root string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		ix, ok := buildOr500(w, root)
		if !ok {
			return
		}
		if home := generalDir + "index.md"; contains(ix.Files, home) {
			renderGeneral(w, ix, home, "/")
			return
		}
		renderElements(w, ix)
	})
	mux.HandleFunc("GET /elements", func(w http.ResponseWriter, r *http.Request) {
		if ix, ok := buildOr500(w, root); ok {
			renderElements(w, ix)
		}
	})
	mux.HandleFunc("GET /g/{path...}", func(w http.ResponseWriter, r *http.Request) {
		ix, ok := buildOr500(w, root)
		if !ok {
			return
		}
		serveGeneral(w, r, ix, r.PathValue("path"))
	})
	mux.HandleFunc("GET /e/{type}/{id}", func(w http.ResponseWriter, r *http.Request) {
		ix, ok := buildOr500(w, root)
		if !ok {
			return
		}
		t, ok := index.ParseType(r.PathValue("type"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		e, found := ix.Lookup(index.Key{Type: t, ID: r.PathValue("id")})
		if !found {
			http.NotFound(w, r)
			return
		}
		v := elementPage(ix, e)
		writePage(w, ix, pageView{Title: v.Key, URL: elemURL(e.Key), TOC: v.TOC, Mermaid: v.Mermaid}, "element", v)
	})
	mux.HandleFunc("GET /f/{path...}", func(w http.ResponseWriter, r *http.Request) {
		ix, ok := buildOr500(w, root)
		if !ok {
			return
		}
		path := r.PathValue("path")
		if !contains(ix.Files, path) {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		writePage(w, ix, pageView{Title: path, URL: fileURL(path, 0)}, "file", filePage(ix, path, data))
	})
	mux.HandleFunc("GET /assets/mermaid.min.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(mermaidJS)
	})
	mux.HandleFunc("GET /assets/diagrams.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(diagramsJS)
	})
	return mux
}

func buildOr500(w http.ResponseWriter, root string) (*index.Index, bool) {
	ix, err := index.Build(root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil, false
	}
	return ix, true
}

// serveGeneral serves /g/<rel>: a page, a folder (its index.md or a list of its pages) or an image.
// Only files the index knows about are served.
func serveGeneral(w http.ResponseWriter, r *http.Request, ix *index.Index, rel string) {
	if rel == "" {
		http.Redirect(w, r, "/", http.StatusMovedPermanently)
		return
	}
	full := generalDir + rel
	switch {
	case strings.HasSuffix(rel, "/"):
		dir := strings.TrimSuffix(rel, "/")
		if contains(ix.Files, generalDir+dir+"/index.md") {
			renderGeneral(w, ix, generalDir+dir+"/index.md", generalURL(rel))
			return
		}
		f := findFolder(generalTree(ix), dir)
		if f == nil {
			http.NotFound(w, r)
			return
		}
		writePage(w, ix, pageView{Title: f.Title, URL: generalURL(rel)}, "folder", f)
	case strings.HasSuffix(rel, ".md") && contains(ix.Files, full):
		if path.Base(rel) == "index.md" {
			http.Redirect(w, r, generalURL(strings.TrimSuffix(rel, "index.md")), http.StatusMovedPermanently)
			return
		}
		renderGeneral(w, ix, full, generalURL(rel))
	case imageExts[strings.ToLower(path.Ext(rel))] && contains(ix.Files, full):
		data, err := os.ReadFile(filepath.Join(ix.Root, filepath.FromSlash(full)))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(rel)))
		// An SVG is a document that could run scripts: show it as a picture only.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		w.Write(data)
	default:
		if _, dirs := generalPages(ix); dirs[full] {
			http.Redirect(w, r, generalURL(rel+"/"), http.StatusMovedPermanently)
			return
		}
		http.NotFound(w, r)
	}
}

func renderGeneral(w http.ResponseWriter, ix *index.Index, page, u string) {
	data, err := os.ReadFile(filepath.Join(ix.Root, filepath.FromSlash(page)))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	doc := renderMarkdown(ix, page, data)
	title := firstHeading(data)
	if title == "" {
		title = prettyName(path.Base(page))
	}
	writePage(w, ix, pageView{Title: title, URL: u, TOC: doc.TOC, Mermaid: doc.Mermaid}, "general", generalView{Page: page, Content: doc.HTML})
}

func renderElements(w http.ResponseWriter, ix *index.Index) {
	var types []typeView
	for _, t := range index.Types {
		tv := typeView{Name: t.Folder()}
		for _, e := range ix.List(t) {
			tv.Entries = append(tv.Entries, entryView{ID: e.Key.ID, URL: elemURL(e.Key), HasPage: e.Page != ""})
		}
		types = append(types, tv)
	}
	writePage(w, ix, pageView{Title: "Elements", URL: "/elements"}, "elements", types)
}

type typeView struct {
	Name    string
	Entries []entryView
	Open    bool
}

type entryView struct {
	ID      string
	URL     string
	HasPage bool
	Current bool
}

type link struct {
	Text string
	URL  string
}

type row struct {
	Element link
	Loc     link
	Via     link
}

type sectionView struct {
	ID    string
	Title string
	Rows  []row
}

type elementView struct {
	Key      string
	Page     string
	Expected string
	Files    []link
	Content  template.HTML
	Sections []sectionView
	TOC      []tocItem
	Mermaid  bool
}

type fileView struct {
	Path    string
	Element link
	Refs    []row
	Lines   []string
}

type generalView struct {
	Page    string
	Content template.HTML
}

func elemURL(k index.Key) string {
	return "/e/" + string(k.Type) + "/" + url.PathEscape(k.ID)
}

func fileURL(path string, line int) string {
	u := (&url.URL{Path: "/f/" + path}).EscapedPath()
	if line > 0 {
		u += fmt.Sprintf("#L%d", line)
	}
	return u
}

func elemLink(k index.Key) link {
	if k == (index.Key{}) {
		return link{Text: "-"}
	}
	return link{k.String(), elemURL(k)}
}

func locLink(r index.Ref) link {
	return link{fmt.Sprintf("%s:%d", r.Path, r.Line), fileURL(r.Path, r.Line)}
}

func elementPage(ix *index.Index, e *index.Element) elementView {
	v := elementView{Key: e.Key.String(), Page: e.Page, Expected: index.PagePath(e.Key)}
	for _, d := range e.Defs {
		v.Files = append(v.Files, link{d.Path, fileURL(d.Path, 0)})
	}
	if e.Page != "" {
		if data, err := os.ReadFile(filepath.Join(ix.Root, filepath.FromSlash(e.Page))); err == nil {
			doc := renderMarkdown(ix, e.Page, data)
			v.Content, v.TOC, v.Mermaid = doc.HTML, doc.TOC, doc.Mermaid
		}
	}
	for _, kind := range sectionKinds {
		title := sectionTitle(e.Key.Type, kind)
		sv := sectionView{ID: "rel-" + strings.ToLower(strings.ReplaceAll(title, " ", "-")), Title: title}
		for _, r := range e.Related {
			if r.Kind != kind {
				continue
			}
			rw := row{Element: elemLink(r.Other), Loc: locLink(r.Ref)}
			if r.Other == (index.Key{}) && strings.HasPrefix(r.Path, generalDir) {
				rw.Element = generalLink(ix, r.Path)
			}
			if r.Via != (index.Key{}) {
				rw.Via = link{"via " + r.Via.String(), elemURL(r.Via)}
			}
			sv.Rows = append(sv.Rows, rw)
		}
		v.Sections = append(v.Sections, sv)
		v.TOC = append(v.TOC, tocItem{ID: sv.ID, Text: sv.Title, Level: 2})
	}
	return v
}

// generalLink links a general page by its title.
func generalLink(ix *index.Index, page string) link {
	title := prettyName(path.Base(page))
	if data, err := os.ReadFile(filepath.Join(ix.Root, filepath.FromSlash(page))); err == nil {
		if h := firstHeading(data); h != "" {
			title = h
		}
	}
	u := generalURL(strings.TrimPrefix(page, generalDir))
	if path.Base(page) == "index.md" {
		u = "/"
		if d := strings.TrimPrefix(path.Dir(page)+"/", generalDir); d != "" {
			u = generalURL(d)
		}
	}
	return link{title, u}
}

func filePage(ix *index.Index, path string, data []byte) fileView {
	o, _ := ix.Owner(path)
	v := fileView{Path: path, Element: elemLink(o)}
	for _, r := range ix.FileRefs(path) {
		if r.Kind == index.Def {
			continue
		}
		text := r.Target.String()
		if r.Kind == index.Test {
			text = "@verifies " + text
		}
		v.Refs = append(v.Refs, row{Element: link{text, elemURL(r.Target)}, Loc: link{fmt.Sprintf("line %d", r.Line), fmt.Sprintf("#L%d", r.Line)}})
	}
	v.Lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	return v
}

// --- Markdown ---

type tocItem struct {
	ID    string
	Text  string
	Level int
}

type renderedDoc struct {
	HTML    template.HTML
	TOC     []tocItem
	Mermaid bool
}

// htmlRef matches @type id in rendered HTML, so references become links.
var htmlRef = regexp.MustCompile(`(^|[^A-Za-z0-9_@])@(node|feature|requirement|adr|concept)[ \t]+([a-z0-9]+(?:-[a-z0-9]+)*)`)

// mermaidBlock matches a diagram's container; its source must reach Mermaid unchanged.
var mermaidBlock = regexp.MustCompile(`(?s)<pre class="mermaid">.*?</pre>`)

// renderMarkdown renders the Markdown file at page (repo-relative): GitHub extensions, heading anchors,
// Mermaid diagrams, code colors, links rewritten to this website and @type id references as links.
func renderMarkdown(ix *index.Index, page string, src []byte) renderedDoc {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			&mermaid.Extender{RenderMode: mermaid.RenderModeClient, NoScript: true},
			highlighting.NewHighlighting(highlighting.WithFormatOptions(chromahtml.WithClasses(true))),
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
			parser.WithASTTransformers(util.Prioritized(newLinkRewriter(ix, page), 1000)),
		),
	)
	doc := md.Parser().Parse(text.NewReader(src))
	var toc []tocItem
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering && (h.Level == 2 || h.Level == 3) {
			if id, ok := h.AttributeString("id"); ok {
				if b, ok := id.([]byte); ok {
					toc = append(toc, tocItem{ID: string(b), Text: nodeText(h, src), Level: h.Level})
				}
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return renderedDoc{HTML: template.HTML("<pre>" + template.HTMLEscapeString(string(src)) + "</pre>")}
	}
	out := buf.String()
	return renderedDoc{HTML: template.HTML(linkRefs(out)), TOC: toc, Mermaid: mermaidBlock.MatchString(out)}
}

// linkRefs turns @type id references into links, leaving diagram sources alone.
func linkRefs(html string) string {
	var b strings.Builder
	last := 0
	for _, m := range mermaidBlock.FindAllStringIndex(html, -1) {
		b.WriteString(linkRefsIn(html[last:m[0]]))
		b.WriteString(html[m[0]:m[1]])
		last = m[1]
	}
	b.WriteString(linkRefsIn(html[last:]))
	return b.String()
}

func linkRefsIn(s string) string {
	return htmlRef.ReplaceAllStringFunc(s, func(m string) string {
		sm := htmlRef.FindStringSubmatch(m)
		k := index.Key{Type: index.Type(sm[2]), ID: sm[3]}
		return sm[1] + `<a href="` + elemURL(k) + `">` + k.String() + `</a>`
	})
}

// nodeText returns the plain text of an inline node tree (a heading's title).
func nodeText(n ast.Node, src []byte) string {
	var b strings.Builder
	ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// codeCSS holds the code color classes, light or dark following the system theme. Each style is
// scoped to its theme: a color one style sets and the other doesn't must not leak across.
var codeCSS = sync.OnceValue(func() template.CSS {
	f := chromahtml.New(chromahtml.WithClasses(true))
	var b bytes.Buffer
	b.WriteString("@media not (prefers-color-scheme: dark) {\n")
	f.WriteCSS(&b, styles.Get("github"))
	b.WriteString("}\n@media (prefers-color-scheme: dark) {\n")
	f.WriteCSS(&b, styles.Get("github-dark"))
	b.WriteString("}\n")
	return template.CSS(b.String())
})

// --- Layout ---

type pageView struct {
	Title   string
	URL     string // this page's URL, to highlight it in the sidebar
	TOC     []tocItem
	Mermaid bool
}

type layoutView struct {
	pageView
	Site     string
	General  []*navNode
	HomeURL  string
	HomeIs   bool
	Trees    []treeView
	Elements []typeView
	ElemsIs  bool
	Body     template.HTML
	CodeCSS  template.CSS
}

// writePage renders the template name with data inside the docs-site layout.
func writePage(w http.ResponseWriter, ix *index.Index, p pageView, name string, data any) {
	var body bytes.Buffer
	if err := templates.ExecuteTemplate(&body, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tree := generalTree(ix)
	markCurrent(tree, p.URL)
	lv := layoutView{
		pageView: p,
		Site:     filepath.Base(ix.Root),
		General:  tree.Children,
		HomeIs:   p.URL == "/",
		ElemsIs:  p.URL == "/elements",
		Body:     template.HTML(body.String()),
		CodeCSS:  codeCSS(),
	}
	if tree.HasPage {
		lv.HomeURL = "/"
	}
	lv.Trees = elementTrees(ix, p.URL)
	for _, t := range index.Types {
		tv := typeView{Name: t.Folder()}
		for _, e := range ix.List(t) {
			u := elemURL(e.Key)
			tv.Entries = append(tv.Entries, entryView{ID: e.Key.ID, URL: u, HasPage: e.Page != "", Current: u == p.URL})
			if u == p.URL {
				tv.Open = true
			}
		}
		lv.Elements = append(lv.Elements, tv)
	}
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, "layout", lv); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}

var templates = template.Must(template.New("").Funcs(template.FuncMap{"inc": func(i int) int { return i + 1 }}).Parse(`
{{define "layout"}}<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · {{.Site}}</title>
<style>
:root { --bg:#fff; --fg:#1f2328; --muted:#656d76; --line:#d0d7de; --link:#0969da; --soft:#f6f8fa; --hl:#fff8c5; --side:#f6f8fa; --cur:#ddf4ff; }
@media (prefers-color-scheme: dark) { :root { --bg:#0d1117; --fg:#e6edf3; --muted:#8d96a0; --line:#30363d; --link:#4493f8; --soft:#161b22; --hl:#3b2e00; --side:#010409; --cur:#1f3a5f; } }
* { box-sizing:border-box; }
body { background:var(--bg); color:var(--fg); font:15px/1.6 system-ui,-apple-system,sans-serif; margin:0; }
a { color:var(--link); text-decoration:none; } a:hover { text-decoration:underline; }
.topbar { position:sticky; top:0; z-index:10; display:flex; align-items:center; gap:12px; height:48px; padding:0 16px; background:var(--bg); border-bottom:1px solid var(--line); }
.topbar .site { font-weight:600; color:var(--fg); }
.menu { display:none; cursor:pointer; font-size:20px; user-select:none; }
.layout { display:grid; grid-template-columns:270px minmax(0,1fr) 220px; }
.sidebar { position:sticky; top:48px; height:calc(100vh - 48px); overflow-y:auto; padding:16px 12px 48px; background:var(--side); border-right:1px solid var(--line); font-size:14px; }
.sidebar h4 { margin:20px 8px 6px; font-size:12px; text-transform:uppercase; letter-spacing:.04em; color:var(--muted); }
.sidebar h4:first-child { margin-top:4px; }
.sidebar ul { list-style:none; margin:0; padding:0 0 0 12px; } .sidebar > ul { padding-left:0; }
.sidebar li > a, .sidebar summary { display:block; padding:3px 8px; border-radius:6px; color:var(--fg); }
.sidebar summary { cursor:pointer; list-style:none; } .sidebar summary::-webkit-details-marker { display:none; }
.sidebar summary::before { content:""; display:inline-block; margin:0 7px 0 -2px; vertical-align:middle; border-left:5px solid var(--muted); border-top:4px solid transparent; border-bottom:4px solid transparent; transition:transform .1s; }
.sidebar details[open] > summary::before { transform:rotate(90deg); }
.sidebar summary a { color:inherit; display:inline; padding:1px 4px; border-radius:4px; }
.sidebar a.current { background:var(--cur); font-weight:600; }
.sidebar .ids a, .sidebar a.id { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; font-size:12.5px; }
.sidebar .group { color:var(--muted); font-style:italic; }
.sidebar li > span.group { display:block; padding:3px 8px; }
.sidebar .tree summary, .sidebar .tree li > a, .sidebar .tree li > span { white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
.sidebar select { width:calc(100% - 16px); margin:0 8px 6px; padding:3px 4px; font:inherit; font-size:13px; color:var(--fg); background:var(--bg); border:1px solid var(--line); border-radius:6px; }
.content { min-width:0; max-width:900px; width:100%; margin:0 auto; padding:28px 40px 96px; }
.toc { position:sticky; top:48px; height:calc(100vh - 48px); overflow-y:auto; padding:28px 16px; font-size:13px; }
.toc h4 { margin:0 0 8px; font-size:12px; text-transform:uppercase; letter-spacing:.04em; color:var(--muted); }
.toc ul { list-style:none; margin:0; padding:0; } .toc li { padding:3px 0; } .toc li.l3 { padding-left:12px; } .toc a { color:var(--muted); } .toc a:hover { color:var(--link); }
h1 { font-size:28px; line-height:1.25; margin:0 0 16px; } h1.id { font-family:ui-monospace,monospace; font-size:22px; }
h2 { font-size:20px; margin:32px 0 12px; padding-bottom:6px; border-bottom:1px solid var(--line); } h3 { font-size:16px; margin:24px 0 8px; }
h2[id], h3[id] { scroll-margin-top:64px; }
.meta { color:var(--muted); font-size:13px; margin-bottom:20px; } .meta div { margin:2px 0; }
.doc { border:1px solid var(--line); border-radius:8px; padding:4px 24px; margin-bottom:24px; }
.missing { color:var(--muted); font-style:italic; font-weight:normal; }
table { border-collapse:collapse; width:100%; font-size:14px; margin:12px 0; } th, td { padding:6px 12px; border:1px solid var(--line); text-align:left; vertical-align:top; } th { background:var(--soft); }
table.rel td { border:0; border-bottom:1px solid var(--line); padding:4px 12px 4px 0; font-family:ui-monospace,SFMono-Regular,Menlo,monospace; font-size:13px; }
code, pre, .src { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; }
:not(pre) > code { background:var(--soft); padding:.15em .35em; border-radius:4px; font-size:85%; }
pre { background:var(--soft); padding:12px 16px; border-radius:6px; overflow-x:auto; font-size:13px; line-height:1.45; }
pre.mermaid { background:transparent; text-align:center; }
pre.diagram { position:relative; cursor:zoom-in; border:1px solid transparent; transition:border-color .15s; }
pre.diagram:hover { border-color:var(--line); }
.diagram-open { position:absolute; top:6px; right:6px; width:30px; height:30px; padding:0; font-size:16px; line-height:1; cursor:pointer; color:var(--fg); background:var(--bg); border:1px solid var(--line); border-radius:6px; opacity:0; transition:opacity .15s; }
pre.diagram:hover .diagram-open, .diagram-open:focus-visible { opacity:1; }
@media (hover:none) { .diagram-open { opacity:1; } }
body.diagram-open-body { overflow:hidden; }
.diagram-view { position:fixed; inset:0; z-index:100; display:flex; flex-direction:column; background:var(--bg); }
.diagram-bar { display:flex; align-items:center; gap:6px; padding:8px 12px; border-bottom:1px solid var(--line); background:var(--side); }
.diagram-bar button { min-width:32px; height:30px; padding:0 10px; font:inherit; font-size:13px; color:var(--fg); background:var(--bg); border:1px solid var(--line); border-radius:6px; cursor:pointer; }
.diagram-bar button:hover { border-color:var(--link); }
.diagram-bar [data-a="tab"] { margin-left:auto; }
.diagram-zoom { min-width:48px; text-align:center; font-size:13px; color:var(--muted); font-variant-numeric:tabular-nums; }
.diagram-stage { position:relative; flex:1; overflow:hidden; cursor:grab; touch-action:none; }
.diagram-stage:active { cursor:grabbing; }
.diagram-canvas { position:absolute; top:0; left:0; transform-origin:0 0; }
.diagram-canvas svg { display:block; max-width:none; }
img { max-width:100%; }
blockquote { margin:0; padding:0 16px; color:var(--muted); border-left:4px solid var(--line); }
.types { display:grid; grid-template-columns:repeat(auto-fill,minmax(240px,1fr)); gap:16px; }
.types ul { list-style:none; padding:0; margin:0; font-family:ui-monospace,monospace; font-size:13px; } .types li { padding:2px 0; } .types h2 { border:0; }
.src { font-size:12.5px; border:1px solid var(--line); border-radius:8px; overflow-x:auto; }
.src div { white-space:pre; padding:0 12px 0 0; } .src div:target { background:var(--hl); }
.src a { display:inline-block; width:44px; text-align:right; padding-right:12px; color:var(--muted); user-select:none; }
{{.CodeCSS}}
pre.chroma { background:var(--soft); }
@media (max-width:1200px) { .layout { grid-template-columns:270px minmax(0,1fr); } .toc { display:none; } }
@media (max-width:860px) {
  .menu { display:block; } .layout { grid-template-columns:minmax(0,1fr); }
  .sidebar { display:none; position:fixed; top:48px; left:0; width:300px; z-index:9; box-shadow:0 8px 24px rgba(0,0,0,.2); }
  #nav:checked ~ .layout .sidebar { display:block; }
  .content { padding:20px 16px 64px; }
}
</style></head><body>
<input type="checkbox" id="nav" hidden>
<header class="topbar"><label for="nav" class="menu" title="Menu">☰</label><a class="site" href="/">{{.Site}}</a></header>
<div class="layout">
<nav class="sidebar">
{{if or .HomeURL .General}}<h4>Docs</h4>
{{if .HomeURL}}<ul><li><a href="/"{{if .HomeIs}} class="current"{{end}}>Overview</a></li></ul>{{end}}
{{template "navtree" .General}}{{end}}
{{if .Trees}}<h4>Element tree</h4>
<select id="tree-view" aria-label="Tree order">{{range .Trees}}<option value="{{.ID}}">{{.Label}}</option>{{end}}</select>
{{range $i, $v := .Trees}}<div class="tree" data-view="{{$v.ID}}"{{if $i}} hidden{{end}}>{{template "elemtree" $v.Roots}}</div>{{end}}
<script>(function () {
  var sel = document.getElementById("tree-view"), saved = null;
  try { saved = localStorage.getItem("fwdocs-tree"); } catch (e) {}
  function show(id) {
    var found = false;
    document.querySelectorAll(".tree").forEach(function (t) { var on = t.dataset.view === id; t.hidden = !on; found = found || on; });
    if (found) sel.value = id;
    return found;
  }
  if (!saved || !show(saved)) show(sel.options[0].value);
  sel.addEventListener("change", function () { show(sel.value); try { localStorage.setItem("fwdocs-tree", sel.value); } catch (e) {} });
})();</script>{{end}}
<h4>Elements</h4><ul><li><a href="/elements"{{if .ElemsIs}} class="current"{{end}}>All elements</a></li>
{{range .Elements}}<li><details{{if .Open}} open{{end}}><summary>{{.Name}} <span class="missing">{{len .Entries}}</span></summary>
<ul class="ids">{{range .Entries}}<li><a href="{{.URL}}"{{if .Current}} class="current"{{end}}>{{.ID}}</a></li>{{end}}</ul></details></li>{{end}}</ul>
</nav>
<main class="content">{{.Body}}</main>
<aside class="toc">{{if .TOC}}<h4>On this page</h4><ul>{{range .TOC}}<li class="l{{.Level}}"><a href="#{{.ID}}">{{.Text}}</a></li>{{end}}</ul>{{end}}</aside>
</div>
{{if .Mermaid}}<script src="/assets/mermaid.min.js"></script>
<script src="/assets/diagrams.js"></script>{{end}}
</body></html>{{end}}

{{define "navtree"}}<ul>{{range .}}{{if .IsDir}}<li><details{{if .Open}} open{{end}}><summary>{{if .HasPage}}<a href="{{.URL}}"{{if .Current}} class="current"{{end}}>{{.Title}}</a>{{else}}{{.Title}}{{end}}</summary>{{template "navtree" .Children}}</details></li>
{{else}}<li><a href="{{.URL}}"{{if .Current}} class="current"{{end}}>{{.Title}}</a></li>
{{end}}{{end}}</ul>{{end}}

{{define "elemtree"}}<ul>{{range .}}{{if .Children}}<li><details{{if .Open}} open{{end}}><summary>{{template "treelabel" .}}</summary>{{template "elemtree" .Children}}</details></li>
{{else}}<li>{{template "treelabel" .}}</li>
{{end}}{{end}}</ul>{{end}}

{{define "treelabel"}}{{if .URL}}<a href="{{.URL}}" title="{{.Label}}"{{if and .ID .Current}} class="id current"{{else if .ID}} class="id"{{else if .Current}} class="current"{{end}}>{{.Label}}</a>{{else}}<span class="group">{{.Label}}</span>{{end}}{{end}}

{{define "general"}}<article>{{.Content}}</article>
<div class="meta" style="margin-top:40px">Source: <a href="/f/{{.Page}}">{{.Page}}</a></div>{{end}}

{{define "folder"}}<h1>{{.Title}}</h1><ul>{{range .Children}}<li><a href="{{.URL}}">{{.Title}}</a></li>{{else}}<li class="missing">empty</li>{{end}}</ul>{{end}}

{{define "elements"}}<h1>Elements</h1><div class="meta">Elements found in code and docs. Missing doc pages are marked.</div>
<div class="types">{{range .}}<section><h2>{{.Name}}</h2><ul>
{{range .Entries}}<li><a href="{{.URL}}">{{.ID}}</a>{{if not .HasPage}} <span class="missing">no doc page</span>{{end}}</li>
{{else}}<li class="missing">none</li>{{end}}</ul></section>{{end}}</div>{{end}}

{{define "element"}}<h1 class="id">{{.Key}}</h1><div class="meta">
{{range .Files}}<div>Code definition: <a href="{{.URL}}">{{.Text}}</a></div>{{end}}
<div>Documentation page: {{if .Page}}<a href="/f/{{.Page}}">{{.Page}}</a>{{else}}<span class="missing">none (expected {{.Expected}})</span>{{end}}</div></div>
{{if .Content}}<div class="doc">{{.Content}}</div>{{end}}
{{range .Sections}}<h2 id="{{.ID}}">{{.Title}}</h2>{{if .Rows}}<table class="rel">{{range .Rows}}<tr>
<td>{{if .Element.URL}}<a href="{{.Element.URL}}">{{.Element.Text}}</a>{{else}}{{.Element.Text}}{{end}}</td>
<td><a href="{{.Loc.URL}}">{{.Loc.Text}}</a></td>
<td>{{if .Via.URL}}<a href="{{.Via.URL}}">{{.Via.Text}}</a>{{end}}</td></tr>{{end}}</table>
{{else}}<div class="missing">none</div>{{end}}{{end}}{{end}}

{{define "file"}}<h1 class="id">{{.Path}}</h1><div class="meta"><div>Element: {{if .Element.URL}}<a href="{{.Element.URL}}">{{.Element.Text}}</a>{{else}}<span class="missing">none</span>{{end}}</div></div>
{{if .Refs}}<h2>References</h2><table class="rel">{{range .Refs}}<tr><td><a href="{{.Element.URL}}">{{.Element.Text}}</a></td><td><a href="{{.Loc.URL}}">{{.Loc.Text}}</a></td></tr>{{end}}</table>{{end}}
<h2>Source</h2><div class="src">{{range $i, $l := .Lines}}<div id="L{{inc $i}}"><a href="#L{{inc $i}}">{{inc $i}}</a>{{$l}}</div>{{end}}</div>{{end}}
`))
