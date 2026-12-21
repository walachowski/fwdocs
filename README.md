# fwdocs

CLI for the framework described in [SPEC.md](SPEC.md) (design) and [template/AGENTS.md](template/AGENTS.md) (rules). It finds `@type id` references in code and docs and returns elements, their doc pages and their relationships.

## Install

Needs Go 1.25 or later.

```sh
go install github.com/walachowski/fwdocs@latest
```

Or build from source:

```sh
go build -o fwdocs .
```

Run it anywhere inside a project. The project root is the nearest parent directory containing `docs/`.

## Tests

```sh
go test ./...
```

Tests run against the example project in `testdata/example`. The `changed` test creates a temporary git repository and is skipped if `git` isn't installed.

## How references are read

| Where | Written as | Meaning |
|---|---|---|
| code | `@node id` | this file is the node `id` |
| code | `@requirement id`, `@adr id`, `@concept id`, `@feature id` | production code reference |
| code | `@verifies @type id` | test reference |
| `docs/**/*.md` | `@type id` | doc reference |

Doc pages live at `docs/<type>s/<id>.md`. ADR IDs start with a three-digit number in decision order (`docs/adrs/007-traefik-ingress.md`, title `ADR-007: …`), so lists show ADRs as the history of decisions. General pages (see below) live in `docs/general/`; their references are doc references too. In a git repository only files git knows about are scanned (`.gitignore` is respected); otherwise all files except hidden directories and `node_modules`. Binary files and files over 4 MB are skipped.

## General pages

`docs/general/` holds pages that aren't about one element: architecture overviews, flows, layouts, guides. Any folder depth, plain Markdown.

| What | How |
|---|---|
| Title | the page's first `#` heading (else the file name) |
| Order | optional number prefix on files and folders: `01-context.md`, `02-network/`. Unprefixed ones come after, alphabetically. The prefix isn't shown. |
| Folder | its `index.md` introduces it: opening the folder in the website shows that page, and its heading is the folder's title (else the folder name) |
| Home | `docs/general/index.md`, if it exists, is the website's start page |
| Links | ordinary relative Markdown links, as on the git host: to other general pages (`02-network.md`), element pages (`../adrs/k3s-over-kind.md`), source files (`../../ansible/site.yml`) and images (`img/rack.png`). The website rewrites them to its own pages. |
| Diagrams | Mermaid code blocks (` ```mermaid `) |
| References | `@type id` links, as on element pages. The element's `show` lists the page under **Mentioned in documents**. |

General pages aren't elements, so `list`, `show` and `check` don't treat them as such; `check` doesn't require anything to reference them.

## Commands

Types: `node`, `feature`, `requirement`, `adr`, `concept`.

### `fwdocs init`

Sets up the current directory for the framework:
- creates `docs/<type>s/` for every type and `docs/general/` (with a `.gitkeep`, so git tracks them)
- writes the agent instructions from [template/AGENTS.md](template/AGENTS.md) into `AGENTS.md`, between `<!-- fwdocs:start -->` and `<!-- fwdocs:end -->`. An existing `AGENTS.md` keeps its other content. Re-running replaces only that section, so it also updates the instructions to the installed version.
- makes `CLAUDE.md` import `AGENTS.md` (the line `@AGENTS.md`), creating the file if needed, so Claude Code reads the same instructions as other agents

The instructions are self-contained: the rules, a page format per type, which command answers which question, the workflow, and what makes a review fail. Agents write the docs before any code and wait for the developer to confirm them.

### `fwdocs show <type> <id> [--code] [--tests] [--docs]`

The element's code definition (for nodes), its documentation page, and all its relationships.

Relationships are bidirectional, so it doesn't matter on which side a reference is written. Each row shows the **related element** and **where the link is written**, in three sections:

| Section | Links written in | Title for a node | Title for other types |
|---|---|---|---|
| production code | code | **Implements** | **Implemented by** |
| tests | `@verifies` | **Tested in** | **Tested in** |
| docs | doc pages | **Mentioned in documents** | **Mentioned in documents** |

A link `@requirement refund-window` in the file of `@node refund-service` appears in `show node refund-service` under Implements (as `@requirement refund-window`) and in `show requirement refund-window` under Implemented by (as `@node refund-service`). A link in a file that is neither a node nor a doc page (a config file, a test) shows `-` as the related element, with its path.

Links written on the element's own documentation page are not listed; they are part of the page content. For a feature, the code and tests of its requirements are included, marked `via @requirement id`. With the `--docs` filter the page content is omitted, so a feature's own requirement list doesn't appear there.

The filters return only the chosen kinds of references, without the page content. They can be combined, e.g. `--code --tests`.

### `fwdocs list <type>`

All elements of a type, found in doc pages or references, with their doc page (or `(no doc page)`) and, for nodes, their file.

### `fwdocs file <path>`

The element a file belongs to (the node it defines, the doc page it is, or none) and every reference it makes, with line numbers.

### `fwdocs changed [base]`

Elements touched by changes against `base` (default `HEAD`, i.e. uncommitted changes): tracked changes plus untracked files. References are read from both the current and the base version of each changed file, so removed annotations and deleted files count as touches. Use it to see which docs to check before finishing a change.

### `fwdocs check`

Reports gaps between code, tests and docs, for the review. Exits 1 if anything is found.

| Problem | Meaning |
|---|---|
| no doc page | an ID is referenced or defined, but `docs/<type>s/<id>.md` doesn't exist |
| doc page nothing references | a doc page exists, but nothing outside the page references the element (for a node: no file defines it) |
| node defined in several files | the same `@node id` appears in more than one file |
| file defines several nodes | one file contains more than one `@node` |
| requirement without production code | no code references the requirement |
| requirement without test | no `@verifies @requirement id` exists |
| feature without requirements | the feature page references no requirement |
| requirement in no feature | no feature page lists the requirement |
| invalid id | the ID isn't kebab-case or has more than 4 words |

Exemptions from "doc page nothing references":
- **ADRs**: they keep history, so an ADR nothing points to any more is not a gap.
- **Features**: code annotates requirements, not features. A feature is covered by its requirements: a requirement without code or test is reported for each of them.

### `fwdocs serve [--addr=ADDR]`

A docs website, default `localhost:8080`, laid out like an online documentation site. The index is rebuilt on every request, so the site always reflects the current code and docs.

| Part | Content |
|---|---|
| Sidebar (left) | the general pages as a folder tree; then a **tree of elements** derived from the links, in the order chosen with a switch (see below); then **all elements**: one collapsible list per type, and an overview page. | The current page is highlighted and its folder expanded. On narrow screens the sidebar opens from a menu button. |
| Page (middle) | a general page; an element with its doc page and relationships; or a source file with line anchors |
| On this page (right) | the page's `##` and `###` headings, linked |

The element tree is built from the links, never from folders:

| View | Levels | Answers |
|---|---|---|
| Feature → node → requirement (default) | each feature, the nodes implementing its requirements, and those requirements | which components make up a feature |
| Node → feature → requirement | each node, the features it takes part in, and its requirements there | what a component is for |
| Feature → requirement → node | each feature, its requirements, and the nodes implementing each | whether every requirement is covered |

- A feature contains the requirements its page lists. A requirement is implemented by the nodes whose files reference it; tests (`@verifies`) don't count.
- An element appears under every parent it belongs to; each occurrence links to the same page.
- Requirements implemented only by files that aren't nodes appear under **(no node)**; requirements no feature lists, under **(no feature)**. Nodes that implement no requirement appear only in the node-first view, and in the lists.
- ADRs and concepts appear only in the lists.
- The chosen view is remembered in the browser. The current element is highlighted wherever it appears, with its branches open.

Rendering:
- Markdown with GitHub extensions (tables, task lists, strikethrough, autolinks); headings get anchors.
- `@type id` references become links to the element. An element's **Mentioned in documents** shows general pages by their title, linked to the page.
- Mermaid code blocks are drawn as diagrams, light or dark following the system theme. Mermaid is bundled in the binary, so it works offline.
- Clicking a diagram opens it full screen: zoom with the wheel, a pinch or `+`/`-`, drag to pan, `Fit` (or double-click, or `0`) to see it whole, `Open in new tab` for the bare SVG, `Esc` to close.
- Code blocks get syntax colors.
- Relative links in general pages lead to the matching site page, source file or image.

URLs: `/` (start page: `docs/general/index.md`, else the element overview), `/g/<path>` general pages, `/elements` element overview, `/e/<type>/<id>` elements, `/f/<path>` source files. Only files the index knows about are served, plus images (`png`, `jpg`, `jpeg`, `gif`, `svg`, `webp`) inside `docs/general/`.
