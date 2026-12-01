# Framework Spec

A framework for documenting systems so that agents and humans find information the same way, every time. Elements are documented in `docs/`, linked to code by `@type id` annotations, and all relationships are derived from those links by the `fwdocs` CLI.

## Element types

`node`, `feature`, `requirement`, `adr`, `concept`. Each instance has its own page in the documentation.

## IDs and references

- Short unique names in kebab-case, at most 4 words (usually fewer).
- Unique per type.
- Every reference is written as `@type id`, e.g. `@requirement refund-window`.

## Docs

Markdown files at `docs/<type>s/<id>.md` (e.g. `docs/requirements/refund-window.md`). The type comes from the folder, the ID from the file name.

| Element | Page content |
|---|---|
| node | idea and responsibility |
| feature | description + list of requirements |
| requirement | a single statement of what must be true |
| adr | problem, decision, why (including rejected alternatives) |
| concept | what it is, how to apply it |

Docs reference other elements the same way as code: `@type id`.
- A feature page lists its requirements as `@requirement id` references.
- Other doc references only where they express an important relationship (e.g. a concept introduced because of an ADR: `@adr event-sourcing` on the concept page). Not for casual mentions.

## Code

- A node is one code file. Its header carries only `@node id`; the description lives in the docs.
- Annotations for requirements, ADRs and concepts are placed in the relevant part of the code (not only the file header).
- Annotations may appear in any file, node or not (e.g. config files). The CLI returns the node when the file is one, otherwise the file path.

### Node criteria

A file is a node if it is a component someone would look up by name: it has its own responsibility and other parts of the system use it (service, controller, UI component, adapter, repository, …). Files that only support one (helpers, types, constants, config, generated code) are not nodes. The reviewer raises files that meet the criteria but aren't documented as nodes.

### Tests

Tests verify nodes, requirements or features, depending on the test file. They use the same references prefixed with `@verifies`:

```
@verifies @requirement refund-window
@verifies @node payment-service
@verifies @feature checkout
```

## Relationships

All relationships are derived from `@type id` references in code and docs, and are bidirectional:
- node → its requirements, ADRs, concepts, tests
- requirement / feature → contributing nodes (and files)
- ADR / concept → implementing nodes (and files)
- element → elements referencing it from docs (e.g. ADR → concepts introduced because of it)

Node usage (node → node, e.g. one service calling another) is not expressed by links. Links say that code fulfills or follows an element, not that it uses another node. Usage is left to static analysis later.

## Tooling

`fwdocs`, a Go CLI (single binary) with text output. It returns elements, their doc pages and their relationships. Full reference: [README.md](README.md).

| Command | Purpose |
|---|---|
| `init` | sets up a project: `docs/` folders, agent instructions in `AGENTS.md`, `CLAUDE.md` importing them |
| `show <type> <id>` | doc page and all relationships, in three sections: production code (**Implements** for a node, **Implemented by** for other types), **Tested in**, **Mentioned in documents**. Links on the element's own page are part of its content and not listed again. A feature also shows the code and tests of its requirements. `--code`, `--tests`, `--docs` return only those references. |
| `list <type>` | all elements of a type |
| `file <path>` | the element a file belongs to and everything it references |
| `changed [base]` | elements touched by changes against base (default HEAD), including removed annotations and deleted files |
| `check` | gaps for the review (exit 1 if any): missing doc pages, doc pages nothing references (ADRs and features exempt), duplicate node definitions, requirements without code or test, features without requirements, invalid IDs |
| `serve` | browsable docs website, always reflecting the current code and docs |

Possible later: an MCP server, static analysis tools.

## Agent workflow

Agents receive the workflow as operating instructions in `AGENTS.md`, written by `fwdocs init` from [template/AGENTS.md](template/AGENTS.md): which command to use at each step and what makes a review fail. `CLAUDE.md` imports the same file.

1. **Plan.** The developer starts a planning session and provides the content (ticket sources may be added later as extensions). The agent plans by writing the target docs (features, requirements, ADRs, concepts, nodes). No separate plan artifacts, so the agent focuses on the docs. Docs are not too detailed, but contain enough to implement. Only when the work is complex may the agent prepare an implementation plan, kept in its context.
2. **Implement.** New things come up during development, so the docs evolve along with the code.
3. **Complete.** At the end of each implementation, all docs for the delivered piece are filled in. A unit of work is whatever an MR implements, of any size, but complete: it follows the ADRs and concepts, has docs and tests, and passes style checks.
4. **Review.** The review fails if anything is missing, including docs and tests. A reviewer agent performs it (no CI for now); humans review as well.

Old parts are removed, not kept. Docs reflect only the current state; only ADRs keep history.
