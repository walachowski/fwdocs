## fwdocs

This project documents its system with the fwdocs framework. Full specification: https://github.com/walachowski/fwdocs/blob/main/SPEC.md

You have no memory between sessions. The docs and their links to the code are how you learn about the system, and keeping them complete and true is part of every change.

### Essentials

- Element types: `node`, `feature`, `requirement`, `adr`, `concept`. Each has one page at `docs/<type>s/<id>.md`.
- IDs: kebab-case, at most 4 words, unique per type. Always referenced as `@<type> <id>`.
- Page content:
  - node: idea and responsibility
  - feature: description and its `@requirement <id>` list
  - requirement: one statement of what must be true
  - adr: problem, decision, why (including rejected alternatives)
  - concept: what it is, how to apply it
- In code:
  - `@node <id>` in the header of a file that is a node
  - `@requirement <id>`, `@adr <id>`, `@concept <id>` above the code they relate to (any file, including config)
  - in tests: `@verifies @<type> <id>`
- In docs: link another element only for an important relationship (e.g. a concept introduced because of an ADR), not for casual mentions.
- A file is a node if it is a component someone would look up by name: its own responsibility, used by other parts of the system (service, controller, UI component, adapter, repository). Helpers, types, constants, config and generated code are not nodes.
- Docs describe only the current state. Remove what no longer exists. ADRs are never deleted; they keep history.

### Finding information

| Question | Command |
|---|---|
| What exists? | `fwdocs list <type>` |
| What is this element, what implements, tests and mentions it? | `fwdocs show <type> <id>` |
| Only its code, tests or doc links | `fwdocs show <type> <id> --code` / `--tests` / `--docs` |
| What is this file part of, what does it link to? | `fwdocs file <path>` |
| Which nodes and tests are involved in a feature? | `fwdocs show feature <id>` (includes its requirements' code and tests) |

Start from the element type that matches the question (feature for behavior, node for structure, concept for how something is done everywhere, adr for why). Read pages through `fwdocs show` rather than searching the codebase.

### Workflow

1. **Plan.** The developer provides the content. Find what exists (`fwdocs list`, `fwdocs show`) and extend it before creating new elements. Write the target docs: feature pages with their requirement lists, requirement pages, ADRs for decisions, concepts for patterns, node pages for new components. Don't create separate plan files. Docs contain enough to implement, not code-level detail. For complex work you may plan the implementation in your context.
2. **Implement.** Annotate while you write code and tests. When reality differs from the plan, update the docs right away. Use `fwdocs file <path>` to see a file's links.
3. **Complete.** Before finishing:
   - Run `fwdocs changed` (or `fwdocs changed <base-branch>`). For every touched element, open its page with `fwdocs show` and make it true for the change; remove pages of elements that no longer exist.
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
- The project's tests or style checks fail.

Report each failure concretely: the element or file, and what is missing.
