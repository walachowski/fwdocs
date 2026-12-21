// Package index scans a project for @type id references in code and docs
// and answers relationship queries over them.
package index

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Type string

const (
	Node        Type = "node"
	Feature     Type = "feature"
	Requirement Type = "requirement"
	ADR         Type = "adr"
	Concept     Type = "concept"
)

var Types = []Type{Node, Feature, Requirement, ADR, Concept}

func ParseType(s string) (Type, bool) {
	for _, t := range Types {
		if string(t) == s {
			return t, true
		}
	}
	return "", false
}

// Folder is the docs/ subfolder holding the pages of this type.
func (t Type) Folder() string { return string(t) + "s" }

// PagePath is where the doc page of an element is expected.
func PagePath(k Key) string { return "docs/" + k.Type.Folder() + "/" + k.ID + ".md" }

type Key struct {
	Type Type
	ID   string
}

func (k Key) String() string { return "@" + string(k.Type) + " " + k.ID }

type Kind int

const (
	Code Kind = iota
	Test
	Doc
	Def // a plain @node in code: defines the file as that node
)

// Ref is one @type id occurrence. Path is relative to the root, slash-separated.
type Ref struct {
	Target Key
	Path   string
	Line   int
	Kind   Kind
}

type Index struct {
	Root       string
	Files      []string
	Pages      map[Key]string
	NodeDefs   map[string][]Ref
	Refs       []Ref
	pageByPath map[string]Key
	nodeByPath map[string]string
}

var refPattern = regexp.MustCompile(`(?:^|[^A-Za-z0-9_@])(@verifies[ \t]+)?@(node|feature|requirement|adr|concept)[ \t]+([a-z0-9]+(?:-[a-z0-9]+)*)`)

const maxFileSize = 4 << 20

func Build(root string) (*Index, error) {
	files, err := listFiles(root)
	if err != nil {
		return nil, err
	}
	ix := &Index{
		Root:       root,
		Pages:      map[Key]string{},
		NodeDefs:   map[string][]Ref{},
		pageByPath: map[string]Key{},
		nodeByPath: map[string]string{},
	}
	for _, rel := range files {
		// git lists tracked files deleted from the working tree; they don't exist.
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		ix.Files = append(ix.Files, rel)
		if k, ok := pageKey(rel); ok {
			ix.Pages[k] = rel
			ix.pageByPath[rel] = k
		}
		if len(data) > maxFileSize || isBinary(data) {
			continue
		}
		for _, r := range Parse(rel, data) {
			if r.Kind != Def {
				ix.Refs = append(ix.Refs, r)
				continue
			}
			ix.NodeDefs[r.Target.ID] = append(ix.NodeDefs[r.Target.ID], r)
			if _, ok := ix.nodeByPath[rel]; !ok {
				ix.nodeByPath[rel] = r.Target.ID
			}
		}
	}
	return ix, nil
}

// Parse returns every @type id occurrence in the content of the file at rel.
func Parse(rel string, data []byte) []Ref {
	if !bytes.Contains(data, []byte("@")) {
		return nil
	}
	doc := isDocFile(rel)
	var refs []Ref
	for i, line := range strings.Split(string(data), "\n") {
		for _, m := range refPattern.FindAllStringSubmatch(line, -1) {
			r := Ref{Target: Key{Type(m[2]), m[3]}, Path: rel, Line: i + 1}
			switch {
			case doc:
				r.Kind = Doc
			case m[1] != "":
				r.Kind = Test
			case r.Target.Type == Node:
				r.Kind = Def
			default:
				r.Kind = Code
			}
			refs = append(refs, r)
		}
	}
	return refs
}

// FileRefs returns the references made in the file at path, node definitions included.
func (ix *Index) FileRefs(path string) []Ref {
	var refs []Ref
	for _, defs := range ix.NodeDefs {
		for _, d := range defs {
			if d.Path == path {
				refs = append(refs, d)
			}
		}
	}
	for _, r := range ix.Refs {
		if r.Path == path {
			refs = append(refs, r)
		}
	}
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].Line < refs[j].Line })
	return refs
}

// Owner returns the element a file belongs to: the node it defines or the doc page it is.
func (ix *Index) Owner(path string) (Key, bool) {
	if id, ok := ix.nodeByPath[path]; ok {
		return Key{Node, id}, true
	}
	k, ok := ix.pageByPath[path]
	return k, ok
}

// Related is the element at the other end of a relationship and the reference
// that creates it. Other is zero when the reference sits in a file that is
// neither a node nor a doc page. Via is set when the relationship was found
// through one of a feature's requirements.
type Related struct {
	Ref
	Other Key
	Via   Key
}

type Element struct {
	Key     Key
	Page    string
	Defs    []Ref
	Related []Related
}

// Lookup collects everything related to an element. Relationships are
// bidirectional, so it doesn't matter on which side the reference is written.
func (ix *Index) Lookup(k Key) (*Element, bool) {
	e := &Element{Key: k, Page: ix.Pages[k]}
	if k.Type == Node {
		e.Defs = ix.NodeDefs[k.ID]
	}
	owned := func(path string) bool {
		o, ok := ix.Owner(path)
		return (ok && o == k) || (e.Page != "" && path == e.Page)
	}
	var reqs []Key
	for _, r := range ix.Refs {
		switch {
		case owned(r.Path) && r.Target != k:
			if k.Type == Feature && r.Kind == Doc && r.Target.Type == Requirement {
				reqs = append(reqs, r.Target)
			}
			// Links on the element's own page are part of its page content.
			if r.Kind != Doc {
				e.Related = append(e.Related, Related{Ref: r, Other: r.Target})
			}
		case r.Target == k && !owned(r.Path):
			o, _ := ix.Owner(r.Path)
			e.Related = append(e.Related, Related{Ref: r, Other: o})
		}
	}
	for _, req := range reqs {
		for _, r := range ix.Refs {
			if r.Target == req && r.Kind != Doc {
				o, _ := ix.Owner(r.Path)
				e.Related = append(e.Related, Related{Ref: r, Other: o, Via: req})
			}
		}
	}
	sort.SliceStable(e.Related, func(i, j int) bool {
		a, b := e.Related[i], e.Related[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	found := e.Page != "" || len(e.Defs) > 0 || len(e.Related) > 0
	return e, found
}

// FeatureRequirements maps each feature with a page to the requirements its page lists, in page order.
func (ix *Index) FeatureRequirements() map[Key][]Key {
	out := map[Key][]Key{}
	for _, r := range ix.Refs {
		k, ok := ix.pageByPath[r.Path]
		if !ok || k.Type != Feature || r.Kind != Doc || r.Target.Type != Requirement {
			continue
		}
		dup := false
		for _, have := range out[k] {
			dup = dup || have == r.Target
		}
		if !dup {
			out[k] = append(out[k], r.Target)
		}
	}
	return out
}

// Implementers maps each requirement to the nodes whose files reference it in
// production code, sorted by ID. Tests and doc pages don't implement.
func (ix *Index) Implementers() map[Key][]Key {
	out := map[Key][]Key{}
	for _, r := range ix.Refs {
		if r.Kind != Code || r.Target.Type != Requirement {
			continue
		}
		id, ok := ix.nodeByPath[r.Path]
		if !ok {
			continue
		}
		n := Key{Node, id}
		dup := false
		for _, have := range out[r.Target] {
			dup = dup || have == n
		}
		if !dup {
			out[r.Target] = append(out[r.Target], n)
		}
	}
	for _, nodes := range out {
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	}
	return out
}

type Entry struct {
	Key   Key
	Page  string
	Files []string
}

// List returns every known element of a type: with a doc page, defined in code, or referenced.
func (ix *Index) List(t Type) []Entry {
	ids := map[string]bool{}
	for k := range ix.Pages {
		if k.Type == t {
			ids[k.ID] = true
		}
	}
	if t == Node {
		for id := range ix.NodeDefs {
			ids[id] = true
		}
	}
	for _, r := range ix.Refs {
		if r.Target.Type == t {
			ids[r.Target.ID] = true
		}
	}
	entries := make([]Entry, 0, len(ids))
	for id := range ids {
		k := Key{t, id}
		e := Entry{Key: k, Page: ix.Pages[k]}
		if t == Node {
			for _, d := range ix.NodeDefs[id] {
				e.Files = append(e.Files, d.Path)
			}
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Key.ID < entries[j].Key.ID })
	return entries
}

func pageKey(rel string) (Key, bool) {
	parts := strings.Split(rel, "/")
	if len(parts) != 3 || parts[0] != "docs" || !strings.HasSuffix(parts[2], ".md") {
		return Key{}, false
	}
	for _, t := range Types {
		if parts[1] == t.Folder() {
			return Key{t, strings.TrimSuffix(parts[2], ".md")}, true
		}
	}
	return Key{}, false
}

func isDocFile(rel string) bool {
	return strings.HasPrefix(rel, "docs/") && strings.HasSuffix(rel, ".md")
}

func isBinary(data []byte) bool {
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	return bytes.IndexByte(head, 0) >= 0
}

// listFiles prefers git so .gitignore is respected, and falls back to a walk
// that skips hidden directories and node_modules.
func listFiles(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err == nil {
		var files []string
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" {
				files = append(files, f)
			}
		}
		sort.Strings(files)
		return files, nil
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, err
}
