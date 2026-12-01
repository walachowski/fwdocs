// Command fwdocs returns framework elements, their docs and their relationships.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/walachowski/fwdocs/internal/index"
)

const usage = `Usage:
  fwdocs init                 set up docs/ folders, AGENTS.md and CLAUDE.md in the current directory
  fwdocs show <type> <id> [--code] [--tests] [--docs]
                              doc page and all relationships of an element;
                              filters return only those references
  fwdocs list <type>          all elements of a type
  fwdocs file <path>          the node of a file and everything it references
  fwdocs changed [base]       elements touched by changes against base (default HEAD)
  fwdocs check                gaps between code, tests and docs (exit 1 if any)
  fwdocs serve [--addr=ADDR]  browse the docs in a web browser (default localhost:8080)

Types: node, feature, requirement, adr, concept
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	pos, flags := splitArgs(args)
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, format, a...)
		return 1
	}
	if len(pos) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	allowed := map[string][]string{"show": {"code", "tests", "docs"}, "serve": {"addr"}}
	for name := range flags {
		if !contains(allowed[pos[0]], name) {
			fmt.Fprintf(stderr, "unknown flag --%s\n\n%s", name, usage)
			return 2
		}
	}
	if pos[0] == "init" && len(pos) == 1 {
		wd, err := os.Getwd()
		if err != nil {
			return fail("%v\n", err)
		}
		if err := runInit(wd, stdout); err != nil {
			return fail("%v\n", err)
		}
		return 0
	}
	root, err := findRoot()
	if err != nil {
		return fail("%v\n", err)
	}

	switch {
	case (pos[0] == "show" && len(pos) == 3) || (pos[0] == "list" && len(pos) == 2):
		t, ok := index.ParseType(pos[1])
		if !ok {
			fmt.Fprintf(stderr, "unknown type %q\n\n%s", pos[1], usage)
			return 2
		}
		ix, err := index.Build(root)
		if err != nil {
			return fail("%v\n", err)
		}
		if pos[0] == "list" {
			printList(stdout, ix.List(t))
			return 0
		}
		e, found := ix.Lookup(index.Key{Type: t, ID: pos[2]})
		if !found {
			return fail("%s not found\n", e.Key)
		}
		printElement(stdout, ix, e, kindFilter(flags))
	case pos[0] == "file" && len(pos) == 2:
		rel, err := relToRoot(root, pos[1])
		if err != nil {
			return fail("%v\n", err)
		}
		ix, err := index.Build(root)
		if err != nil {
			return fail("%v\n", err)
		}
		printFile(stdout, ix, rel)
	case pos[0] == "changed" && len(pos) <= 2:
		base := "HEAD"
		if len(pos) == 2 {
			base = pos[1]
		}
		ix, err := index.Build(root)
		if err != nil {
			return fail("%v\n", err)
		}
		files, touched, err := index.Changed(root, base)
		if err != nil {
			return fail("%v\n", err)
		}
		printChanged(stdout, ix, files, touched)
	case pos[0] == "check" && len(pos) == 1:
		ix, err := index.Build(root)
		if err != nil {
			return fail("%v\n", err)
		}
		if printIssues(stdout, ix.Check()) > 0 {
			return 1
		}
	case pos[0] == "serve" && len(pos) == 1:
		addr := flags["addr"]
		if addr == "" {
			addr = "localhost:8080"
		}
		fmt.Fprintf(stdout, "Serving docs on http://%s\n", addr)
		if err := serve(root, addr); err != nil {
			return fail("%v\n", err)
		}
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	return 0
}

// splitArgs separates --name and --name=value flags from positional arguments.
// --addr also accepts its value as the next argument.
func splitArgs(args []string) ([]string, map[string]string) {
	var pos []string
	flags := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		name, val, hasVal := strings.Cut(a[2:], "=")
		if name == "addr" && !hasVal && i+1 < len(args) {
			i++
			val = args[i]
		}
		flags[name] = val
	}
	return pos, flags
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// kindFilter returns the reference kinds requested by flags, or nil for all.
func kindFilter(flags map[string]string) map[index.Kind]bool {
	f := map[index.Kind]bool{}
	for name, kind := range map[string]index.Kind{"code": index.Code, "tests": index.Test, "docs": index.Doc} {
		if _, ok := flags[name]; ok {
			f[kind] = true
		}
	}
	if len(f) == 0 {
		return nil
	}
	return f
}

// findRoot walks up from the working directory to the first directory containing docs/.
func findRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if fi, err := os.Stat(filepath.Join(dir, "docs")); err == nil && fi.IsDir() {
			return dir, nil
		}
		if filepath.Dir(dir) == dir {
			return wd, nil
		}
	}
}

func relToRoot(root, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("%s is outside the project root %s", path, root)
	}
	return filepath.ToSlash(rel), nil
}

var sectionKinds = []index.Kind{index.Code, index.Test, index.Doc}

// sectionTitle names a relationship section from the viewed element's side:
// only nodes hold production code, so a node implements and the rest are implemented.
func sectionTitle(t index.Type, k index.Kind) string {
	switch {
	case k == index.Test:
		return "Tested in"
	case k == index.Doc:
		return "Mentioned in documents"
	case t == index.Node:
		return "Implements"
	default:
		return "Implemented by"
	}
}

func printElement(w io.Writer, ix *index.Index, e *index.Element, only map[index.Kind]bool) {
	fmt.Fprintln(w, e.Key)
	for _, d := range e.Defs {
		fmt.Fprintf(w, "Code definition:    %s\n", d.Path)
	}
	if e.Page != "" {
		fmt.Fprintf(w, "Documentation page: %s\n", e.Page)
	} else {
		fmt.Fprintf(w, "Documentation page: none (expected %s)\n", index.PagePath(e.Key))
	}
	// With a filter only the references are wanted, not the page content.
	if e.Page != "" && only == nil {
		if data, err := os.ReadFile(filepath.Join(ix.Root, filepath.FromSlash(e.Page))); err == nil {
			fmt.Fprintf(w, "\n%s\n", strings.TrimSpace(string(data)))
		}
	}

	for _, kind := range sectionKinds {
		if only != nil && !only[kind] {
			continue
		}
		section(w, sectionTitle(e.Key.Type, kind), func(tw io.Writer) int {
			n := 0
			for _, r := range e.Related {
				if r.Kind != kind {
					continue
				}
				via := ""
				if r.Via != (index.Key{}) {
					via = "\tvia " + r.Via.String()
				}
				fmt.Fprintf(tw, "  %s\t%s:%d%s\n", keyLabel(r.Other), r.Path, r.Line, via)
				n++
			}
			return n
		})
	}
}

// section prints a titled, aligned block; body returns how many rows it wrote.
func section(w io.Writer, title string, body func(io.Writer) int) {
	fmt.Fprintf(w, "\n%s:\n", title)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if body(tw) == 0 {
		fmt.Fprintln(tw, "  (none)")
	}
	tw.Flush()
}

// keyLabel names an element, or "-" for the zero key of a plain file.
func keyLabel(k index.Key) string {
	if k == (index.Key{}) {
		return "-"
	}
	return k.String()
}

func pageOrNone(ix *index.Index, k index.Key) string {
	if p, ok := ix.Pages[k]; ok {
		return p
	}
	return "(no doc page)"
}

func printList(w io.Writer, entries []index.Entry) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, e := range entries {
		page := e.Page
		if page == "" {
			page = "(no doc page)"
		}
		files := ""
		if len(e.Files) > 0 {
			files = "\t" + strings.Join(e.Files, ", ")
		}
		fmt.Fprintf(tw, "%s\t%s%s\n", e.Key.ID, page, files)
	}
	tw.Flush()
}

func printFile(w io.Writer, ix *index.Index, path string) {
	fmt.Fprintln(w, path)
	if k, ok := ix.Owner(path); ok {
		fmt.Fprintf(w, "Element: %s  %s\n", k, pageOrNone(ix, k))
	} else {
		fmt.Fprintln(w, "Element: none")
	}
	section(w, "References", func(tw io.Writer) int {
		n := 0
		for _, r := range ix.FileRefs(path) {
			if r.Kind == index.Def {
				continue
			}
			prefix := ""
			if r.Kind == index.Test {
				prefix = "@verifies "
			}
			fmt.Fprintf(tw, "  %d\t%s%s\t%s\n", r.Line, prefix, r.Target, pageOrNone(ix, r.Target))
			n++
		}
		return n
	})
}

func printChanged(w io.Writer, ix *index.Index, files []string, touched []index.Touched) {
	fmt.Fprintf(w, "Changed files: %d\n", len(files))
	section(w, "Touched elements", func(tw io.Writer) int {
		for _, t := range touched {
			fmt.Fprintf(tw, "  %s\t%s\t%s\n", t.Key, pageOrNone(ix, t.Key), strings.Join(t.Files, ", "))
		}
		return len(touched)
	})
}

func printIssues(w io.Writer, issues []index.Issue) int {
	if len(issues) == 0 {
		fmt.Fprintln(w, "No issues found.")
		return 0
	}
	for i, is := range issues {
		if i == 0 || issues[i-1].Problem != is.Problem {
			if i > 0 {
				fmt.Fprintln(w)
			}
			fmt.Fprintf(w, "%s:\n", is.Problem)
		}
		where := ""
		if len(is.Where) > 0 {
			where = "  " + strings.Join(is.Where, ", ")
		}
		fmt.Fprintf(w, "  %s%s\n", is.Subject, where)
	}
	fmt.Fprintf(w, "\n%d issues\n", len(issues))
	return len(issues)
}
