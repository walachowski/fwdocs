package main

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/walachowski/fwdocs/internal/index"
)

// generalDir holds the general pages: the big picture that spans many elements.
const generalDir = "docs/general/"

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true}

// navNode is a general page or folder in the sidebar tree.
type navNode struct {
	Title    string
	URL      string
	IsDir    bool
	HasPage  bool   // a folder with an index.md
	Page     string // repo-relative path of the page (index.md for a folder)
	Children []*navNode
	Current  bool
	Open     bool

	name     string // file or folder name, for sorting
	order    int
	hasOrder bool
}

var orderPrefix = regexp.MustCompile(`^(\d+)-(.+)$`)

// splitOrder separates an optional number prefix ("01-context") from a name.
func splitOrder(name string) (int, bool, string) {
	if m := orderPrefix.FindStringSubmatch(name); m != nil {
		n, err := strconv.Atoi(m[1])
		if err == nil {
			return n, true, m[2]
		}
	}
	return 0, false, name
}

// prettyName turns a file or folder name into a title: no prefix, no extension, spaces.
func prettyName(name string) string {
	_, _, rest := splitOrder(strings.TrimSuffix(name, ".md"))
	rest = strings.NewReplacer("-", " ", "_", " ").Replace(rest)
	if rest == "" {
		return name
	}
	return strings.ToUpper(rest[:1]) + rest[1:]
}

// firstHeading returns the text of the first "# " heading outside code blocks.
func firstHeading(data []byte) string {
	fence := ""
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			continue
		}
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line[2:]), "#"))
		}
	}
	return ""
}

func generalURL(rel string) string {
	return (&url.URL{Path: "/g/" + rel}).EscapedPath()
}

// generalPages returns the paths of the general pages and of the folders holding them, relative to the root.
func generalPages(ix *index.Index) (pages []string, dirs map[string]bool) {
	dirs = map[string]bool{}
	for _, f := range ix.Files {
		if !strings.HasPrefix(f, generalDir) || !strings.HasSuffix(f, ".md") {
			continue
		}
		pages = append(pages, f)
		for d := path.Dir(f); d+"/" != generalDir && strings.HasPrefix(d+"/", generalDir); d = path.Dir(d) {
			dirs[d] = true
		}
	}
	return pages, dirs
}

// generalTree builds the sidebar tree of the general pages. The root's index.md is the home page
// and not part of the tree.
func generalTree(ix *index.Index) *navNode {
	root := &navNode{IsDir: true, URL: "/"}
	folders := map[string]*navNode{"": root}
	var folder func(rel string) *navNode
	folder = func(rel string) *navNode {
		if n, ok := folders[rel]; ok {
			return n
		}
		name := path.Base(rel)
		n := &navNode{IsDir: true, Title: prettyName(name), URL: generalURL(rel + "/"), name: name}
		n.order, n.hasOrder, _ = splitOrder(name)
		parent := folder(strings.TrimSuffix(path.Dir(rel), "."))
		parent.Children = append(parent.Children, n)
		folders[rel] = n
		return n
	}
	pages, _ := generalPages(ix)
	for _, p := range pages {
		rel := strings.TrimPrefix(p, generalDir)
		dir, name := path.Split(rel)
		dir = strings.TrimSuffix(dir, "/")
		title := ""
		if data, err := os.ReadFile(filepath.Join(ix.Root, filepath.FromSlash(p))); err == nil {
			title = firstHeading(data)
		}
		if name == "index.md" {
			f := folder(dir)
			f.HasPage, f.Page = true, p
			if title != "" {
				f.Title = title
			}
			if dir == "" {
				f.URL = "/"
			}
			continue
		}
		if title == "" {
			title = prettyName(name)
		}
		n := &navNode{Title: title, URL: generalURL(rel), Page: p, name: name}
		n.order, n.hasOrder, _ = splitOrder(name)
		f := folder(dir)
		f.Children = append(f.Children, n)
	}
	sortTree(root)
	return root
}

// sortTree orders numbered entries by number, then the rest by title.
func sortTree(n *navNode) {
	sort.SliceStable(n.Children, func(i, j int) bool {
		a, b := n.Children[i], n.Children[j]
		if a.hasOrder != b.hasOrder {
			return a.hasOrder
		}
		if a.hasOrder && a.order != b.order {
			return a.order < b.order
		}
		return strings.ToLower(a.Title) < strings.ToLower(b.Title)
	})
	for _, c := range n.Children {
		sortTree(c)
	}
}

// markCurrent highlights the node with the given URL and opens the folders above it.
func markCurrent(n *navNode, u string) bool {
	found := false
	for _, c := range n.Children {
		if c.URL == u {
			c.Current, found = true, true
			c.Open = c.IsDir
		}
		if markCurrent(c, u) {
			c.Open, found = true, true
		}
	}
	return found
}

// findFolder returns the tree node of a folder (path relative to docs/general, "" for the root).
func findFolder(root *navNode, rel string) *navNode {
	u := "/"
	if rel != "" {
		u = generalURL(rel + "/")
	}
	if root.URL == u {
		return root
	}
	var walk func(n *navNode) *navNode
	walk = func(n *navNode) *navNode {
		for _, c := range n.Children {
			if c.IsDir && c.URL == u {
				return c
			}
			if f := walk(c); f != nil {
				return f
			}
		}
		return nil
	}
	return walk(root)
}

// linkRewriter turns relative Markdown links, written as on the git host, into links to this website:
// general pages and folders, element pages, images and source files.
type linkRewriter struct {
	page  string // repo-relative path of the page being rendered
	files map[string]bool
	dirs  map[string]bool // folders holding general pages
	pages map[string]index.Key
}

func newLinkRewriter(ix *index.Index, page string) *linkRewriter {
	lr := &linkRewriter{page: page, files: map[string]bool{}, pages: map[string]index.Key{}}
	for _, f := range ix.Files {
		lr.files[f] = true
	}
	_, lr.dirs = generalPages(ix)
	for k, p := range ix.Pages {
		lr.pages[p] = k
	}
	return lr
}

func (lr *linkRewriter) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Link:
			v.Destination = []byte(lr.rewrite(string(v.Destination)))
		case *ast.Image:
			v.Destination = []byte(lr.rewrite(string(v.Destination)))
		}
		return ast.WalkContinue, nil
	})
}

func (lr *linkRewriter) rewrite(dest string) string {
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") {
		return dest
	}
	p := path.Clean(path.Join(path.Dir(lr.page), u.Path))
	if p == ".." || strings.HasPrefix(p, "../") {
		return dest
	}
	frag := ""
	if u.Fragment != "" {
		frag = "#" + u.EscapedFragment()
	}
	switch {
	case lr.pages[p] != (index.Key{}):
		return elemURL(lr.pages[p]) + frag
	case p+"/" == generalDir:
		return "/" + frag
	case strings.HasPrefix(p, generalDir) && lr.files[p]:
		if path.Base(p) == "index.md" {
			if d := path.Dir(p); d+"/" == generalDir {
				return "/" + frag
			}
			return generalURL(strings.TrimPrefix(path.Dir(p), generalDir)+"/") + frag
		}
		if strings.HasSuffix(p, ".md") || imageExts[strings.ToLower(path.Ext(p))] {
			return generalURL(strings.TrimPrefix(p, generalDir)) + frag
		}
		return fileURL(p, 0) + frag
	case lr.dirs[p]:
		return generalURL(strings.TrimPrefix(p, generalDir)+"/") + frag
	case lr.files[p]:
		return fileURL(p, 0) + frag
	}
	return dest
}
