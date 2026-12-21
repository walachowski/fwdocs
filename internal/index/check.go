package index

import (
	"fmt"
	"regexp"
	"sort"
)

// Issue is one gap found by Check. Where lists the locations that show it.
type Issue struct {
	Problem string
	Subject string
	Where   []string
}

const (
	NoPage            = "no doc page"
	Unreferenced      = "doc page nothing references"
	NodeInManyFiles   = "node defined in several files"
	FileWithManyNodes = "file defines several nodes"
	NoCode            = "requirement without production code"
	NoTest            = "requirement without test"
	NoRequirements    = "feature without requirements"
	NoFeature         = "requirement in no feature"
	InvalidID         = "invalid id (kebab-case, at most 4 words)"
)

// Problems lists every problem Check reports, in output order.
var Problems = []string{NoPage, Unreferenced, NodeInManyFiles, FileWithManyNodes, NoCode, NoTest, NoRequirements, NoFeature, InvalidID}

var validID = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+){0,3}$`)

// Check reports structural gaps between code, tests and docs.
func (ix *Index) Check() []Issue {
	var issues []Issue
	add := func(problem string, k Key, where ...string) {
		issues = append(issues, Issue{problem, k.String(), where})
	}
	loc := func(r Ref) string { return fmt.Sprintf("%s:%d", r.Path, r.Line) }

	// Every key that appears anywhere, with all of its occurrences.
	seen := map[Key][]Ref{}
	for id, defs := range ix.NodeDefs {
		seen[Key{Node, id}] = append(seen[Key{Node, id}], defs...)
	}
	for _, r := range ix.Refs {
		seen[r.Target] = append(seen[r.Target], r)
	}
	for k := range ix.Pages {
		if _, ok := seen[k]; !ok {
			seen[k] = nil
		}
	}

	for k, occ := range seen {
		var where []string
		for _, r := range occ {
			where = append(where, loc(r))
		}
		page, hasPage := ix.Pages[k]
		if !validID.MatchString(k.ID) {
			if hasPage {
				where = append(where, page)
			}
			add(InvalidID, k, where...)
		}
		if !hasPage {
			add(NoPage, k, where...)
			continue
		}
		// ADRs keep history, so an ADR nothing points to any more is fine.
		// Features are covered by their requirements' code and test checks.
		if k.Type != ADR && k.Type != Feature && !referencedOutside(occ, page) {
			add(Unreferenced, k, page)
		}
	}

	for id, defs := range ix.NodeDefs {
		paths := map[string]bool{}
		for _, d := range defs {
			paths[d.Path] = true
		}
		if len(paths) > 1 {
			var where []string
			for _, d := range defs {
				where = append(where, loc(d))
			}
			add(NodeInManyFiles, Key{Node, id}, where...)
		}
	}
	byFile := map[string][]Ref{}
	for _, defs := range ix.NodeDefs {
		for _, d := range defs {
			byFile[d.Path] = append(byFile[d.Path], d)
		}
	}
	for path, defs := range byFile {
		ids := map[string]bool{}
		for _, d := range defs {
			ids[d.Target.ID] = true
		}
		if len(ids) > 1 {
			var names []string
			for id := range ids {
				names = append(names, id)
			}
			sort.Strings(names)
			issues = append(issues, Issue{FileWithManyNodes, path, names})
		}
	}

	inFeature := map[Key]bool{}
	for _, reqs := range ix.FeatureRequirements() {
		for _, r := range reqs {
			inFeature[r] = true
		}
	}
	for k, occ := range seen {
		switch k.Type {
		case Requirement:
			if !inFeature[k] {
				var where []string
				if page, ok := ix.Pages[k]; ok {
					where = append(where, page)
				}
				add(NoFeature, k, where...)
			}
			var code, test bool
			for _, r := range occ {
				code = code || r.Kind == Code
				test = test || r.Kind == Test
			}
			if !code {
				add(NoCode, k)
			}
			if !test {
				add(NoTest, k)
			}
		case Feature:
			page, ok := ix.Pages[k]
			if !ok {
				continue
			}
			has := false
			for _, r := range ix.Refs {
				has = has || (r.Path == page && r.Target.Type == Requirement)
			}
			if !has {
				add(NoRequirements, k, page)
			}
		}
	}

	order := map[string]int{}
	for i, p := range Problems {
		order[p] = i
	}
	sort.Slice(issues, func(i, j int) bool {
		a, b := issues[i], issues[j]
		if a.Problem != b.Problem {
			return order[a.Problem] < order[b.Problem]
		}
		return a.Subject < b.Subject
	})
	for _, is := range issues {
		sort.Strings(is.Where)
	}
	return issues
}

// referencedOutside reports whether any occurrence lies outside the element's own page.
func referencedOutside(occ []Ref, page string) bool {
	for _, r := range occ {
		if r.Path != page {
			return true
		}
	}
	return false
}
