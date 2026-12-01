package main

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/walachowski/fwdocs/internal/index"
)

// serve renders the docs as a website. The index is rebuilt on every request,
// so pages always reflect the current state of code and docs.
func serve(root, addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		ix, ok := buildOr500(w, root)
		if !ok {
			return
		}
		var types []typeView
		for _, t := range index.Types {
			tv := typeView{Name: t.Folder()}
			for _, e := range ix.List(t) {
				tv.Entries = append(tv.Entries, entryView{ID: e.Key.ID, URL: elemURL(e.Key), HasPage: e.Page != ""})
			}
			types = append(types, tv)
		}
		render(w, "home", "Docs", types)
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
		render(w, "element", e.Key.String(), elementPage(ix, e))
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
		render(w, "file", path, filePage(ix, path, data))
	})
	return http.ListenAndServe(addr, mux)
}

func buildOr500(w http.ResponseWriter, root string) (*index.Index, bool) {
	ix, err := index.Build(root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil, false
	}
	return ix, true
}

type typeView struct {
	Name    string
	Entries []entryView
}

type entryView struct {
	ID      string
	URL     string
	HasPage bool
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
}

type fileView struct {
	Path    string
	Element link
	Refs    []row
	Lines   []string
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
			v.Content = renderMarkdown(data)
		}
	}
	for _, kind := range sectionKinds {
		sv := sectionView{Title: sectionTitle(e.Key.Type, kind)}
		for _, r := range e.Related {
			if r.Kind != kind {
				continue
			}
			rw := row{Element: elemLink(r.Other), Loc: locLink(r.Ref)}
			if r.Via != (index.Key{}) {
				rw.Via = link{"via " + r.Via.String(), elemURL(r.Via)}
			}
			sv.Rows = append(sv.Rows, rw)
		}
		v.Sections = append(v.Sections, sv)
	}
	return v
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

var md = goldmark.New(goldmark.WithExtensions(extension.GFM))

// htmlRef matches @type id in rendered HTML, so references become links.
var htmlRef = regexp.MustCompile(`(^|[^A-Za-z0-9_@])@(node|feature|requirement|adr|concept)[ \t]+([a-z0-9]+(?:-[a-z0-9]+)*)`)

func renderMarkdown(src []byte) template.HTML {
	var buf bytes.Buffer
	if err := md.Convert(src, &buf); err != nil {
		return template.HTML(template.HTMLEscapeString(string(src)))
	}
	out := htmlRef.ReplaceAllStringFunc(buf.String(), func(m string) string {
		s := htmlRef.FindStringSubmatch(m)
		k := index.Key{Type: index.Type(s[2]), ID: s[3]}
		return s[1] + `<a href="` + elemURL(k) + `">` + k.String() + `</a>`
	})
	return template.HTML(out)
}

var templates = template.Must(template.New("").Funcs(template.FuncMap{"inc": func(i int) int { return i + 1 }}).Parse(`
{{define "top"}}<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.}} · fwdocs</title>
<style>
:root { --bg:#fff; --fg:#1f2328; --muted:#656d76; --line:#d0d7de; --link:#0969da; --soft:#f6f8fa; --hl:#fff8c5; }
@media (prefers-color-scheme: dark) { :root { --bg:#0d1117; --fg:#e6edf3; --muted:#8d96a0; --line:#30363d; --link:#4493f8; --soft:#161b22; --hl:#3b2e00; } }
body { background:var(--bg); color:var(--fg); font:15px/1.55 system-ui,-apple-system,sans-serif; margin:0; }
main { max-width:960px; margin:0 auto; padding:24px 16px 64px; }
a { color:var(--link); text-decoration:none; } a:hover { text-decoration:underline; }
nav { font-size:13px; margin-bottom:16px; } h1 { font-size:22px; margin:0 0 4px; font-family:ui-monospace,monospace; }
.meta { color:var(--muted); font-size:13px; margin-bottom:20px; } .meta div { margin:2px 0; }
.doc { border:1px solid var(--line); border-radius:8px; padding:4px 20px; margin-bottom:24px; }
h2 { font-size:15px; margin:24px 0 8px; } .missing { color:var(--muted); font-style:italic; }
table { border-collapse:collapse; width:100%; font-size:13px; } td { padding:4px 12px 4px 0; border-bottom:1px solid var(--line); vertical-align:top; }
code, pre, td, .src { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; }
pre { background:var(--soft); padding:12px; border-radius:6px; overflow-x:auto; }
.types { display:grid; grid-template-columns:repeat(auto-fill,minmax(260px,1fr)); gap:16px; }
.types ul { list-style:none; padding:0; margin:0; font-family:ui-monospace,monospace; font-size:13px; } .types li { padding:2px 0; }
.src { font-size:12.5px; border:1px solid var(--line); border-radius:8px; overflow-x:auto; }
.src div { white-space:pre; padding:0 12px 0 0; } .src div:target { background:var(--hl); }
.src a { display:inline-block; width:44px; text-align:right; padding-right:12px; color:var(--muted); user-select:none; }
</style></head><body><main><nav><a href="/">fwdocs</a></nav>{{end}}
{{define "bottom"}}</main></body></html>{{end}}

{{define "home"}}<h1>Docs</h1><div class="meta">Elements found in code and docs. Missing doc pages are marked.</div>
<div class="types">{{range .}}<section><h2>{{.Name}}</h2><ul>
{{range .Entries}}<li><a href="{{.URL}}">{{.ID}}</a>{{if not .HasPage}} <span class="missing">no doc page</span>{{end}}</li>
{{else}}<li class="missing">none</li>{{end}}</ul></section>{{end}}</div>{{end}}

{{define "element"}}<h1>{{.Key}}</h1><div class="meta">
{{range .Files}}<div>Code definition: <a href="{{.URL}}">{{.Text}}</a></div>{{end}}
<div>Documentation page: {{if .Page}}<a href="/f/{{.Page}}">{{.Page}}</a>{{else}}<span class="missing">none (expected {{.Expected}})</span>{{end}}</div></div>
{{if .Content}}<div class="doc">{{.Content}}</div>{{end}}
{{range .Sections}}<h2>{{.Title}}</h2>{{if .Rows}}<table>{{range .Rows}}<tr>
<td>{{if .Element.URL}}<a href="{{.Element.URL}}">{{.Element.Text}}</a>{{else}}{{.Element.Text}}{{end}}</td>
<td><a href="{{.Loc.URL}}">{{.Loc.Text}}</a></td>
<td>{{if .Via.URL}}<a href="{{.Via.URL}}">{{.Via.Text}}</a>{{end}}</td></tr>{{end}}</table>
{{else}}<div class="missing">none</div>{{end}}{{end}}{{end}}

{{define "file"}}<h1>{{.Path}}</h1><div class="meta"><div>Element: {{if .Element.URL}}<a href="{{.Element.URL}}">{{.Element.Text}}</a>{{else}}<span class="missing">none</span>{{end}}</div></div>
{{if .Refs}}<h2>References</h2><table>{{range .Refs}}<tr><td><a href="{{.Element.URL}}">{{.Element.Text}}</a></td><td><a href="{{.Loc.URL}}">{{.Loc.Text}}</a></td></tr>{{end}}</table>{{end}}
<h2>Source</h2><div class="src">{{range $i, $l := .Lines}}<div id="L{{inc $i}}"><a href="#L{{inc $i}}">{{inc $i}}</a>{{$l}}</div>{{end}}</div>{{end}}
`))

func render(w http.ResponseWriter, name, title string, data any) {
	var buf bytes.Buffer
	err := templates.ExecuteTemplate(&buf, "top", title)
	if err == nil {
		err = templates.ExecuteTemplate(&buf, name, data)
	}
	if err == nil {
		err = templates.ExecuteTemplate(&buf, "bottom", nil)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}
