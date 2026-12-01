# fwdocs

CLI for the framework described in [SPEC.md](SPEC.md). It finds `@type id` references in code and docs and returns elements, their doc pages and their relationships.

## Install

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

Doc pages live at `docs/<type>s/<id>.md`. In a git repository only files git knows about are scanned (`.gitignore` is respected); otherwise all files except hidden directories and `node_modules`. Binary files and files over 4 MB are skipped.

## Commands

Types: `node`, `feature`, `requirement`, `adr`, `concept`.

### `fwdocs init`

Sets up the current directory for the framework:
- creates `docs/<type>s/` for every type (with a `.gitkeep`, so git tracks them)
- writes the agent instructions from [template/AGENTS.md](template/AGENTS.md) into `AGENTS.md`, between `<!-- fwdocs:start -->` and `<!-- fwdocs:end -->`. An existing `AGENTS.md` keeps its other content. Re-running replaces only that section, so it also updates the instructions to the installed version.
- makes `CLAUDE.md` import `AGENTS.md` (the line `@AGENTS.md`), creating the file if needed, so Claude Code reads the same instructions as other agents

The instructions cover where to find information with which command, the workflow (plan, implement, complete, review) and what makes a review fail.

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
| invalid id | the ID isn't kebab-case or has more than 4 words |

Exemptions from "doc page nothing references":
- **ADRs**: they keep history, so an ADR nothing points to any more is not a gap.
- **Features**: code annotates requirements, not features. A feature is covered by its requirements: a requirement without code or test is reported for each of them.

### `fwdocs serve [--addr=ADDR]`

A browsable docs website, default `localhost:8080`. It lists all elements, renders doc pages with their `@type id` references as links, shows relationships, and shows source files with line anchors that references link to. The index is rebuilt on every request, so the site always reflects the current code and docs. Only files the index knows about are served.
