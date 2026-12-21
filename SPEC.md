# Framework Spec

A framework for documenting systems so that agents and humans find information the same way, every time. Agents keep no memory between sessions; with a standard structure they always know where and how to obtain a specific piece of information, and humans browse the same structure.

Elements are documented in `docs/`, linked to code by `@type id` annotations, and all relationships are derived from those links by the `fwdocs` CLI.

**The rules** (element types, IDs, page formats, annotations, node criteria, workflow, review conditions) are defined in one place: [template/AGENTS.md](template/AGENTS.md). `fwdocs init` writes them into a project's `AGENTS.md`, so agents read exactly these rules. This document explains why the framework is designed this way and what the tooling does.

## Design decisions

### Five element types, five angles

`node`, `feature`, `requirement`, `adr` and `concept` let you look at a system from different angles: how a feature works and which components implement it, how a concept is applied across the project, why something was chosen, and how the system is structured.

### A node is one code file, described in docs

A file's purpose can't always be described well in a code comment, so the code header carries only `@node id` and the description lives on the node's page.

### Relationships are derived from links

All relationships come from `@type id` links written in code, tests and docs, never maintained by hand in lists. Links sit in the relevant part of the code, so the CLI can find them efficiently and readers can jump from code to docs. The one relationship written in docs is feature → requirements, because a feature is a different kind of entity and listing its requirements in code isn't practical.

Links may appear in any file, not only nodes; config files can relate to decisions too. The CLI shows such links by file path.

### Relationships are bidirectional

It doesn't matter on which side a link is written: from a requirement you find its nodes, from a node its requirements. That makes every element a valid starting point.

### IDs are unique per type

Every reference names its type (`@requirement refund-window`), so the same short name can exist for different types.

### Tests use the same links, prefixed with `@verifies`

The verified element's type is visible right in the test, and tests can be told apart from production code without naming or folder conventions.

### Doc links only for important relationships

A link in a doc page means a relationship worth querying (e.g. a concept introduced because of an ADR), not a casual mention. Otherwise relationship queries fill with noise.

### Node usage is not expressed by links

Links say that code fulfills or follows an element, not that one node uses another. Manually maintained usage links would drift without anything able to verify them. Usage is left to static analysis later; because a node is one file, imports map directly to node usage.

### Docs are the plan

Planning means writing the target docs. Separate plan artifacts would make agents focus on the plan instead of the docs. Implementation plans for complex work stay in the agent's context.

In practice agents skipped docs-first even when aware of it, so they must stop after writing the docs and wait for the developer's confirmation before writing code.

### Only the current state is documented

Old parts are removed. Docs that describe removed behavior mislead. ADRs are the exception: they keep the history of decisions.

### ADRs are numbered in decision order

An ADR's ID starts with a three-digit number (`007-traefik-ingress`), given in the order decisions are made and never changed. Lists sort by ID, so every list of ADRs reads as the history of decisions, and a later ADR that replaces an earlier one is visibly later. The number is part of the ID, not only the title, because the ID is what lists, links and annotations show.

### Complete units of work, strict review

A unit of work is whatever an MR implements, of any size, but complete: it follows the ADRs and concepts, has docs and tests, and passes style checks. The review fails if anything is missing. A reviewer agent performs it (no CI for now); humans review as well.

### Organization is derived, not filed

A project collects dozens of nodes and requirements; one flat list per type stops being readable. Folders would be a second structure to maintain beside the links, and it would drift from them. The links already say how elements belong together: a feature lists its requirements, and code links requirements to the nodes that implement them. The website derives trees from those links, so the organization is always as true as the links themselves, and moving or renaming nothing is ever needed.

Three trees answer three questions, and a switch chooses between them:
- **feature → node → requirement**: which components make up each feature, and what each must do there (structure by feature);
- **node → feature → requirement**: what each component takes part in;
- **feature → requirement → node**: whether every requirement is implemented, and by what (coverage).

The trees rely on every requirement belonging to a feature, so that is a rule, and `check` reports a requirement no feature lists. Element pages stay flat in `docs/<type>s/`.

### General pages for the big picture

Element pages each describe one thing. Some knowledge spans many elements and belongs to none of them: an architecture overview, a request flow across services, a storage layout, a how-to guide. It also covers things that aren't code files and so can't be nodes (a router, a disk, an external service). These live as general pages in `docs/general/`, any folder depth.

General pages aren't elements: no ID, no page format, nothing in code points to them. Their `@type id` links are doc links like any other, so an overview leads to the elements it shows, and an element's **Mentioned in documents** lists the overviews that show it. That is how a change finds the general pages it may make untrue. Like element pages, they describe only the current state.

They are plain Markdown that reads well anywhere (an editor, the git host's file view), so no front matter. Ordering comes from an optional number prefix in the file or folder name (`01-context.md`), which also orders the git host's file list. A page's title is its first `#` heading.

### Diagrams as code

Diagrams are Mermaid code blocks in the pages. As text they live in git, show up in diffs, are reviewed with the change, and agents can keep them true; drawings in separate files drift. The git host and `fwdocs serve` both draw them. `serve` bundles Mermaid in the binary, so the docs work offline and don't change when a CDN does.

### `check` exemptions

`fwdocs check` reports doc pages nothing references, except:
- ADRs, because they keep history; an ADR nothing points to any more is not a gap.
- Features, because code links requirements, not features. A feature is covered by its requirements: each requirement without code or test is reported.

## Tooling

`fwdocs`, a Go CLI (single binary) with text output. Full reference: [README.md](README.md).

| Command | Purpose |
|---|---|
| `init` | sets up a project: `docs/` folders (including `docs/general/`), the rules in `AGENTS.md`, `CLAUDE.md` importing them |
| `show <type> <id>` | doc page and all relationships, in three sections: production code (**Implements** for a node, **Implemented by** for other types), **Tested in**, **Mentioned in documents**. Links on the element's own page are part of its content and not listed again. A feature also shows the code and tests of its requirements. `--code`, `--tests`, `--docs` return only those references. |
| `list <type>` | all elements of a type |
| `file <path>` | the element a file belongs to and everything it references |
| `changed [base]` | elements touched by changes against base (default HEAD), including removed annotations and deleted files |
| `check` | gaps for the review (exit 1 if any): missing doc pages, doc pages nothing references, duplicate node definitions, requirements without code or test, features without requirements, requirements in no feature, invalid IDs |
| `serve` | docs website in the layout of an online documentation site (sidebar with the general pages and switchable trees derived from the links, page, table of contents), with Mermaid diagrams; always reflecting the current code and docs |

Possible later: an MCP server, static analysis tools, ticket sources feeding planning, full-text search in `serve`, a `check` for broken links in general pages, a static export of the website for hosting.
