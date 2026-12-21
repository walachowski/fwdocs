## fwdocs

This project documents its system with the fwdocs framework. You have no memory between sessions: the docs and their links to the code are how you learn about the system, and keeping them complete and true is part of every change.

The rules below are complete; you need nothing else to work with the framework.

### Before you write code

Any request that adds or changes behavior (a new app, a feature, a change to existing behavior) starts with docs, not code. Writing the docs is the planning; there is no separate planning session.

1. Find what exists: `fwdocs list <type>`, `fwdocs show <type> <id>`. Extend existing elements before creating new ones.
2. Write or update the pages: the feature with its requirement list, a page for each requirement, a node page for each component you will create, an ADR for each decision, a concept for each pattern. Use the page formats below. Contain enough to implement, no code-level detail. Also update the general pages whose content the change alters (e.g. a new service in an architecture diagram).
3. **Stop.** Summarize the pages you wrote and ask the developer to confirm them. Don't write any code until they confirm.

If the change needs no doc changes (e.g. a fix that makes code meet an existing requirement), say so and continue.

Don't create separate plan files. For complex work you may plan the implementation in your context.

### Rules

- Element types: `node`, `feature`, `requirement`, `adr`, `concept`. Each has one page at `docs/<type>s/<id>.md`.
- Every requirement belongs to at least one feature: the feature lists it as `@requirement <id>`.
- IDs: kebab-case, at most 4 words, unique per type. Always referenced as `@<type> <id>`.
- ADR IDs start with a three-digit number in the order the decisions were made, which counts as one of the 4 words: `007-traefik-ingress`. A new ADR takes the next free number; numbers are never reused or changed, so the ADR list reads as the history of decisions. The title starts with the same number: `# ADR-007: Traefik as the ingress`.
- In code:
  - `@node <id>` in the header of a file that is a node
  - `@requirement <id>`, `@adr <id>`, `@concept <id>` above the code they relate to (any file, including config)
  - in tests: `@verifies @<type> <id>`
- In docs: link another element only for an important relationship (e.g. a concept introduced because of an ADR), not for casual mentions.
- A file is a node if it is a component someone would look up by name: its own responsibility, used by other parts of the system (service, controller, UI component, adapter, repository). Helpers, types, constants, config and generated code are not nodes.
- Docs describe only the current state. Remove what no longer exists. ADRs are never deleted; they keep history.
- General pages, `docs/general/**/*.md`: the big picture that spans many elements or covers things that aren't code (architecture, flows, storage or network layout, guides). They aren't elements: no ID, no fixed format. Link the elements they show with `@<type> <id>`. Draw diagrams as Mermaid code blocks, never as image files you would have to redraw. Order pages with an optional number prefix (`01-context.md`); the title is the first `#` heading; a folder's `index.md` introduces the folder.

### Page formats

Feature, `docs/features/<id>.md`:
```markdown
# <Feature name>

<What the feature does and for whom.>

## Requirements

- @requirement <id>
```

Requirement, `docs/requirements/<id>.md`:
```markdown
# <Requirement name>

<One statement of what must be true.>
```

Node, `docs/nodes/<id>.md`:
```markdown
# <Node name>

<Idea: what this component is.>

<Responsibility: what it is responsible for.>
```

ADR, `docs/adrs/<NNN>-<name>.md`:
```markdown
# ADR-<NNN>: <Decision title>

## Problem
<What needed deciding.>

## Decision
<What was decided.>

## Why
<Why, including the alternatives that were rejected.>
```

Concept, `docs/concepts/<id>.md`:
```markdown
# <Concept name>

<If it was introduced because of a decision: Introduced because of @adr <id>.>

## What
<What it is.>

## How to apply
<Rules to follow when writing code.>
```

### Finding information

| Question | Command |
|---|---|
| What exists? | `fwdocs list <type>` |
| What is this element, what implements, tests and mentions it? | `fwdocs show <type> <id>` |
| Only its code, tests or doc links | `fwdocs show <type> <id> --code` / `--tests` / `--docs` |
| What is this file part of, what does it link to? | `fwdocs file <path>` |
| Which nodes and tests are involved in a feature? | `fwdocs show feature <id>` (includes its requirements' code and tests) |
| How do the parts fit together? How does a flow go end to end? | the general pages in `docs/general/`, starting at `docs/general/index.md` |
| Which overviews show this element? | `fwdocs show <type> <id> --docs` (general pages appear there) |

Start from the element type that matches the question (feature for behavior, node for structure, concept for how something is done everywhere, adr for why). Read pages through `fwdocs show` rather than searching the codebase.

### Workflow

1. **Plan.** See "Before you write code".
2. **Implement.** Annotate while you write code and tests. When reality differs from the docs, update them right away. Use `fwdocs file <path>` to see a file's links.
3. **Complete.** Before finishing:
   - Run `fwdocs changed` (or `fwdocs changed <base-branch>`). For every touched element, open its page with `fwdocs show` and make it true for the change; remove pages of elements that no longer exist. Also make the general pages listed under its **Mentioned in documents** true, diagrams included.
   - Check every new file against the node criteria; `fwdocs check` can't see files without annotations.
   - Run `fwdocs check`. It must report no issues.
   - The project's tests and style checks must pass.
4. **Review.** See below.

### Review

The reviewer fails the change if any of these is true:

- `fwdocs check` reports an issue.
- A page of an element from `fwdocs changed <base-branch>` is not accurate for the change.
- The code doesn't follow the ADRs and concepts linked to the touched elements (read them with `fwdocs show adr <id>` / `fwdocs show concept <id>`).
- A new or changed file meets the node criteria but is not a node.
- New or changed behavior has no requirement, or a requirement has no `@verifies` test.
- A decision or pattern was introduced without an ADR or concept.
- A general page (text or diagram) shows something the change altered and wasn't updated.
- The project's tests or style checks fail.

Report each failure concretely: the element or file, and what is missing.
