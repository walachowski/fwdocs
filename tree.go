package main

import (
	"os"
	"path/filepath"

	"github.com/walachowski/fwdocs/internal/index"
)

// The element trees in the sidebar are derived from the links: a feature lists its
// requirements, and nodes implement requirements by referencing them in code.

const (
	noNode    = "(no node)"
	noFeature = "(no feature)"
)

// treeView is one way of arranging the elements, chosen with the sidebar switch.
type treeView struct {
	ID    string
	Label string
	Roots []*treeNode
}

type treeNode struct {
	Label    string
	URL      string // empty for the (no node) and (no feature) groups
	ID       bool   // the label is an element ID: shown in monospace
	Children []*treeNode
	Current  bool
	Open     bool
}

// treeData holds the links the trees are built from.
type treeData struct {
	ix       *index.Index
	features []index.Key
	reqs     map[index.Key][]index.Key // feature -> requirements, in page order
	impl     map[index.Key][]index.Key // requirement -> nodes
	loose    []index.Key               // requirements in no feature
	titles   map[index.Key]string
}

func newTreeData(ix *index.Index) *treeData {
	d := &treeData{ix: ix, reqs: ix.FeatureRequirements(), impl: ix.Implementers(), titles: map[index.Key]string{}}
	for _, e := range ix.List(index.Feature) {
		d.features = append(d.features, e.Key)
		if e.Page != "" {
			if data, err := os.ReadFile(filepath.Join(ix.Root, filepath.FromSlash(e.Page))); err == nil {
				d.titles[e.Key] = firstHeading(data)
			}
		}
	}
	listed := map[index.Key]bool{}
	for _, rs := range d.reqs {
		for _, r := range rs {
			listed[r] = true
		}
	}
	for _, e := range ix.List(index.Requirement) {
		if !listed[e.Key] {
			d.loose = append(d.loose, e.Key)
		}
	}
	return d
}

func (d *treeData) empty() bool {
	return len(d.features) == 0 && len(d.loose) == 0
}

func (d *treeData) feature(f index.Key) *treeNode {
	if t := d.titles[f]; t != "" {
		return &treeNode{Label: t, URL: elemURL(f)}
	}
	return &treeNode{Label: f.ID, URL: elemURL(f), ID: true}
}

func elem(k index.Key) *treeNode {
	return &treeNode{Label: k.ID, URL: elemURL(k), ID: true}
}

func group(label string) *treeNode {
	return &treeNode{Label: label}
}

// byNode groups requirements under the nodes implementing them, nodes by ID, (no node) last.
func (d *treeData) byNode(reqs []index.Key) []*treeNode {
	var out []*treeNode
	nodes := map[index.Key]*treeNode{}
	var orphans *treeNode
	for _, r := range reqs {
		impl := d.impl[r]
		if len(impl) == 0 {
			if orphans == nil {
				orphans = group(noNode)
			}
			orphans.Children = append(orphans.Children, elem(r))
			continue
		}
		for _, n := range impl {
			if nodes[n] == nil {
				nodes[n] = elem(n)
				out = append(out, nodes[n])
			}
			nodes[n].Children = append(nodes[n].Children, elem(r))
		}
	}
	sortByLabel(out)
	if orphans != nil {
		out = append(out, orphans)
	}
	return out
}

// withNodes lists requirements, each with the nodes implementing it (or a (no node) leaf).
func (d *treeData) withNodes(reqs []index.Key) []*treeNode {
	var out []*treeNode
	for _, r := range reqs {
		n := elem(r)
		for _, impl := range d.impl[r] {
			n.Children = append(n.Children, elem(impl))
		}
		if len(n.Children) == 0 {
			n.Children = []*treeNode{group(noNode)}
		}
		out = append(out, n)
	}
	return out
}

// featureNodeReq: feature -> node -> requirement. Which components make up each feature.
func (d *treeData) featureNodeReq() []*treeNode {
	var roots []*treeNode
	for _, f := range d.features {
		n := d.feature(f)
		n.Children = d.byNode(d.reqs[f])
		roots = append(roots, n)
	}
	if len(d.loose) > 0 {
		g := group(noFeature)
		g.Children = d.byNode(d.loose)
		roots = append(roots, g)
	}
	return roots
}

// nodeFeatureReq: node -> feature -> requirement. What each component takes part in.
func (d *treeData) nodeFeatureReq() []*treeNode {
	implements := map[index.Key]map[index.Key]bool{} // node -> requirements
	for r, nodes := range d.impl {
		for _, n := range nodes {
			if implements[n] == nil {
				implements[n] = map[index.Key]bool{}
			}
			implements[n][r] = true
		}
	}
	under := func(reqs []index.Key, has map[index.Key]bool) []*treeNode {
		var out []*treeNode
		for _, r := range reqs {
			if has == nil || has[r] {
				out = append(out, elem(r))
			}
		}
		return out
	}
	var roots []*treeNode
	for _, e := range d.ix.List(index.Node) {
		n := elem(e.Key)
		has := implements[e.Key]
		for _, f := range d.features {
			if rs := under(d.reqs[f], has); len(rs) > 0 && has != nil {
				fn := d.feature(f)
				fn.Children = rs
				n.Children = append(n.Children, fn)
			}
		}
		if has != nil {
			if rs := under(d.loose, has); len(rs) > 0 {
				g := group(noFeature)
				g.Children = rs
				n.Children = append(n.Children, g)
			}
		}
		roots = append(roots, n)
	}
	// Requirements no node implements, so the view still shows every requirement.
	orphans := group(noNode)
	for _, f := range d.features {
		var rs []index.Key
		for _, r := range d.reqs[f] {
			if len(d.impl[r]) == 0 {
				rs = append(rs, r)
			}
		}
		if len(rs) > 0 {
			fn := d.feature(f)
			fn.Children = under(rs, nil)
			orphans.Children = append(orphans.Children, fn)
		}
	}
	var rs []index.Key
	for _, r := range d.loose {
		if len(d.impl[r]) == 0 {
			rs = append(rs, r)
		}
	}
	if len(rs) > 0 {
		g := group(noFeature)
		g.Children = under(rs, nil)
		orphans.Children = append(orphans.Children, g)
	}
	if len(orphans.Children) > 0 {
		roots = append(roots, orphans)
	}
	return roots
}

// featureReqNode: feature -> requirement -> node. Whether every requirement is implemented.
func (d *treeData) featureReqNode() []*treeNode {
	var roots []*treeNode
	for _, f := range d.features {
		n := d.feature(f)
		n.Children = d.withNodes(d.reqs[f])
		roots = append(roots, n)
	}
	if len(d.loose) > 0 {
		g := group(noFeature)
		g.Children = d.withNodes(d.loose)
		roots = append(roots, g)
	}
	return roots
}

// elementTrees builds the three views, with the element at current highlighted and its branches open.
func elementTrees(ix *index.Index, current string) []treeView {
	d := newTreeData(ix)
	if d.empty() {
		return nil
	}
	views := []treeView{
		{"feature-node", "Feature → node → requirement", d.featureNodeReq()},
		{"node-feature", "Node → feature → requirement", d.nodeFeatureReq()},
		{"feature-req", "Feature → requirement → node", d.featureReqNode()},
	}
	for _, v := range views {
		for _, r := range v.Roots {
			markTree(r, current)
		}
	}
	return views
}

// markTree highlights every occurrence of the current element and opens the branches leading to it.
func markTree(n *treeNode, current string) bool {
	found := false
	if n.URL != "" && n.URL == current {
		n.Current, found = true, true
	}
	for _, c := range n.Children {
		if markTree(c, current) {
			found = true
		}
	}
	n.Open = found && len(n.Children) > 0
	return found
}

func sortByLabel(ns []*treeNode) {
	for i := 1; i < len(ns); i++ {
		for j := i; j > 0 && ns[j].Label < ns[j-1].Label; j-- {
			ns[j], ns[j-1] = ns[j-1], ns[j]
		}
	}
}
