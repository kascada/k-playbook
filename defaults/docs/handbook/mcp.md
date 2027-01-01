# The MCP Server

k-playbook includes an MCP server. It gives an assistant the same information that
`k-playbook briefing` provides on the command line: which instructions, reviews and guidelines
apply -- shipped and project-owned already merged --, the own open work in the project's
collection, and the resolved paths. A catalog for checks no longer exists (task 155).

`k_playbook_briefing` is the only tool that also writes as a side effect: it synchronizes the
project's assistant linking with the catalog, just as the subcommand does -- it calls `HealLinks`
itself (since task 187; before that the healing came only with the context output). It writes
only when writing changes something, and only to symlinks created by k-playbook itself. The
response lists what happened under `links`; if the field is absent, everything was already up to
date. The partial call `k_playbook_briefing` with `part: "environment"` writes nothing.

The server offers the review and todo tools,
`k_playbook_doc_read` for references, the `doc` tools for numbered documents in the
project's Kephalaion collection -- creating, listing and moving them, changing them without
their content passing through the session, and searching them --, `k_playbook_briefing` for
the start of a session,
`k_playbook_health` for the errors and warnings about the project's environment,
`k_playbook_github_test` for the test of the personal GitHub accesses against GitHub,
`k_playbook_gui_status` for the state and the address
of the project's interface, `k_playbook_notify` for a desktop notification on the
machine the server runs on, `k_playbook_lock` for the working-tree lock of `/k-task-run`, and
`k_playbook_maintain` for the maintenance run without AI that `/k-maintenance` starts with.
Every tool requires `projectDir`, because a stdio server must not assume that its process
working directory is the target project. There is no fallback to that directory.

`projectDir` is required by contract but optional in the input schema, and its description
starts with `Pflicht.`. The reason is the answer a caller gets: a field marked required in the
schema is rejected by the SDK's schema validation before the tool runs, with a bare text
(`validating "arguments": validating root: required: missing properties: ["projectDir"]`) --
no envelope, no code, nothing that says the call did nothing. That is how a write call once
got lost. The tools therefore check the parameter themselves: missing, empty, or only
whitespace yields the family's envelope with `ok: false`, code `invalid_input`, and the same
message in all families -- `projectDir fehlt — nichts ausgeführt. Wiederhole den Aufruf
mit projectDir, dem Projektverzeichnis mit K-PLAYBOOK.yaml (absoluter Pfad).` A `projectDir`
that is given but leads to no project stays `project_not_found`. The price: clients that check
required fields before calling (Claude Code) no longer do so for `projectDir`. Other schema
violations -- another required field missing, a wrong type, also together with a missing
`projectDir` -- are still rejected by the SDK with its bare text.

The internal view -- protocol versions, the stdout rule, session termination -- is in
[`../installer/docs/architecture.md`](../../../installer/docs/architecture.md#der-mcp-server).

## Registering

The interface provides the **k-playbook MCP** block for this. Clicking *Set up* registers
the server in both files:

| Assistant | File | Entry |
|---|---|---|
| Claude Code | `.mcp.json` in the project root | `mcpServers` -> `k-playbook` |
| OpenCode | `opencode.json`, or `opencode.jsonc` if only that one exists | `mcp` -> `k-playbook` |

In a project with a GitHub service, *Set up* also writes the client permissions for
"GitHub über run" into `.claude/settings.local.json` and `.opencode/opencode.jsonc`, and without
a service it removes them; `k-playbook upgrade` and the start care do the same
(`github-access.md`, "Client permissions").

*Set up* always registers the same command, in two spellings -- one per schema -- as the
absolute path of the installed `k-playbook`, resolved when writing:

```json
{
  "mcpServers": {
    "k-playbook": {
      "command": "/home/wer/.local/bin/k-playbook",
      "args": ["mcp"]
    }
  }
}
```

```json
{
  "mcp": {
    "k-playbook": {
      "type": "local",
      "command": ["/home/wer/.local/bin/k-playbook", "mcp"],
      "enabled": true
    }
  }
}
```

For OpenCode, `command` is an **array** of command and arguments, not two fields.

Both files belong to the project and can contain third-party entries; the OpenCode
configuration also contains entirely different settings. Therefore, exactly the
`k-playbook` key is touched, while everything else remains unchanged -- **including
comments and trailing commas**. Files are read in JWCC format (JSON with commas and
comments), and an existing file is not rewritten from its content; only that one key is
patched. Third-party entries, their order, and comments remain unchanged.

One side effect remains visible: after patching, the file is **reindented** once using tabs.
For a committed configuration with space indentation, this creates a diff across the whole
file. This happens once, during the first setup -- once the entry is correct, nothing is
written at all.

**Two extensions, one file.** OpenCode reads `opencode.json` and `opencode.jsonc` and deeply
merges both when they exist side by side. Therefore, setup never creates a second file:
`opencode.jsonc` is the target when it exists and `opencode.json` is absent -- otherwise,
the target is `opencode.json`. If both really exist, only `opencode.json` is maintained, and
the interface reports "two configurations" instead of "registered": what wins during the
merge cannot be seen from outside, and one of the two must be resolved.

If the OpenCode configuration is created **new**, the schema reference
`"$schema": "https://opencode.ai/config.json"` is written with it. Otherwise, OpenCode adds
it itself at the next start and rewrites the file for that purpose; with the entry, the file
remains as setup left it. It is **not** added to an already existing file -- that file belongs
to the project.

The `k-playbook` key belongs to k-playbook. If it contains a third-party command, that is not
a conflict but an incorrect state: the interface reports "points elsewhere" and overwrites
it during setup. What counts as a correct state is not a single value but a set of forms --
see [Why the Entry Is an Absolute Path](#why-the-entry-is-an-absolute-path). Only a file that
cannot be read even as JWCC -- a missing bracket, a fragment -- is reported and **not**
touched. Comments alone are not such a case.

The registration *Set up* writes is an absolute path and is therefore tied to an environment;
it cannot be committed as-is. To share it, enter the [portable form](#the-portable-form-the-bare-command-name)
manually -- the bare command name. What is there is not touched by automatic correction as
long as it belongs to the set of accepted forms. k-playbook never writes the bare name
itself.

## Approval and Restart

Written is not the same as available. The assistant reads its configuration at startup, so it
must be restarted once after setup.

Claude Code additionally requires **approval**: project-specific servers from a `.mcp.json`
apply only after explicit consent in an interactive session. The question appears once at the
next startup. Since v2.1.196, Workspace Trust is also required; a freshly cloned project
cannot approve its own servers.

## Why the Entry Is an Absolute Path

The value *Set up* registers is the **absolute path of the installed binary resolved when
writing**, typically `~/.local/bin/k-playbook`, expanded. It is not the bare command name
([below](#the-portable-form-the-bare-command-name)).

The reason is the case in which the entry is needed. A client started from the Dock or Finder
-- Cursor, VS Code, Claude Desktop -- does **not** inherit the PATH of a login shell;
`~/.local/bin` is typically absent. A bare `k-playbook` would be unavailable precisely in
those environments, while the same entry works from a terminal. An absolute path depends on
no inherited environment.

### A Set of Accepted Forms, Not a Target Value

Each write puts exactly one form into a file: the absolute path. **Validation** checks
against a set:

| Form | Counts as |
|---|---|
| any absolute path whose filename is `k-playbook` | current |
| the same path from another `$HOME` | current |
| the bare command name `k-playbook` -- the portable form | current |
| anything else, including `./k-playbook` | incorrect state, reported |

Comparing for equality with a single target value would declare every other valid spelling
incorrect and rewrite it on every run. Two cases make this concrete: a committed
registration cannot contain an absolute home path, and the host and Dev Container have
different HOMEs.

An entry that does not fit the set is reported and overwritten only when *Set up* is clicked
explicitly; nothing overwrites it automatically.

### The Portable Form: the Bare Command Name

An absolute path contains a `$HOME` and is therefore tied to an environment. Anyone who
wants to **commit** their registration cannot use it: the same file applies on the host and
in the Dev Container, whose HOMEs differ. The bare name is provided for this purpose:

```json
{
  "mcpServers": {
    "k-playbook": {
      "command": "k-playbook",
      "args": ["mcp"]
    }
  }
}
```

It is the only spelling that names no environment at all. Each environment resolves it via
its own PATH to its own binary -- exactly what bootstrap ensures: `~/.local/bin` **must** be
in PATH, or `bin/install` aborts. For the same reason, host and container do not play
ping-pong with this file: neither finds anything in it to correct.

*Set up* never writes it, and neither does adding a missing entry or creating a missing file
-- all of them write the resolved absolute path. The portable form is entered manually in the
file and then remains there. Exactly the name is accepted -- `./k-playbook` and every path ending in the name are
not.

### Three Explicit Boundaries

**The portable form does not cover the Dock/Finder case.** That is the cost, and it is stated
here rather than concealed: a client started from the Dock or Finder -- Cursor, VS Code,
Claude Desktop -- does not inherit the login-shell PATH. It finds nothing under a bare name,
and the server remains unavailable. This exact case is why *Set up* writes the absolute path.

Anyone sharing a committed registration shares a form that works from the terminal and in a
Dev Container, but not from the Dock. *Set up* does not help here: the bare name belongs to
the accepted forms, so *Set up* leaves it in place. The only exception is an OpenCode
configuration without the memory block (`instructions` with `AGENTS.md`; `references.docs` is
no longer written since task 101, the entry of the project documentation comes from the briefing):
there *Set up* rewrites the entry and writes the absolute path with it. The way out is to
**enter the absolute path manually** in that environment. It is an accepted form as well, so
neither automatic correction nor *Set up* replaces it -- in a repository that tracks the
file, that is a local diff that must not be committed.

The `/mcp` self-test also does not cover the portable form: it starts what *Set up* would
write -- the resolved absolute path -- rather than what is in the file. It therefore answers
"does the installed binary respond?", not "does the client find the entry?".


**An absolute path from a foreign `$HOME` counts as current.** This is a decision, not an
oversight: otherwise, host and Dev Container would mutually declare the shared file obsolete
and rewrite it on every switch. The cost: if host and container share the same repository but
have separate HOMEs, MCP remains unavailable in the other environment without automatic
correction intervening. Then only the `/mcp` self-test reports a problem. *Set up* does not
replace a foreign absolute path either; anyone working in this situation enters the portable
form manually.

The same applies to a file that host and Dev Container **share without git tracking it** --
through a bind mount, for example. Adding a missing entry then writes the absolute path of the
environment it runs in, and the other environment stays without MCP, because the foreign
path counts as current. This boundary is named, not solved.

**The server finds the project through its working directory.** The registered path says
which binary starts -- not which project is intended. At runtime, the server resolves this by
searching upward for `.k-playbook/K-PLAYBOOK.yaml`, beginning in its working directory. That is the
assistant's working directory. Anyone opening the assistant in a subdirectory -- for example
in the code repository, which may lie in a subdirectory of the project root according to
[`installation.md`](./installation.md#1-create-configuration) -- gets a server that does
not find their project. The interface states the condition in the block and clearly points it
out if it itself was not started in the project root.

## Missing Entries Are Added Automatically

A missing registration is added without manual work in two places:

- by **`k-playbook upgrade`**, in its project step, on every run -- and so by `/k-upgrade`,
  whose hull runs that call.
- at **every start** of `k-playbook`. This is the fallback path for everything that bypasses
  the first, such as a program installed by hand.

Clicking *Set up* is not required for this; it remains the explicit write path alongside it.

This path is **narrow and idempotent**. An existing entry is never touched: neither an
accepted form nor one in an incorrect state (`stale`) -- it may come from a foreign `$HOME`
and be valid there. Nothing is deleted.

The two automatic paths go equally far. Each **adds a missing entry and creates a missing
file -- but only when the target file is not tracked by git.** That is the condition that keeps the working tree of a checkout clean,
and it is measured, not guessed,
in the project root: `.k-playbook/K-PLAYBOOK.yaml` unreadable counts as tracked (the question is
unanswered, so nothing is written); `project.vcs` other than `git` means nothing is
tracked; if `git rev-parse --show-toplevel` fails, nothing is tracked only when git
explicitly reports "not a git repository (or any of the parent directories)" or "(or any
parent up to mount point …)" **and** no `.git` entry exists in the project root or above
it, along the given path and along the resolved one; any other failure -- "dubious
ownership" in a repository owned by someone else, an orphaned `.git` file, a `.git`
directory without `HEAD`, a timeout or a git that could not run -- counts as tracked. The
call runs with `LC_ALL=C` so the wording stays comparable. After a successful `rev-parse`,
`git ls-files --error-unmatch` decides -- exit 0 tracked, exit 1 not tracked, anything
else counts as tracked. Neither path adds or creates anything when the path to
the target file **goes through a symlink** -- the file itself (even a dangling link) or
a directory on the way. Writing would land in the link target while the measurement saw
the link, and a link is a deliberate setup of the project, so it is skipped rather than
resolved. Only the components below the project root count; a project that lives under a
symlinked path is not affected. In both cases -- symlink and a repository git refuses to
trust -- only *Set up* writes. Hard links are not
detected and remain a known gap. A
missing file is additionally created only if the assistant has left a **trace of its own**
in the project: an entry in `.claude/` or `.opencode/` that is not one of the symlink
targets k-playbook manages itself -- for example `.claude/settings.json` or a file of its
own under `.opencode/`. The directories alone are no trace; k-playbook creates them in
every project. Without that condition every start and every upgrade would create two files
nobody needs.

**Adding** a missing entry and **creating** a missing file write what *Set up* writes: the
absolute path. The start message says so -- the
file carries a machine-specific path and should stay unversioned. Whether the project
commits it anyway is the project's decision; from then on the file is tracked and the
automatic path adds nothing to it any more.

The prerequisite remains the one-time bootstrap per host or Dev Container --
`curl -fsSL https://raw.githubusercontent.com/kascada/k-playbook/main/bin/install | bash`:
both automatic paths run in the installed binary. Without an installed `k-playbook`, no path can be registered --
then nothing is written and the interface says so.

## Tools

| Tool | Purpose |
|---|---|
| `k_playbook_review_status` | **temporarily unavailable**, answers `reviews_paused` ([below](#review-tools-are-paused)); otherwise: read the selection basis for new runs or the status of an existing run |
| `k_playbook_review_create` | **temporarily unavailable**, answers `reviews_paused`; otherwise: create a review run or return validated `run.json` in a dry run |
| `k_playbook_review_scan` | **temporarily unavailable**, answers `reviews_paused`; otherwise: execute a run's tool entries through `review.Execute` |
| `k_playbook_review_merge` | **temporarily unavailable**, answers `reviews_paused`; otherwise: consolidate a run through `merge.Run` into `review-input.json` and `review-input.md` |
| `k_playbook_review_write_ai_entry` | **temporarily unavailable**, answers `reviews_paused`; otherwise: write the status and result of an AI review entry |
| `k_playbook_review_workdir` | determine the working directory of a single review (`/k-review`, task 197), not paused: `recipe` names the recipe key; without `dir` it creates a new directory directly under `/tmp` (`$TMPDIR` is ignored) through `os.MkdirTemp`, with project, recipe, timestamp and a random part in the name and mode `0700`; with an absolute `dir` it takes that path, creates it with `0700` if missing, refuses a symlink or a file and warns (`warnings`) when it lies inside the project or is open to others; answer `dir`, `created`, `default`, `insideProject`; like `k-playbook review workdir` ([below](#single-review-tools)) |
| `k_playbook_review_merge_dir` | check and merge the finding lists `<entry>.sarif` of a working directory (absolute `dir`), not paused: each is checked against the recipe with that key (tool name, `audit.ruleIds`, findings outside `audit.scope.paths` dropped and counted), then `review-input.json` and `review-input.md` are written beside them with mode `0600` -- dedupe, stable group IDs and severity as in a run, no known decisions (`warnings` says so); `check: true` only checks and writes nothing; an invalid list is `sarif_invalid` with every file and reason, nothing written; like `k-playbook review merge` ([below](#single-review-tools)) |
| `k_playbook_todo_list` | list id/title/summary by default; `ids` reads selected todos in full, `full` reads a full list; `includeDone` adds completed ones, `search` filters all three content fields |
| `k_playbook_todo_add` | add a todo with required title, optional summary/text and assign the next id |
| `k_playbook_todo_update` | change title, summary or text, tick a todo off, reopen it, or set, change or remove its origin (`origin`; `""` removes it) |
| `k_playbook_todo_delete` | remove a todo permanently |
| `k_playbook_feedback_create` | send a report -- a bug or wish someone else is to handle -- to the collection of the project that is to handle it (task 198, since task 222 through the post): from `ziel` (required, `<hub>:<collection>`, no default), `title`, `art`, `dringlichkeit`, `body`, `sitzung`, `modell` and optionally `client`; to the own collection it takes the next number under `feedback/` and creates the document with the finished head in one write (`zugestellt: true`), to another collection it waits as `queue/post/<id>.md` in the own outbox (`zugestellt: false`); `von` is always `ki`, `client` falls back to the `clientInfo` of the initialization, `user` and `account` come from the node, `version` is the program's own, `status` starts at `offen`; answer: `ref`, `id`, `zugestellt`, `number`, `name`, `revision`, `feedback` ([below](#feedback-contract)) |
| `k_playbook_feedback_list` | list the reports of the own collection by number with head, text and `revision` (`items`); without `includeDone` only those under `feedback/`; `art` and `status` filter; with `allCollections` also, per other collection of every hub the account of that hub may read (not the own one, not the public `<hub>:k-playbook`), the number of open reports (`collections`: `address`, `open`, `error`) |
| `k_playbook_feedback_update` | set the `status` of a report of the own collection, chosen by `ref` or `number`: `erledigt` and `abgelehnt` move it to `feedback/done/`, `offen` and `angenommen` bring it back; the same status writes nothing (`changed: false`); checks the rights first (`read` and `supersede` for someone else's report, `read` and `write` for one's own, [below](#post-contract)), a missing one is `forbidden`; optional `since_revision`, a different revision is `foreign_change`; answer: `feedback` (new `ref` and `revision`), `from`, `changed` |
| `k_playbook_post_send` | send a message to a person (`sorte: nachricht`, `an` = user) or a report to a project (`sorte: feedback`, with `art` and `dringlichkeit`) (task 222): to the own collection (`ziel` empty or the own address) directly into `user/<an>/inbox/` or `feedback/` with the next number of the target (`zugestellt: true`), a message to another user after checking the rights; otherwise as `queue/post/<id>.md` into the own outbox until the deliverer collects it (`zugestellt: false`); the tool sets envelope and origin; answer: `ref`, `id`, `zugestellt`, `number`, `name`, `revision`, `post` ([below](#post-contract)) |
| `k_playbook_post_list` | list the own inbox `user/<user>/inbox/` without text, new messages first, by number (`items`, `unread`); `includeDone` adds those filed under `inbox/done/`; with `ausgang` instead the sendings waiting in the own outbox `queue/post/` |
| `k_playbook_post_read` | read one message with text (`post.body`): in the own inbox by `number` or `ref`, in the outbox by `ref`; a reference into someone else's inbox is `foreign_user` |
| `k_playbook_post_done` | file a message of the own inbox under `inbox/done/` by `number` or `ref`; checks the rights first; optional `since_revision`; answer: `post`, `from`, `changed` |
| `k_playbook_post_delete` | delete a message of the own inbox, or withdraw a waiting sending from the outbox by its `ref`; checks the rights first; optional `since_revision`; answer: `post`, `from`, `deleted` |
| `k_playbook_doc_read` | read what lies behind a reference (`ref`) in the prefix scheme: `project:/…` a file of the project, `keph:/…` a document of the project's collection through the node (`~` for the own user), `k-playbook:/…` local and shipped already resolved against each other -- `/instructions/…`, `/reviews/…`, `/guidelines/…` (shipped only) and `/commands/…` (a separate command text, if the assistant's command file explicitly points to it; some command files contain the complete instructions); a reference ending in `/` assembles the directory into one text, today only `k-playbook:/instructions/always/`; include lines are inserted unless `includes: false`; `lines` (`from-to`) or `section` (a heading line) return only part of a single file; the answer carries `totalLines` and, for `keph:`, `revision` |
| `k_playbook_doc_create` | create an empty numbered document of a kind (`tasks`, `workbench`, `findings`, `docs`, `einordnung`) in the project's Kephalaion collection; returns its `keph:` reference with the real user name |
| `k_playbook_task_create` | create a task in one step (task 178): from `title`, `name` (short name) and `body` (Markdown without frontmatter and without the H1) it takes the next number like `doc_create`, builds the document (frontmatter with `title` in double quotes, `# Task <NNN> — <Title>`, body), checks the structure, and creates it with the finished content in one write -- no empty intermediate document; `dryRun` returns the rendered text with `<NNN>` instead of the number and creates nothing, `noIntent` lifts the duty to have an `## Intent`, `rigor: light` writes `rigor: light` as the second frontmatter line after `title` (the lean flow of `/k-task-create`, `/k-task-refine` and `/k-task-run` for this task, task 210); answer: `ref`, `number`, `name`, `revision`, `warnings` (`rendered` with `dryRun`) |
| `k_playbook_doc_list` | list the numbered documents of a kind from the node's replica: by default the own ones, `user: "*"` all, `done` adds the completed ones; `number`, `name`, `limit`, `after` and `compact` filter and page the answer (task 181); an item whose frontmatter the node could not read, or whose title looks cut off at ` #`, carries `problem` (task 136) |
| `k_playbook_doc_done` | move an own document into `done/` of its location; the answer carries the `revision` after the move |
| `k_playbook_doc_reopen` | move an own document from `done/` back into its location; the answer carries the `revision` after the move |
| `k_playbook_doc_append` | append `content` to a document of the kinds `tasks`, `workbench`, `findings`, `docs`, `einordnung`, or of the hand-written documentation under `docs/manual/`, without its content passing through the session; optional precondition `since_revision` |
| `k_playbook_doc_replace` | replace a text `old` that occurs exactly once by `new`, in a document of those kinds or under `docs/manual/`; optional `since_revision` |
| `k_playbook_doc_set_field` | set (`value`) or remove (`unset`) one frontmatter field of a document of those kinds (not `docs/manual/`); other fields and the body stay byte for byte; optional `since_revision` |
| `k_playbook_doc_grep` | find lines by a pattern (RE2) in one file (`ref`) or in all documents of a kind (`kind`, `user`, `done`); `count_only` returns per document only the count and the revision |
| `k_playbook_docs_checkout` | fetch `keph:/docs/generated/<erzeuger>/` (all `.md` except `README.md`) into the working directory `.k-playbook/work/docs/<erzeuger>/` and write the checkout record beside it, including the source state (branch, commit, checksums of changed files); reports an existing working directory instead of overwriting it, with `existing.stand` comparing the source state, `discard` fetches anew. `erzeuger` is one of the producer table, today `code` (`/k-docs-code`, skill `ks-overlay-repo-analyse`) and `libs` (`/k-docs-tools`, task 120); the input schema lists them as `enum` |
| `k_playbook_docs_publish` | publish that working directory: create, write and delete against the revisions of the checkout, report `conflict` instead of overwriting, enforce frontmatter and unchanged `hints` (`allow_hints`), write the directory's `README.md` from its template `k-playbook:/docs/generated/<erzeuger>/README.md`, clean up only when nothing is open -- then also `.k-playbook/work/docs/` and `.k-playbook/work/` if they are left empty; `stand` compares the source state with the checkout; `check: true` writes nothing and reports the plan, all rejections, changed `hints` and foreseeable conflicts (task 195) |
| `k_playbook_docs_readme` | write the `README.md` of the directories under `keph:/docs/` from their templates `k-playbook:/docs/<pfad>/README.md` -- each one that is missing or differs (create, otherwise write with its revision); without `pfad` all templates, with `pfad` one; `check: true` writes nothing and reports `missing`, `differs` or `unchanged`; like `k-playbook docs readme` (task 137) |
| `k_playbook_docs_exclude_add` | add `patterns` to the block `docs.exclude` of `K-PLAYBOOK.yaml` -- the permanent exclusions of the docs producers' code scan, read back as `environment.docs.exclude` (the partial call of the briefing); creates the block if missing, leaves everything outside it unchanged, rejects absolute patterns, those leaving `project.repo_root`, those with a line break or other control character and `project:/<path>` patterns under no root from `docs.include` with a reason, skips duplicates, and leaves the file untouched when nothing is new; inserts only the new lines, every other line stays; a form it cannot extend safely, such as the flow form, is `unsupported` and nothing is written; like `k-playbook docs exclude add` |
| `k_playbook_docs_include_add` | add `paths` to the list `docs.include` of `K-PLAYBOOK.yaml` -- extra roots of the docs producers' code scan, relative to `project.dir`, also outside `project.repo_root`, read back as `environment.docs.include` (task 211); checked and inserted like `k_playbook_docs_exclude_add`, rejected paths under `rejected` with a reason, valid paths that do not exist written and named under `missing`; like `k-playbook docs include add` |
| `k_playbook_docs_scope` | compute the scope of the docs producers that scan the code (`/k-docs-code`, `/k-docs-tools`) by rules that stand only in the program, not in the command texts (tasks 179 and 180; `k-playbook:/commands/_docs/scope.md` calls it), locally and without Kephalaion: `scanRoot` (`project.repoRoot`), `stand` (branch, commit, whether `git status --porcelain` is empty), the effective exclusions by origin under `exclude`, the roots from `docs.include` under `include`, the script locations under `candidates` (task 211) and, with `pfad` (exactly one extra path, `EXTRA_PATH`), `extra`; `check` (also in the form `project:/<path>`) reports per path whether it exists (`exists`, with a corrected `suggest` when the repository directory is prefixed twice) and whether it is excluded and why; like `k-playbook docs scope` |
| `k_playbook_docs_orders` | read the open documentation orders of a producer (`erzeuger`: `code` or `tools`) from `keph:/queue/docs/` and rate them (task 179): per order raw or split, waiting (with the remaining minutes) or ready; for `code` also the run (`full`, `partial`, `resume`, `none`), the merged raw orders (`rawOrders`), the open split orders (`splitOrders`), the waiting ones (`waiting`) and `nothingToDo`; an order without a valid path carries `incomplete` (task 193); like `k-playbook docs orders` |
| `k_playbook_docs_order_add` | queue a raw documentation order or extend the open one of the same session (task 179): answer `created`, `extended`, `covered` or `skipped` with a reason (`no_generated_docs`, `kephalaion_unavailable`), plus `corrected` and `missing` for corrected and nonexistent paths (task 193); like `k-playbook docs order add` |
| `k_playbook_docs_orders_split` | write the split orders of `/k-docs-code` from the lines the user confirmed and close what they absorbed (task 179): per document `created`, `extended`, `skipped` or `failed`, then the raw orders to `done/`; like `k-playbook docs orders split --json` |
| `k_playbook_briefing` | the briefing at session start: date, project and Kephalaion binding in sections of their own (`now`, `project`, `kephalaion`), the text of the always-instructions (`documents.always.content`), which instructions, reviews and guidelines apply (references with title, description and origin), what is pending in the project's collection (own open tasks and workbench topics, at most 10 each with `work.total` for the number of all, each with `problem` when its frontmatter is unreadable or its title looks cut off at ` #`, the number of open findings), the services of the personal GitHub access file for this repository (`github.projectServices`), and the environment check under `health` (the same report as `k_playbook_health`); heals the assistant links as a side effect (`links`); like `k-playbook briefing --json`. With `part: "environment"` it returns only the environment facts single commands need (`gh`, `github`, `baseTools`, `versionSources`, `docs`, `remediation`) under `environment`, like `k-playbook briefing --part environment --json` |
| `k_playbook_health` | check the project's environment and report every error and warning at once under `health` -- `ok` (no entry of level `error`) and `problems`, each `level`, `area` (`kephalaion`, `baseTools`, `versionSources`, `github`, `models`, `share`, `anchor`), `message`, `hint`; repairs nothing and writes nothing -- a missing access file is no entry and stays missing (`k-playbook github init` creates it); never names a token or a value from a file (service and key names may appear, values never); like `k-playbook health --json` |
| `k_playbook_models` | read the personal model assignment, including when missing or invalid; returns the report of `k-playbook models show --json` under `models` (see Models Contract) |
| `k_playbook_github_test` | ask GitHub whether the accesses of the personal access file `~/.config/k-playbook/github.yaml` work, for one `service` or all: the object of `k-playbook github test --json` under `test` -- without a file `ok: true` with `test.present: false` and a hint to `k-playbook github init`, nothing tested or created; per access `result` (`ok`, `failed`, `skipped`), `identity`, `read`, `write`, `expires`, `warning`, `message`, per service `selected` (the choice of `github run`) and `selectedOk`; the only tool that uses the network, several requests per access, ten seconds each, only on this call; never a token in the answer |
| `k_playbook_gui_status` | report the state and the address of the project's interface without changing anything, like `k-playbook gui status` |
| `k_playbook_findings_check` | the preflight of the finding queue before `/k-befunde-einordnen`: sync the replica, check the rights `read`, `write`, `supersede`, every entry under `queue/findings/` and every finding; under `check` the result `ready`, `problems`, `sync`, `rights`, `total`, `byUser`, `skipped`, `findings`; like `k-playbook findings check --json` ([below](#findings-preflight)) |
| `k_playbook_notify` | show the user a desktop notification (`title`, `body`, optional `sound`) on the machine the server runs on; `no_channel` when that machine has no way to the user, like `k-playbook notify` |
| `k_playbook_refine_lease` | per-target refine reservation: `action` `acquire`, `wait`, `check`, `release` or `status`, `targets` (task references), `token`, `seconds`, `session`, `purpose`, `projectDir`; all targets taken atomically, subtasks canonicalized to their parent; shares holder and token semantics with the working-tree lock and excludes runs on the same targets; like `k-playbook refine-lease` ([below](#refine-leases)) |
| `k_playbook_lock` | the lock of the project's working tree held by `/k-task-run`: `targets` supplies the run's task references on acquisition and waiting; a live refine lease returns `busy` with `reason: refine_running`, `target` and `holder`; `action` `acquire`, `wait`, `check`, `release` or `status`; a token on taking, the holder when busy, `held` or `lost` with a reason on `check`; like `k-playbook lock` ([below](#working-tree-lock)) (task 171) |
| `k_playbook_maintain` | the maintenance run of the project without AI, the same function as `k-playbook maintain` (task 207): without `only` the daily program from `maintenance.daily`, `only` picks steps (an empty list is `invalid_input`, an unknown step `invalid_selection`), `dryRun` and `commit` as `--dry-run` and `--commit`; answer `selection`, `steps` (each `step`, `status`, `reason`, `notes`), `failed` and `log` with the progress and the export's output ([below](#maintenance-run)) |

There is deliberately no `k_playbook_review_next_steps` tool yet. The orchestrating command
reads the status and makes its own decision from it.

### Review Tools Are Paused

The storage of review results is being rebuilt, and until it stands every path of an audit
run is locked (task 147). The five tools `k_playbook_review_status`, `k_playbook_review_create`,
`k_playbook_review_scan`, `k_playbook_review_merge` and `k_playbook_review_write_ai_entry`
stay in the tool list with their names and schemas, but each call is answered with the error
code `reviews_paused` and one sentence giving the reason, marked as a tool error:

```json
{
  "ok": false,
  "tool": "k_playbook_review_create",
  "project": { "inputDir": "/provided/path" },
  "error": {
    "code": "reviews_paused",
    "message": "Reviews sind vorübergehend nicht verfügbar: …",
    "details": { "tool": "k_playbook_review_create" }
  },
  "warnings": []
}
```

The answer comes before any check of the input and before the project is resolved: nothing
is read, moved, created or written, no run and no result. That holds for a dry run, for a
`projectDir` that leads to no project, and for a missing one as well — the five tools do not
answer `invalid_input` or `project_not_found` while they are paused. Their description in
the tool list starts with “Vorübergehend nicht verfügbar”. The lock names no date; it holds
until the new storage stands. The subcommands `k-playbook scan` and `k-playbook merge` are
locked the same way and end with the same sentence and exit code 1. The interface lists no
runs either: `GET /api/reviews` answers with the same sentence, and the **Reviews** page
shows it.

`<ergebnisort>` stands for the location of audit results. It is not decided yet; audit runs
are paused until then.

Not locked are the two tools of a single review, `k_playbook_review_workdir` and
`k_playbook_review_merge_dir` (task 197): they create no run, read none and need no results
location ([Single Review Tools](#single-review-tools)).

The sections below describe the contract of the five tools as it applies again once the
lock is lifted.

### Single Review Tools

`/k-review` collects a finding list into a working directory and summarizes it there; both
tools answer in the envelope below (`tool`, `project` with `inputDir` and `root`, `data`,
`warnings`). Neither depends on `review.Paused`.

- `k_playbook_review_workdir` — input `projectDir`, `recipe`, optional absolute `dir`. `data`
  is `{dir, created, default, insideProject, warnings}`; the warnings are also in the envelope.
  Errors: `invalid_input` (no `recipe`, relative `dir`), `project_not_found`, `workdir_failed`
  (the directory could not be created, a symlink, a file).
- `k_playbook_review_merge_dir` — input `projectDir`, absolute `dir`, optional `check`. `data`
  is `{dir, checkOnly, sources: [{entry, sarif, findings, droppedFindings, droppedPaths, note}],
  outputs: {reviewInputJSON, reviewInputMarkdown}, findings, groups, warnings}`; with `check`
  there are no `outputs` and no `groups`. Errors: `invalid_input` (relative or missing `dir`),
  `project_not_found`, `sarif_invalid` (`details.problems` with `sarif` and `reason` per file),
  `sarif_missing` (no `<entry>.sarif` in the directory), `read_failed`, `merge_failed`. On any
  error nothing is written.

The schema of `review-input.json` is in `k-playbook:/commands/_review-run/review-input-contract.md`;
the merge itself in [`review-runs.md`](./review-runs.md#merging-a-single-review-without-a-run).

### Review Response Contract

All review tools return the same envelope. Success:

```json
{
  "ok": true,
  "tool": "k_playbook_review_status",
  "project": {
    "inputDir": "/provided/path",
    "root": "/project",
    "languages": ["go"]
  },
  "data": {},
  "warnings": []
}
```

Domain error:

```json
{
  "ok": false,
  "tool": "k_playbook_review_status",
  "project": { "inputDir": "/provided/path" },
  "error": {
    "code": "project_not_found",
    "message": "No k-playbook project found.",
    "details": {}
  },
  "warnings": []
}
```

Domain errors remain tool results with `ok: false`; the MCP server remains available for the
next call. MCP protocol errors are reserved for malformed JSON-RPC/MCP messages. Error codes
are stable and in `snake_case`, including `invalid_input`, `project_not_found`, `run_not_found`, `run_exists`,
`invalid_mode`, `invalid_selection`, `selection_unknown`, `selection_unavailable`,
`entry_not_found`, `entry_kind_invalid`, `entry_state_invalid`, `result_required`,
`result_path_invalid`, `read_failed`, `write_failed`, `preflight_failed`, `execution_failed`,
`merge_failed`, and — while the review tools are paused — `reviews_paused`. Behind the lock,
`results_dir_undecided` is the answer as long as the program knows no location for the
results.

`invalid_input` is the code for a missing, empty, or whitespace-only `projectDir`, with empty
`details`; nothing was executed, and the call is to be repeated with `projectDir`.
`project_not_found` is reserved for a `projectDir` that leads to no k-playbook project, a
missing installation, or an unreadable working directory when resolving a relative path.

The evidence-mode codes are also provided, all from `k_playbook_review_write_ai_entry`:
`entry_job_invalid` (a job on a perspective or on a report that is not `done`),
`entry_result_invalid` (`result` on an evidence entry, which has no result file),
`sarif_required` (`done` without a job), `sarif_path_invalid` (path outside `raw/`, missing
file, or empty file), and `recipe_contract_invalid` (the recipe no longer fulfills the
evidence contract, so the rule-ID list cannot be validated). They are all **invocation
errors**: the tool writes nothing, and the recipe run need not be repeated. An invalid
**artifact** -- unreadable SARIF, an incorrect `tool.driver.name`, an unknown rule ID -- is,
by contrast, not an error code, but a written entry status of `failed` with a reason and
`stateOverridden: true` in the response.

### Selection Validation

`k_playbook_review_status` in `available` mode and `k_playbook_review_create` use the same
selection basis. Candidates include at least `name`, `kind`, `title`, `selectable`,
`defaultSelected`, and `unavailableReason`.

Tool candidates come from the tool matrix and the preflight, filtered by `project.languages`.
Tools that are not installed or do not match the language remain visible, but are not
`defaultSelected`. AI candidates come from the effective review catalog; disabled local
review files and recipes with `audit.enabled: false` are absent. A recipe with a
contradictory `audit` block -- for example, `mode: evidence` without `ruleIds` or with
`scope.tools` -- is not adjusted: it appears under `unavailableCandidates` with
`selectable: false` and an `unavailableReason` that names the violated rule.

AI candidates additionally carry `mode`. Alongside them, the selection basis provides
`evidenceCandidates` and `perspectiveCandidates`, or `evidenceEntries` and
`perspectiveEntries` in an existing run -- the run's order must be apparent from the output
without a command deriving it again from the recipes.

Without `entries`, `k_playbook_review_create` selects every candidate with
`defaultSelected: true`. Unknown names produce `selection_unknown`, explicitly requested
unselectable candidates produce `selection_unavailable`, and duplicate or incorrectly typed
entries produce `invalid_selection`.

### Scan Semantics

`k_playbook_review_scan` does not shell out to the `k-playbook` CLI. It calls the Go domain
logic `review.Execute` directly; only it may start the configured external scanner binaries.
MCP input contains no shell commands and cannot override scanner command lines.

A scanner failure is normally an entry status in `data.entries[]`; the tool call remains
`ok: true` when run, selection, and status files were read and written consistently.
`ok: false` is for orchestration errors such as missing runs, invalid selection, unreadable
run files, unwritable entry files, or a global preflight failure.

### AI Recipe Metadata

Review recipes can contain separate `audit`/`review` frontmatter at the beginning of the
file:

```yaml
---
audit:
  enabled: true
  mode: perspective
  title: "Secret-Scanning Assessment"
  resultRequired: true
  defaultResult: "review-secret-scanning.md"
  scope:
    tools: [gitleaks, trufflehog]
review:
  enabled: true
---
```

`audit.mode` determines which of the remaining fields apply. Without a value, it is
`perspective`. For `mode: evidence`, `ruleIds` and `scope.paths` replace `scope.tools`,
`resultRequired`, and `defaultResult`:

```yaml
---
audit:
  enabled: true
  mode: evidence
  title: "Tech Debt Analysis"
  ruleIds: [tech-swallowed-error, tech-duplicated-logic]
  scope:
    paths: ["**/*.go", "**/*.py"]
review:
  enabled: true
---
```

The MCP tools continue to be called `k_playbook_review_*` because they form the technical
review-catalog/run API. The visible user role of the complete sweep is nevertheless
`/k-audit`.

When creating a run, `recipeKey`, `recipePath`, `recipeOrigin`, `title`, `mode`,
`resultRequired`, `defaultResult`, and `scope` are copied into `run.json`. The write tool for
AI entries later validates against this copy, not against recipe text that may have changed.
`scope.tools` and `scope.paths` are therefore a snapshot: existing runs retain their scope
even if the recipe changes later. `mode` is written explicitly, including for `perspective`,
so the run itself says how an entry was intended; an empty field in an old run is read as
`perspective`. `recipePath` is the `path` of the catalog entry: for a shipped recipe the
reference `k-playbook:/reviews/<name>` -- the shipped layer lies in `<hub>:k-playbook`, not on
disk (task 131) --, and since task 143 the same effective reference for a project-owned or
overriding one, whose layer lies in the project collection under `keph:/k-playbook/reviews/`. The
tools read a single recipe through `project.ReadCatalogEntry`, which resolves the reference and
reads any other value as a path on disk, such as the one an older `run.json` carries. The
selection in `k_playbook_review_status`
(`available`) and `k_playbook_review_create` reads all recipes through the layers it built the
catalog with (`project.BuildContextWithLayers`, `project.ReadCatalogEntryWith`), so it opens
the shipped layer once per selection instead of once per recipe (task 132).

For `mode: evidence`, `resultRequired` is forced to `false` -- the required artifact is
`raw/<entry>.sarif`, and with `true`, `k_playbook_review_status` would report every
successful evidence entry as `resultMissing` and `inconsistent`.

`ruleIds` is the one exception to the snapshot rule: the list is **not** copied, but read
fresh from the recipe when reporting. It is the recipe's contract, not a run definition --
anyone changing it changes it for all runs, and a recipe that no longer fulfills its evidence
contract should be detected when reporting rather than pass with an incomplete check.

For an evidence entry, `k_playbook_review_write_ai_entry` additionally accepts `job` with
`sarif` (relative to the run directory, below `raw/`) and optional `started` and `finished`.
State, finding count, and job name are created when reporting. Under `evidence`, the response
contains the number of accepted findings, those discarded outside the scope along with their
first paths, and whether the SARIF was written back sanitized.

### Timeouts and Progress Notifications

`k_playbook_review_scan` runs for several minutes in real runs. During execution, the server
sends MCP progress notifications to the calling client provided its `CallTool` call includes
a `progressToken`. Without a token, the server remains silent; the final response is the same
in both cases.

A progress event is sent on every state change of a job or entry and additionally as a
heartbeat at least every 15 seconds, so even a single long-running scanner can be shown to be
alive. A one-second debounce prevents a fast scanner from producing multiple events.

What the MCP specification guarantees: the standard `notifications/progress` format with
`progressToken`, `progress`, `total`, and an optional `message`.

What the MCP specification **does not** guarantee: that a client resets its request timeout
when receiving such a notification. That is client behavior and must be verified for each
target client.

For **OpenCode**, the behavior was verified on 2026-08-22 with the server shipped in this
version: a 158-second scan run completed in an OpenCode client with
`mcp.k-playbook.timeout: 90000` (90 seconds), without aborting the tool call; no scanner
persisted `reason: "cancelled"`. The evidence is based on persisted entry states
(`<ergebnisort>/<run>/entries/*.json`).

The value belongs in the client configuration and is not written by k-playbook. This
repository's committed `opencode.json` does **not** set it; it contains only the registration
itself. A manually added `timeout` survives automatic correction, however --
`mcpEntryCommand()` evaluates only command and arguments and leaves additional keys intact.

For clients with `progressToken` support and a verified timeout reset, a moderate request
timeout (60-90 seconds) is sensible: it limits a genuinely hung server to a noticeable wait
time without killing a normal long run.

For clients **without** `progressToken`, there is no alive guarantee. The server sends them
no notifications, and their timeout expires without warning. Recommendations:

- higher request timeout (five to ten minutes depending on the scanner set), or
- the CLI path (`k-playbook scan <run>`), which is decoupled from client timeouts, or
- a future background-scan/polling solution.

An explicit client cancellation after scanning starts still aborts the scanners hard; the
last scanner that was running persists `reason: "cancelled"`. Progress notifications do not
change this -- they address only the timeout failure mode, not cancellation.

### Todo Contract

The four todo tools are thin wrappers. The load-bearing layer is the subcommand
`k-playbook todo`: the MCP server is registered **per project** (see "Registering"), so a
project without that entry does not have the tools -- while the binary is there with the
installation. A missing tool never even appears at the client and cannot be reported; a binary
that is too old answers `k-playbook todo` with `unbekanntes Kommando`, which is detectable. The
interface, the subcommand, and the tools all call the same functions in `internal/project`;
none of the three talks to Kephalaion itself.

The store is the project's Kephalaion collection (task 097, decision of 2026-10-19): one
document per todo, `todos/<nnn>-<short-name>.md` while open, `todos/done/<nnn>-<short-name>.md`
once ticked off -- project-wide, not under `user/<name>/`, because a todo belongs to the
project, not to a person. The kind `todos` is an entry of the kind table (`DocKinds`), with the
mark `OwnTools`: it is not in the `kind` list of the `doc` tools, and `doc_create`, `doc_list`,
`doc_done` and `doc_reopen` reject it, since `doc_create` would create an empty document and
`doc_done` would move without the `done:` field. Numbering and `done/` handling of the table
are shared. How the client talks to Kephalaion: [`kephalaion-client.md`](./kephalaion-client.md).

```markdown
---
origin: Task 026
created: 2026-08-25
done: 2026-09-08
doneMigrated: true
---

The text of the todo.
```

- **Content:** `title` is required, single-line, at most 100 Unicode characters. Optional
  `summary` is single-line and at most 300 characters. Short content beyond the title goes
  only in `summary`; long content goes in `text` with a concise `summary`. Text without a
  summary is `invalid_input`. Updating `summary` or `text` to `""` removes it; omitted fields
  stay unchanged. The GUI supports all three fields when adding.
- **Lists:** by default only `id`, `title`, `summary` are returned. `ids: [85,90]` reads those
  todos in full, `full: true` requests full lists. Filters combine, including `includeDone`
  and substring `search` across all three content fields. Every form has a page limit of
  about 15000 JSON bytes (at least one entry) and at most 200 entries. On `truncated`, pass
  `next.after` as `after`, keeping filters unchanged. CLI equivalents: `todo list --ids
  85,90 --full --all --search <query> --limit <n> --after <id>`.
- **Legacy:** a missing title produces a shortened body prefix as title and a `problem`
  diagnostic. `/k-upgrade` proposes titles/summaries for open legacy todos and writes only
  after confirmation; done todos keep the read fallback. Existing files are not renamed.
- **CLI writes:** `todo add "<title>" --summary "<short>" --text "<long>"`; `todo update <id>
  --title "<title>" --summary "<short>" --text "<long>"`. Optional flags can be omitted.
  Every todo subcommand understands `--help` without accessing the collection.
- **`id` is the number** in the file name. Numbers are counted from `todos/` and `todos/done/`
  together, starting at 1. A tombstone does not block a name and does not count, so **after
  deleting the todo with the highest number the next new one gets the same number again**;
  lower numbers are never handed out twice. On `name_taken` the next number is tried, as with
  `doc_create`. The short name is made from the first words of the title, normalized like
  `doc_create` (lower case, hyphens).
- **The body is `text`.** The frontmatter carries `title` and `summary` (double-quoted), `origin` (optional), `done` (a date, only
  under `done/`), `doneMigrated` (optional, `true`) and `created` (only for migrated entries);
  other fields are kept as they are. New todos require a title; older documents without one remain readable.
- **`origin` is changed through the tools, not with Kephalaion's `write`** (task 160):
  `k_playbook_todo_update` with `origin` and `k-playbook todo update <id> --origin <value>` set
  or change it; an empty value (`""`, also whitespace only) removes the field. Without
  `origin` it stays as it is; `title`, `summary`, `text`, `done` and `origin` are each optional, but at least one is
  required (`invalid_input` otherwise). Changing only `origin` leaves the text, the done state
  and the location (`todos/` or `todos/done/`) as they are; an existing `done:` is kept, a
  missing one under `done/` is filled in from the fallback below. In the tool's schema `origin`
  is optional, so a missing field and `""` stay distinguishable. The GUI does not change it.
- **`created`:** if `created:` is in the frontmatter it applies, even when empty -- migrated
  entries without a date stay empty, timestamps are not invented. Otherwise Kephalaion's
  `created` stamp applies. Always a date `YYYY-MM-DD`.
- **Open or done is decided by the directory alone.** Ticking off writes `done:` with today's
  date **first** and then renames into `done/`, because `rename` records no date and `updated`
  moves with every text change; reopening renames back and then removes the field. Both remove
  `doneMigrated`. A leftover `done:` under `todos/` is ignored on reading; a missing one under
  `done/` falls back to the `updated` stamp. The next write of the entry cleans either up. If
  the second step fails, the tool reports its code (`outcome_unknown`, `name_taken`, ...) and
  says which step already happened.
- **Writing goes through the hub with the revision just read** (`base_revision`): a change made
  by another machine in between is `stale_revision`, nothing is overwritten -- list again and
  repeat. Every write carries its own `request_id`; `outcome_unknown` means the operation may
  have arrived: do not repeat, look with `k_playbook_todo_list` (`includeDone`).
- **Search:** Kephalaion has no search. `k_playbook_todo_list` with `search` and
  `k-playbook todo list --search` list, read every todo and filter by title, summary and text in Go,
  case-insensitively, within the list `includeDone` selects; the GUI searches open and done.
- **Without a usable Kephalaion there are no todos**, in the GUI neither:
  `kephalaion_unavailable`, as with the `doc` tools, no fallback to the disk.
- `doneMigrated` marks a `done` that came from a migration, so it is not mistaken for the day
  someone ticked the entry off.

Ticking off keeps the entry, deleting removes it -- two separate tools, so a model cannot throw
away history by accident.

The envelope is `{ok, tool, projectDir, ...}` with an `error` of `code` and `message` on
failure. A missing, empty, or whitespace-only `projectDir` is `invalid_input` and nothing is
written; a `projectDir` that leads to no project is `project_not_found`.

### Feedback Contract

A report (`feedback`, task 198) is a bug or a wish that someone else is to handle -- the
project of the collection it lies in. It is not a finding: a finding is evidenced knowledge
about the project and goes into the knowledge base, a report waits until someone handles it
and stays visible until then. Since task 222 a report is a sending of the post ("Post
Contract"): it carries the envelope with `sorte: feedback` and goes to a target collection --
the own one directly, another one through the outbox. The three tools are thin wrappers like
the todo tools; the load-bearing layer is the subcommand `k-playbook feedback
create|list|update`, with the same functions in `internal/project` and JSON on stdout.
`/k-feedback` uses them, MCP first.

The store is the collection of the project that is to handle the report: one document per
report, `feedback/<nnn>-<short-name>.md`, handled and rejected ones under `feedback/done/` --
project-wide, not under `user/<name>/`, because the reader is not the reporter. Not under
`queue/`, because `/k-befunde-einordnen` empties the queue and a task that fixes a report may
reference it. Reports from other collections arrive there through the deliverer on the hub.
The kind `feedback` is an entry of `DocKinds` with `OwnTools`, like `todos`: the `doc` tools
reject it. Numbers come from `feedback/` and `feedback/done/` together, starting at 1; the
short name is made from the first words of the title. The format belongs to Go: reports are
read and written only through these tools.

```markdown
---
title: "Sync hangs after rename"
sorte: feedback
id: 01KCM5XV000000000000000000
ziel: "vm:k-playbook-dev"
absender: "vm:k-playbook-dev"
gesendet: "2026-12-16T20:00:00+01:00"
zugestellt: "2026-12-16T20:00:00+01:00"
art: fehler
dringlichkeit: hoch
status: offen
von: ki
user: "kamran"
account: "kamran-wsl"
client: "claude-code"
modell: "claude-opus-5-5"
sitzung: "20261127-141205-619d6d"
version: "v0.16.60"
---

# Meldung 003 — Sync hangs after rename

What happened, what was expected, how to reproduce it.
```

- **Who sets which field.** The session supplies `ziel` (required, no silent default to the own
  collection), `title`, `art` (`fehler`, `wunsch`), `dringlichkeit` (`hoch`, `mittel`,
  `niedrig`; `hoch` for a bug means it blocks the work) and the text. The program sets the
  envelope (`sorte`, `id`, `absender`, `gesendet`, and `zugestellt` on direct delivery), `user`
  and `account` from the Kephalaion node, `version` as its own, `status` starting at `offen`.
  `von` follows the path: over MCP always `ki`; the CLI requires `--von ki|mensch`, because a
  model can call it through the shell as well. With `von: ki`, `client`, `modell` and
  `sitzung` are required -- over MCP `client` falls back to the `clientInfo` name of the
  initialization; with `von: mensch`, `client` and `modell` are not allowed and `sitzung` is
  optional. Free-text values stand in double quotes, the enumerations without. Invalid values
  come collected as `invalid_input`, nothing is written.
- **`betrifft` is gone.** Reports created before task 222 carry `betrifft` (`k-playbook`,
  `kephalaion`, `projekt`) instead of an envelope. They are still read and listed, and a
  status change writes `betrifft` back unchanged; new reports never get it. Old open reports
  with `betrifft` are moved to their target project by hand.
- **Status.** `offen`, `angenommen`, `erledigt`, `abgelehnt`. `erledigt` and `abgelehnt` write the
  status first and then rename into `done/`; `offen` and `angenommen` rename back first and
  then write. Only the `status:` line changes, everything else in the document stays as it was.
  If the second step fails, the tool says which step already happened; the next update cleans
  it up. `since_revision` (`--since`) is the revision last seen; a different one is
  `foreign_change` with `revision` and `updatedAt`, nothing written. The status is changed by
  whoever works in the report's collection: the reporter or a recipient with a session in that
  project. Before writing, the rights are checked by the report's author: reports usually
  belong to someone else -- the reporter, or `admin` when delivered from another collection
  --, and Kephalaion changes someone else's document only with `supersede`, one's own only with
  `write`. A missing right is `forbidden` with the remedy, nothing written ("Post Contract",
  "Rights").
- **Counting across collections.** `allCollections` (`--all-collections`) asks every hub of the
  node's client information with that hub's account (`kephalaion.ProbeHubs`), as one `whoami`
  with one hub's account does not name the other hubs. Every collection with the right `read`
  counts, except the own one and the public `<hub>:k-playbook`; there is no check of who the
  caller is -- visibility follows the read rights in Kephalaion alone. Per collection it lists
  `feedback/` without `done/` with frontmatter and counts `status: offen`; old reports with
  `betrifft` count as well. A collection without `feedback/` counts 0; one whose reading fails
  carries `error` instead of a number, a hub that is not logged in appears as `<hub>:` with its
  error, and neither stops the rest. Directory scopes (`dirs` in `whoami`) only widen writing
  in Kephalaion and restrict no reading, so `read` on the collection decides. The counting
  only reads collections the caller may read anyway; the principle that nobody reads foreign
  collections applies to the delivery of the post. Reports of other collections are only
  counted, never listed or changed.
- **Without a usable Kephalaion there are no reports:** `kephalaion_unavailable`, no fallback to
  the disk. `outcome_unknown` means the operation may have arrived: do not repeat, look with
  `k_playbook_feedback_list` (`includeDone`) or, for a report to another collection,
  `k_playbook_post_list` (`ausgang`).

### Post Contract

The post (task 222) carries messages to a person and reports to a project, also across
collections. The sender only ever writes into the own collection. Is the target the own
collection, the sending arrives at once: a message in `user/<an>/inbox/`, a report in
`feedback/`, each with the next number of the target and `zugestellt` equal to `gesendet`.
Is it another collection, it waits as `queue/post/<id>.md` in the own outbox until the
deliverer on the hub (task 223) collects it, puts it into the target and adds `zugestellt`, or
sends it back into the sender's inbox with `unzustellbar` and a reason. What can neither be
delivered nor returned lands in `queue/post/unzustellbar/<id>.md`. Five tools --
`k_playbook_post_send`, `_list`, `_read`, `_done`, `_delete` -- are thin wrappers over the
subcommand `k-playbook post send|list|read|done|delete`; `/k-post` uses them, MCP first.
`k_playbook_feedback_create` takes the same way with `sorte: feedback`.

| Place | Kind in `DocKinds` | Name | Numbering | `done/` |
|---|---|---|---|---|
| outbox `queue/post/` | `post` (project-wide, `OwnTools`, `Unnumbered`, `Subdir: unzustellbar`) | `<id>.md`, `<id>` a ULID | none | no |
| inbox `user/<name>/inbox/` | `inbox` (user area, `OwnTools`) | `<nnn>-<short-name>.md` | per user over `inbox/` and `inbox/done/` | yes, filed messages |
| reports `feedback/` | `feedback` | `<nnn>-<short-name>.md` | over `feedback/` and `feedback/done/` | yes |

```markdown
---
title: "Question about the sync"
sorte: nachricht
id: 01KCM5XV000000000000000000
an: anna
ziel: "vm:omni"
absender: "vm:k-playbook-dev"
gesendet: "2026-12-16T20:00:00+01:00"
von: ki
user: "kamran"
account: "kamran-wsl"
client: "claude-code"
modell: "claude-opus-5-5"
sitzung: "20261216-201339-cbbbd6"
version: "v0.16.70"
---

# Nachricht — Question about the sync

The text.
```

- **Envelope.** `sorte` (`nachricht` or `feedback`), `id` (a ULID made by the program: 48 bits
  of time and 80 random bits in Crockford base32, no library), `an` (the user, only for a
  message), `ziel` and `absender` (collection addresses `<hub>:<collection>`, both parts checked
  against Kephalaion's name rule), `gesendet` (RFC 3339); `zugestellt` on delivery and
  `unzustellbar` with the reason on a return are set by the deliverer, or `zugestellt` by the
  sender on direct delivery. Then the origin as for reports: `von`, `user`, `account`, `client`,
  `modell`, `sitzung`, `version`; a report adds `art`, `dringlichkeit` and `status`. Free-text
  values -- including addresses and timestamps -- stand in double quotes. The heading is
  `# Nachricht <nnn> — <title>` or `# Meldung <nnn> — <title>`, in the outbox without number.
  There is no due date: a message is due on arrival. `project.ParsePost`,
  `project.ComposePost` and `project.CheckPostEnvelope` are the format for the deliverer as
  well.
- **Address.** A collection plus a user, no home collection, no address book. `ziel` empty means
  the own collection (`k_playbook_post_send`); `k_playbook_feedback_create` requires it.
- **Rights.** Measured against a hub with Kephalaion v0.9.0 (task 229, test
  `TestPostRightsProbeLokalerHub`): the author of a document (`created.by`) decides which right
  a change needs. Someone else's document -- `admin`, as everything the deliverer writes, or
  another user -- is changed, renamed and deleted with `read` and `supersede`; `write` does not
  help there. One's own document and every create need `write`; `supersede` alone does not
  help there. Reading needs `read` only. The post checks exactly that, from `whoami`, before it
  writes: `k_playbook_post_done`, `k_playbook_post_delete` (inbox and outbox) and changing the
  status of a report need `read` and `supersede` for someone else's document
  (`PostRequiredRights`) and `read` and `write` for one's own (`PostOwnRights`); an unknown
  author counts as someone else's. Sending a message into the inbox of another user of the own
  collection creates a document and needs `read` and `write`. A delivered message belongs to
  `admin`, so a recipient files and deletes it without `write`. A directory scope (`dirs`, or a
  right `dir <path>/`) covering the directory replaces `write` and `supersede`, as it does in
  Kephalaion, never `read`. A missing right is `forbidden` with the right, the collection and
  the remedy (ask the hub admin for it), before anything is written. Whoever has `supersede`
  can change someone else's inbox with it as well, as today with findings and tasks. The
  findings keep their own list (`FindingsRequiredRights` = `read`, `write`, `supersede`).
  Sending does not check whether the recipient of a direct message has `supersede` --
  `whoami` shows only one's own rights --; the message is delivered, and the recipient learns
  of the missing right at `k_playbook_post_done`.
- **Visibility.** Whoever may read a collection reads every inbox in it as well.
- **Inbox tools.** `k_playbook_post_list` lists the own inbox without text, new ones (not under
  `done/`) first, by number, with `unread`; `includeDone` adds the filed ones; `ausgang` lists
  the waiting sendings of `queue/post/` instead (all users, not `unzustellbar/`).
  `k_playbook_post_read` returns one message with `body`. `k_playbook_post_done` renames into
  `inbox/done/` (a filed one again writes nothing), `k_playbook_post_delete` deletes with the
  revision read as `base_revision`. Both take `since_revision` like the report tools. A
  reference into someone else's inbox is `foreign_user`, one elsewhere `wrong_dir`. Returns
  (`unzustellbar`) are messages in the own inbox like any other.
- **Briefing.** The briefing only says how many new messages there are (`work.post.unread`,
  "Briefing Contract"); it shows none and never files any.
- **Without a usable Kephalaion there is no post:** `kephalaion_unavailable`. `outcome_unknown`:
  do not repeat, look with `k_playbook_post_list` (`includeDone` or `ausgang`).

#### Deliverer

`k-playbook post deliver [--config <hub-config>] [--dry-run]` (task 223,
`project/postdeliver.go`) runs on the hub and makes one pass over all collections. It has no
MCP tool, no account, node or grant of its own: every call is the hub CLI of Kephalaion as
admin (`kephalaion hub collection list --json`, `hub account list --user <an> --json`,
`hub doc list --json --recursive --frontmatter`, `hub doc get`, `hub doc put --create`,
`hub doc rm`, and `kephalaion config export` for the alias), behind the interface `PostHub`
(`project/postdeliver_hub.go`). The author in Kephalaion's protocol is therefore `admin`; the
sender stays in the envelope. Nobody else reads foreign collections.

- **Pass.** For every collection without a source, every document directly in `queue/post/`
  -- never below it. The sender collection is the one the sending lies in, not a field of the
  envelope: the deliverer sets `absender` to `<alias>:<collection>` of that collection on
  delivery and return, overwrites a differing value and names it in the journal line. Nobody
  can write as another collection, and a node that enters the hub under another alias still
  gets its post through.
- **Checks.** The envelope is valid (`ParsePost`, `CheckPostEnvelope`, a title); the hub part
  of `ziel` equals the hub's setting `alias`; the target collection exists and has no source;
  for `sorte: nachricht` the target is not public (everyone who may read it would read the
  inboxes) and the user `an` has an unlocked account with the post's rights on the target --
  `read` and `supersede`, or `read` and a directory scope covering `user/<an>/inbox/`
  (`postMissingRights` with `PostRequiredRights`, the same rule `k_playbook_post_done` and
  `k_playbook_post_delete` apply to a delivered message); `write` is not needed. Without
  `supersede` the recipient could neither file nor delete a message that belongs to `admin`.
- **Delivery.** It looks for the `id` in the target (`user/<an>/inbox/` or `feedback/`, both
  with `done/`); found, it only deletes the outbox -- the previous pass ended between writing
  and deleting. Otherwise it takes the next number of the target, sets `zugestellt` and writes
  with `put --create`; is the name taken meanwhile (a node user took the same number), it takes
  the next number. Then it deletes the outbox.
- **Return.** Anything undeliverable goes with `unzustellbar` and the reason (for instance
  "Empfänger hat kein supersede auf dem Ziel") into `user/<user>/inbox/` of the sender
  collection, `<user>` from the origin in the envelope, checked for duplicates the same way.
  Without a readable `user` or `id` the sending is moved unchanged to
  `queue/post/unzustellbar/<id>.md` of the same collection (the outbox name when the `id` is
  unreadable) and named once in the journal, with the line `abgelegt:` and the counter only
  after the outbox is deleted (task 229). Finding the same content already under that name
  -- the answer of `put --create` was lost, or deleting the outbox failed in the previous pass;
  the hub cannot tell the two apart -- completes the move: the pass deletes the outbox and
  writes the one line `abgelegt:`, it is not a duplicate. A failed delete leaves only the
  error line; the next pass writes `abgelegt:`. Accepted gap: if the answer of the delete is
  lost although the outbox was deleted, the line `abgelegt:` is missing; the error line stands.
  Another content under that name goes to `<id>-<n>.md`. The deliverer never reads there
  again.
- **Journal.** One line per delivery, return and move on stdout, plus a line `doppelt:` per
  delivery or return whose target already held the sending, one per error on stderr; the closing line `Fertig: …` only when something happened. An error leaves the
  sending in the outbox for the next pass and ends the run with exit 1. Without the hub's
  `alias` the run stops before touching anything. `--dry-run` reads only and prefixes every
  line with `probe:`.
- **Setup on the hub.** Set the alias once with `kephalaion config set hub alias <alias>` --
  the alias under which the nodes enter the hub, for instance `vm` in `vm:k-playbook-dev`. Run
  the deliverer as the system user of Kephalaion with the hub's config, from a systemd service
  of type `oneshot` and a timer about every minute: one run at a time, and sender sync, timer
  and recipient sync add up to a few minutes. `post deliver` unpacks no shipped files. The
  hub of this project is set up by the Ansible role `k_playbook_post` in the repository of the
  hub VM.

### Doc Read Contract

`k_playbook_doc_read` is a thin wrapper over `project.ResolveDocRef` (`project/docref.go`); the
subcommand `k-playbook read <ref> [--raw] [--lines <from-to>|--section <heading>] [--json]`
calls the same function and serves for testing and as a fallback. Its input is `projectDir`
(required by contract, like every tool), `ref`, a reference in the prefix scheme of
[verweisschema.md](verweisschema.md) exactly as it stands in the text, the optional `includes`
(boolean, default `true`; `false` delivers the raw text with its include lines, the
counterpart of `--raw`), and one of two optional selections (task 104), which exclude each
other:

- `lines` -- `from-to`, 1-based and inclusive (`10-20`), or `from-` up to the end. A range
  beyond the end stops at the end; one that starts behind it is empty content, no error.
- `section` -- a heading line exactly as it stands in the document, for example `## Intent`:
  from the first such line up to the next heading of the same or a higher level, outside code
  blocks and the frontmatter. No match is `section_not_found`; a value that is not a heading
  line (`#` to `######` followed by a space) is `invalid_input`.

Both act after include lines are inserted, and only on a single file; for a directory, or with
both set, they are `invalid_input`. `ref` in that scheme is the lasting contract of the tool:
which source lies behind it is invisible to the caller.

All three prefixes are resolved (task 093; [verweisschema.md](verweisschema.md#access-route-per-prefix)):
`project:` a file of the project from disk below the project root, one layer; `keph:` a
document of the project's collection through the node's replica (Kephalaion `read` via the
client, access as for the `doc` tools, `~` replaced by `kephalaion.user`); `k-playbook:` the
kinds `instructions/`, `reviews/`, `guidelines/` and `commands/`, each a single
file local before shipped, and as include targets `includes/` and `testdata/`; `guidelines/`
(task 148), `testdata/` and the README templates `docs/<pfad>/README.md` (task 137) only from
the shipped layer, without a local version. Only
`instructions/always/` is assembled. The shipped layer of every kind is read from the public
collection `<hub>:k-playbook` under `defaults/` through the node's replica (task 131): the hub
of the project binding, the account Kephalaion chooses for it (`kephalaion node client`),
collection `k-playbook`; without a ready binding, or with an
empty `defaults/`, a `k-playbook:` reference is `kephalaion_unavailable`, also when a local file
exists -- no fallback to the disk. For commands with a separate text under `commands/`,
the file under `share/commands/` (unpacked to `~/.local/share/k-playbook/commands/`) is only the hull the assistant registers (task 092,
[verweisschema.md](verweisschema.md#resolving-k-playbook)). Other assistant command files contain
the complete instructions. Do not derive a `k-playbook:` reference from a slash-command name;
use the explicitly named reference. The overlay is the one of
`documents` in the briefing (`overlayDocDir`): for `reviews`, name,
`origin` and `disabled` of an entry are the same over both ways, which a test checks.
`guidelines` is not an overlay kind (task 148): it is read only from the shipped
`<hub>:k-playbook/defaults/guidelines/`, and it stands only under `documents.guidelines`
(see [k-playbook-format.md](k-playbook-format.md#what-exists-only-once)).

Include lines (`include: <ref>`, absolute or relative within the same prefix) are replaced by
the body of their target, recursively up to depth 10, in every document the tool reads;
[verweisschema.md](verweisschema.md#includes) has the rules.

A successful answer is `{ok: true, tool, projectDir, ref, directory, content, disabled, hint,
parts, problems, includes, totalLines, revision}`:

- `ref` -- the reference in canonical form (for `keph:` with the real user name);
  `directory` -- whether it ended in `/`.
- `content` -- a single file with its frontmatter, include lines replaced; for a directory
  the parts without frontmatter, separated by a blank line; with `lines` or `section` only that
  part, byte for byte. Always present, `""` when empty.
- `totalLines` -- the number of lines of the whole content after inserting includes, also when
  `content` carries only a part. Always present.
- `revision` -- only for `keph:`: the revision of the document as the node's replica has it,
  so that a caller can set `since_revision` of the change operations without reading the whole
  content. Whoever needs only the revision uses `k_playbook_doc_grep` with `count_only`.
- `disabled` -- `true` for a single `k-playbook:` file that an empty local file disables. That
  is not an error: `content` is `""` and `hint` says why. For a directory it stays `false`,
  even when every part is disabled; `project:` and `keph:` never disable, an empty file is
  empty content.
- `parts` -- the parts involved, in the order of the content, each with `name`, `origin`
  (`dist`, `local`, `override`, `user`, `user+`, `project`, `keph`), `location` and `disabled`;
  a single file has exactly one, or two when an own instruction of the user supplements it
  (the own one last, `user+`). Always present, `[]` for a directory without parts.
- `problems` -- what was skipped: files without a leading number in an assembled directory,
  parts of one whose include failed (with the chain), and empty or unreadable own
  instructions of the user. Always present, `[]` when nothing
  was skipped. The subcommand writes `hint` and `problems` to stderr and keeps stdout for the
  content; exit 0.
- `includes` -- the inserted targets in reading order, each with `ref` (resolved), `origin`,
  `depth` (1 for an include of the main document) and `disabled`. Always present, `[]`
  without includes and with `includes: false`.

Error codes, in the envelope's `error.code` like the other tool families:

| Code | When |
|---|---|
| `invalid_input` | `projectDir` missing; `ref` is not a reference in the scheme -- no prefix, no `/` after it, an empty, hidden, `.` or `..` segment --; names a directory without the trailing `/`; or ends in `/` without naming an assembled directory (today only `k-playbook:/instructions/always/`): the file name is missing, decided without reading -- `k-playbook:/instructions/on-demand/`, `k-playbook:/instructions/`, `k-playbook:/reviews/`, `project:/docs/`, `keph:/user/~/tasks/`, an unknown directory, a file with a trailing `/`; an include line with more than one argument; `lines` not of the form `from-to`/`from-`, `section` not a heading line, both set, or either on a directory |
| `section_not_found` | the heading of `section` does not occur outside code blocks and the frontmatter |
| `unsupported` | a valid `k-playbook:` reference outside `instructions/`, `reviews/`, `guidelines/`, `commands/`, `includes/`, `testdata/` and `docs/` (for example `checks/`, `skills/` or `rules/`, gone since task 135); the message names only the reader kinds |
| `not_found` | neither layer has the file or the assembled directory, the project has no such file, or the node reports `none` for the name in the collection; there is no fallback to reading anywhere else |
| `kephalaion_unavailable` | a `keph:` reference while the binding is not ready (`kephalaion.ok` not `true`), the node cannot be reached, or the session could not be opened; a `k-playbook:` reference whose shipped layer `<hub>:k-playbook/defaults/` cannot be read -- binding not ready, collection missing or unreadable, `defaults/VERSION` missing --, even when a local file exists; no fallback |
| `kephalaion_error` | the node rejected `read` with a message (collection not readable, replica never synced, invalid name); the message is the node's |
| `include_cycle` | an include target is already open in the chain -- `a.md` includes `b.md`, `b.md` includes `a.md`; the message carries the chain |
| `include_too_deep` | an include would lie deeper than 10; the message carries the chain |
| `project_not_found` | `projectDir` leads to no project |
| `read_failed` | the source could not be read |

A failed include in a single document keeps the code of its cause (`not_found`,
`unsupported`, `kephalaion_unavailable`, `invalid_input`, or one of the two include codes) and
appends the chain `a.md → b.md → c.md` to the message once; for a part of an assembled
directory the same text lands under `problems` instead, and the answer is a success without
that part.

### Document Tools in the Collection

`k_playbook_doc_create`, `_list`, `_done` and `_reopen` create numbered documents in the
project's Kephalaion collection, list them per user, and move them into `done/` and back.
They are thin wrappers over `project.UserDocs` (`project/userdocs.go`); the subcommand
`k-playbook doc create|list|done|reopen [--json]` calls the same code. Changing a document's
content goes through the change operations of the next section (task 104) or directly with
Kephalaion's `write`, with `collection` = `kephalaion.address`. Reading goes through
`k_playbook_doc_read` with the `keph:` reference (task 093) or directly with Kephalaion's
`read`. Which Kephalaion tools are
called underneath and what is expected of them: [kephalaion-client.md](kephalaion-client.md).

**Kinds.** What a kind is comes from one table, `project.DocKinds`; a new kind is a new
entry, and the allowed values of `kind` in the input schema (`enum`) and in the CLI are built
from it.

| Kind | Location in the collection | User area | Numbering range | `done/` | Start |
|---|---|---|---|---|---|
| `tasks` | `user/<name>/tasks/` | yes | all `user/*/tasks/` including `done/`, project-wide | yes | 001 |
| `workbench` | `user/<name>/workbench/` | yes | all `user/*/workbench/` including `done/`, project-wide | yes | 001 |
| `findings` | `queue/findings/` | no | the directory | no | 001 |
| `docs` | `queue/docs/` | no | the directory including `done/` | yes | 001 |
| `einordnung` | `queue/einordnung/` | no | the directory | no | 001 |
| `todos` | `todos/` | no | the directory including `done/` | yes | 001 |
| `feedback` | `feedback/` | no | the directory including `done/` | yes | 001 |
| `post` | `queue/post/` | no | none -- names are `<id>.md` with a ULID; `unzustellbar/` below belongs to the deliverer | no | -- |
| `inbox` | `user/<name>/inbox/` | yes | the user's own directory including `done/` | yes | 001 |

`todos` has tools of its own (`OwnTools`, task 097) and is not reachable through the `doc`
tools: it is not in their `kind` list, and a `todos` kind or a `keph:/todos/…` reference is
`invalid_input` there. Contract: "Todo Contract". `feedback` has tools of its own in the same way
(task 198); contract: "Feedback Contract". So have `post` and `inbox` (task 222); contract:
"Post Contract".

`docs` are the documentation orders (task 124). After a code change a session writes one per
session and producer; for `code` it extends its open order with further paths instead of
writing a second one. Since task 167 the orders for `code` come in two stages within the same
kind: raw — from a session, or from `/k-docs` for the full run with `pfade: .` — and split,
one per document with `dokument` and `aktion`, written only by `/k-docs-code`. `/k-docs-code`
reads a raw order only after the waiting period, measured by `updated` from
`k_playbook_doc_list`, moves it to `queue/docs/done/` with `k_playbook_doc_done` once it is
split, and closes a split order once it was worked off and `publish` reports its document.
`/k-docs-tools` closes its orders after a successful `publish`, as before. The program does
not evaluate the head fields of an order; they are defined in the texts only. Head and life
cycle: `k-playbook:/instructions/on-demand/doku-auftraege.md`.

`einordnung` are the protocols of `/k-befunde-einordnen` (task 166): one document per run,
named `<NNN>-<datum>-<sitzung>.md` (`k_playbook_doc_create` with the name `<datum>-<sitzung>`),
head `title`, `sitzung`, `stand` (main branch and commit the run checked against), then one
list item `- <full name> | <target or reason>` per finding handled or skipped, appended with
`k_playbook_doc_append` (a list renders the same whether the blank line the append puts before
each entry is there or not). Project-wide, no `done/`; the user reads and deletes them. The kind
goes away once the procedure has proven itself.

`<name>` is `kephalaion.user` from the briefing, the person, not the account.
Everything under `queue/` has no user area; a table entry with a location under `queue/` and a
user area is rejected. Directories come into being in Kephalaion with their first document.
`tasks` starts at 001 like the other kinds (task 105); only the file name has to be unique,
not the number.

**Inputs.** All four take `projectDir` (required by contract, like every tool).

| Tool | Further inputs |
|---|---|
| `k_playbook_doc_create` | `kind`; `name`, the short name -- k-playbook lowercases it, transliterates umlauts and `ß`, turns everything else into hyphens, drops a trailing `.md` and keeps at most 50 characters |
| `k_playbook_task_create` | `title` (without `Task <n> —`), `name` (short name, normalized like `doc_create`), `body`, `dryRun` (default `false`), `noIntent` (default `false`), `rigor` (optional, only `light`; without it no line, the full flow) |
| `k_playbook_doc_list` | `kind`; `user` -- empty for the own user, `~` likewise, `*` for all, or a user name; `done` -- also list `done/`; `number` -- only documents with this number (the leading digits of the file name, compared as a number, so `7` equals `007`; several hits all come, also one under `done/`; a kind whose file names carry no number rejects it with `invalid_input`); `name` -- substring of the file name, case-insensitive; `limit` -- at most that many items, default 50, at most 200 with `compact` and 50 without (a full item has about 300 characters), and in any case the items of one answer stop at about 15 000 characters, at least one item always comes; `after` -- the `ref` of the last item of the previous page (only an ordering bound: the document may be gone), a value that is no reference of the kind is `invalid_input`; `compact` -- only `ref`, `title` and `done` (and `problem` when there is one) per item. The default limit applies at the tool and the CLI (`k-playbook doc list`, flags `--number`, `--name`, `--limit`, `--after`, `--compact`), not inside `project.UserDocs.List`, so internal callers (briefing, health, GUI, counts) are never cut off silently. `done: true` alone therefore returns one page, not every completed document |
| `k_playbook_doc_done`, `k_playbook_doc_reopen` | `ref`, a `keph:` reference to one document, for example `keph:/user/~/tasks/100-name.md`; a segment `~` is replaced by `kephalaion.user` |

**Behaviour.**

- `create`: the number is the highest in the numbering range plus one, at least the start
  number, written with at least three digits (`<number>-<name>.md`). Highest number and list
  come from the node's replica; the document is created empty through the hub with
  Kephalaion `create`. On `name_taken` the next number is tried, up to ten times. Only the
  whole file name has to be unique: equal numbers with different names are allowed.
- `list`: for a kind with a user area, `user` filters by the user segment of the path; for a
  kind without one, `user` does not apply, all entries are listed and `hint` says so. Entries
  are sorted by reference.
- `done` moves `<location>/<file>` to `<location>/done/<file>`, `reopen` the other way, both
  with Kephalaion `rename` through the hub; the document keeps its `id`. Only own documents
  and only kinds with `done/` can be moved. An occupied target yields `name_taken`; nothing is
  overwritten.
- Without a ready binding (`kephalaion.ok` is not true) all four answer
  `kephalaion_unavailable`. There is no fallback to the disk.
- `create`, `done` and `reopen` need a Kephalaion node of at least **v0.3.1**. Before the
  first attempt k-playbook asks the node for its version (`whoami`); an older node yields
  `kephalaion_unavailable` with "Node <version> zu alt für Schreibvorgänge, mindestens
  v0.3.1 — `kephalaion upgrade`", and nothing is sent. A version that cannot be compared
  with v0.3.1 (`dev`, a suffix) is let through.
- **Request key and retry.** Every Kephalaion `create` and `rename` carries its own
  `request_id`. If the outcome stays open after sending -- transport error, timeout, a
  broken or unreadable answer, 5xx, or the node's code `outcome_unknown` -- k-playbook sends
  the same call with the same key and the same fields exactly once more, in a new session
  with its own time limit. The hub executes a key at most once: if the first attempt had
  already written, the retry answers `replayed`, which counts as success. A rejection in the
  retry counts as a rejection; for `create`, `name_taken` then leads to the next number, which
  gets a **new** key. Any other failure of the retry, or a caller that gave up after sending,
  ends in `outcome_unknown`. `create` never moves on to the next number while an outcome is
  open. `list` carries no key and is never retried.
- After `outcome_unknown` do not call the tool again: look with `k_playbook_doc_list` (for
  `done`/`reopen` with `done: true`) whether the document was created or moved.

**Answers**, in the usual envelope `{ok, tool, projectDir, …, error}`:

| Tool | Fields on success |
|---|---|
| `k_playbook_doc_create` | `ref` (the `keph:` reference with the real user name, e.g. `keph:/user/kamran/tasks/100-name.md`; without user area `keph:/queue/findings/001-name.md`), `kind`, `number`, `name` (file name), `user` (absent without user area) |
| `k_playbook_task_create` | `ref`, `number`, `name`, `revision`, `warnings` (always a list); with `dryRun` instead `dryRun: true` and `rendered`, without `ref`, `number` and `revision`. Violations come as `invalid_input`, all at once, before anything is written: missing introductory sentence, order of the sections (Intent, Referenzen, Tools, Ziel, Kontext, Zu bauen) and empty ones, missing `## Intent` (unless `noIntent`), bare paths under `## Referenzen`, relative Markdown links in the body (code blocks excluded), references to `keph:/queue/…` (the mere location of a directory is allowed), standard tools under `## Tools`, stages not numbered consecutively, a title that is empty or contains `Task <n> —`, a `rigor` other than empty or `light`. Warnings do not stop it: a `project:` or `keph:` reference under `## Referenzen` that does not exist (`~` is replaced by the own user; without a Kephalaion binding the `keph:` check is skipped with a note), more than eight stages (few stages do not warn), an own open task with the same short name. `outcome_unknown` is the one exception to all-or-nothing: look with `k_playbook_doc_list` instead of calling again |
| `k_playbook_doc_list` | `kind`, `user` (the filter applied, a name or `*`; empty without user area), `done`, `items`, `hint` (only when a filter did not apply), `total` (all hits of the filters, independent of `after`, `limit` and the character cap), `truncated` (only when the page ends before the last hit) and then `next`: `after` (the value for the next call) and `hint` (one sentence on how to continue) -- a cut answer is never silent. Sorted by `ref`. Each item: `ref`, `title` (frontmatter `title`, else the file name), `user` (from the path; without user area the creator from Kephalaion's `created.by`, else empty), `created`, `updated`, `done`, and `problem` only when something is wrong with the frontmatter (task 136): `Frontmatter nicht lesbar: <frontmatter_error of the node>` when Kephalaion could not parse it -- usually an unquoted `: ` in the title; `title` is then the file name --, or `Titel vermutlich an ‚ #‘ abgeschnitten (YAML-Kommentar); Titel in doppelte Anführungszeichen setzen` when the frontmatter is readable but the title has more opening than closing characters of one pair `(…)`, `[…]`, `„…“` or `«…»`, like `(Todo` (`docTitleTruncated`; deliberately narrow, since the raw text is not read). Reported, never repaired: the documents belong to the session |
| `k_playbook_doc_done`, `k_playbook_doc_reopen` | `ref` (the new reference with the real name), `from` (the old one, `~` resolved), `kind`, `revision` (the revision after the move -- `rename` creates a new one --, so that a caller continues with `since_revision` on the new reference) |

Error codes in `error.code`:

| Code | When |
|---|---|
| `invalid_input` | `projectDir` missing; unknown `kind` or the kinds `todos`, `feedback`, `post` and `inbox`; a reference into `todos/`, `feedback/`, `queue/post/` or an inbox; a short name that is empty after adjusting it; a `user` that is not a valid name; `ref` not a reference in the scheme, not `keph:`, or a directory |
| `project_not_found` | `projectDir` leads to no project |
| `kephalaion_unavailable` | nothing reached the hub: the binding is not ready, the node cannot be reached or is older than v0.3.1, the session could not be opened, or the node reports `unreachable`, `unsupported` or `internal` (nothing stored, nothing sent); never after a `create` or `rename` may have reached the hub |
| `outcome_unknown` | `create` or `rename` may have reached the hub and the retry with the same key did not settle it; do not call again, look with `k_playbook_doc_list` |
| `name_taken` | `rename` onto an occupied target; or ten numbers in a row taken on `create` |
| `not_found` | the document to move does not exist |
| `foreign_user` | the reference lies in another user's area |
| `done_unsupported` | the kind has no `done/` |
| `wrong_dir` | `done` on a document already in `done/`, `reopen` on one outside `done/`, or a reference in no location of any kind |
| `kephalaion_error` | any other error from Kephalaion; the message names its code |

The CLI prints one line per result without `--json` (for `list`: reference, title, user,
updated, `done` and, last, the `problem` when there is one, separated by tabs; for `done` and `reopen` the new reference, the
revision only with `--json`) and ends with exit 1 on an error, the code in parentheses at the
end of the message.

### Changing and Searching Documents

`k_playbook_doc_append`, `_replace` and `_set_field` change a document of the project's
collection, `k_playbook_doc_grep` searches one or all of a kind -- without the content passing
through the caller's context (task 104). The hub offers only `write` with the whole content,
so each change operation is built in the binary: read, change, write with `base_revision`.
All three go through one function, `UserDocs.edit` (`project/docedit.go`); grep is
`project.GrepDocRef` and `UserDocs.Grep` (`project/docgrep.go`). The subcommands `k-playbook
doc append|replace|set|grep` call the same code. Kephalaion itself is unchanged.

**Scope of the change operations.** A `keph:` reference to one document of a kind without
tools of its own -- `tasks`, `workbench`, `findings`, `docs`, `einordnung` --, open or under `done/`; for kinds with
a user area only own documents (`foreign_user`), as for `doc_done`. A segment `~` is replaced by
`kephalaion.user`. For `append` and `replace` additionally one document of the hand-written
documentation under `docs/manual/`, at any depth (decision 2026-11-08, prompted by a manual
page in a target project): a manual page of 20 to 60 KB would otherwise pass through the caller's
context as a whole to change one paragraph. The manual belongs to everyone -- no user area,
no `foreign_user`; `since_revision` catches two writers. `set_field` does not reach it
(`invalid_input`): the manual has no mandatory frontmatter, and `set_field` would create one
where none belongs. The areas beyond the kinds come from one table, `project.DocEditAreas`
(`project/docedit.go`). Every other reference -- `todos/`, `feedback/`, `docs/index.md`, `docs/generated/`
(owned by the producers through `docs checkout/publish`), any other `keph:` path, a
directory, `project:`, `k-playbook:` -- is `invalid_input`, decided without reading.

**Inputs.** All take `projectDir` (required by contract) and, except grep, `ref` and the
optional `since_revision`.

| Tool | Further inputs |
|---|---|
| `k_playbook_doc_append` | `content`, the text to append; empty or only whitespace is `invalid_input` |
| `k_playbook_doc_replace` | `old`, a text that has to occur exactly once (empty is `invalid_input`); `new`, the replacement (empty deletes `old`) |
| `k_playbook_doc_set_field` | `key`, of the form `[a-z][a-z0-9_-]*`; either `value` (a YAML scalar) or `unset: true`, exactly one |
| `k_playbook_doc_grep` | `pattern`, a Go regular expression (RE2) matched line by line; either `ref` (a single file as for `k_playbook_doc_read`: `project:`, `k-playbook:` or `keph:`) or `kind` with optional `user` and `done` as for `k_playbook_doc_list`; `count_only` |

**Behaviour.**

- `append`: if the content does not end with a line break, one is added, then a blank line,
  then the text, which ends with exactly one line break. An empty document gets only the
  text. So every entry starts at the beginning of a line, what a heredoc in `/k-task-run`
  had to ensure by hand.
- `replace`: `old` must occur exactly once. No match is `text_not_found`; several are
  `text_not_unique`, the message names the count -- give more surrounding text in `old`.
- `set_field`: the frontmatter at the beginning of the document; without one, setting creates
  `---\n<key>: <value>\n---\n` followed by a blank line before the body, and unsetting changes
  nothing. A field spans its line and the following indented lines or list items. Setting
  replaces it, or appends the field at the end of the frontmatter; unsetting removes it.
  Other fields, their order and the body stay byte for byte. The value is quoted (double
  quotes, escapes as in Go) when YAML would read it differently: empty, surrounding space,
  a leading indicator, `: `, ` #`, a line break, `true`/`false`/`null`/…, a number.
- **Unchanged content writes nothing** and creates no revision: the answer is `changed:
  false` with the revision read.
- **`since_revision`** is the revision the caller last saw -- from the answer of its last
  change, from `k_playbook_doc_read` or from `k_playbook_doc_grep` with `count_only`. A document
  has one writer at a time; `since_revision` detects that someone else wrote anyway. If the
  revision read differs, the operation refuses with `foreign_change` and writes nothing. If
  the revision read is *below* `since_revision`, the node's replica has not yet caught up with
  the caller's own write: k-playbook waits briefly and reads again, up to three times; only a
  higher revision, or one that still differs after the attempts, is `foreign_change`. A
  `stale_revision` from the hub with `since_revision` set is `foreign_change` too. The caller
  then does not catch up silently but asks the user who continues. `k_playbook_doc_grep` and
  `k_playbook_doc_read` do **not** wait: a revision below one's own last write right after
  writing is the replica lagging, and the caller waits and reads again itself
  (`k-playbook:/instructions/on-demand/tasks.md`, "Replica-Nachlauf", task 108).
- **Without `since_revision`** there is no precondition beyond the hub's own check: the write
  carries `base_revision` = the revision read; on `stale_revision` the document is read again,
  the change applied again, and the write retried up to three times; after that the answer is
  `stale_revision`.
- `request_id`, the retry after an open outcome and `outcome_unknown` are those of
  `Client.Write` (see "Document Tools in the Collection"). After `outcome_unknown` do **not**
  append or change again: read back (`k_playbook_doc_read`, or `k_playbook_doc_grep` with
  `count_only` for the revision) whether the change arrived.
- `grep` searches the stored text -- include lines are not inserted -- so that lines and
  matches fit what `replace` and `append` change. For `kind`, the documents are selected as by
  `k_playbook_doc_list` and read one by one; one that vanished between `list` and `read` is
  skipped.

**Answers**, in the usual envelope `{ok, tool, projectDir, …, error}`:

| Tool | Fields on success |
|---|---|
| `k_playbook_doc_append`, `_replace`, `_set_field` | `ref` (with the real user name), `revision` (after writing; unchanged: the one read), `size` (bytes), `changed` |
| `k_playbook_doc_grep` | `matches` (each `ref`, `line` 1-based, `text` without the line break; at most 200, absent without a match and with `count_only`), `count` (all matches, also beyond 200), `truncated` (`true` when there were more than 200), with `ref` as target `ref` and for `keph:` `revision`; with `kind` as target `kind`, `user`, `done` and `hint` as in `k_playbook_doc_list`; with `count_only` instead of `matches` `counts`, each `ref`, `count` (also 0) and for `keph:` `revision` |

With `foreign_change` the envelope (`ok: false`) also carries how the document stands now:
`ref`, `revision` (the current one), `sinceRevision`, `updatedBy` and `updatedAt` (who wrote
last) and `tail`, the last 20 lines of the document -- what the user needs for the question
who continues.

Error codes in `error.code`, beyond those of "Document Tools in the Collection"
(`invalid_input`, `project_not_found`, `not_found`, `foreign_user`, `kephalaion_unavailable`,
`outcome_unknown`, `stale_revision`, `kephalaion_error`):

| Code | When |
|---|---|
| `foreign_change` | the document does not have the revision `since_revision`: someone else wrote; nothing written |
| `text_not_found` | `old` does not occur |
| `text_not_unique` | `old` occurs more than once; the message names the count |
| `section_not_found` | (`k_playbook_doc_read` only) the heading of `section` does not occur |

`grep` reports the codes of `k_playbook_doc_read` for `ref` and those of `k_playbook_doc_list`
for `kind`; an invalid pattern, both or neither of `ref` and `kind`, or `user`/`done` with `ref`
are `invalid_input`.

**CLI.**

- `k-playbook doc append <ref> [--since N] [--json]` reads the text from stdin, so that a
  heredoc with a quoted end marker passes backticks and `$(…)` unchanged:
  `k-playbook doc append <ref> <<'EOF'`.
- `k-playbook doc replace <ref> [--since N] [--json]` reads `{"old": …, "new": …}` as JSON
  from stdin.
- `k-playbook doc set <ref> <key> <value> [--since N] [--json]` and
  `k-playbook doc set <ref> --unset <key> [--since N] [--json]`; a value starting with `-`
  stands after `--`.
- `k-playbook doc grep (<ref> | --kind K [--user U] [--done]) <pattern> [--count] [--json]`;
  a pattern starting with `-` stands after `--`.

Without `--json` a change prints one line, reference and revision separated by a tab, and
`unverändert` as a third field when nothing was written; grep prints `ref:line:text` per
match, with `--count` `ref:count` per document (`ref:count:revision` for `keph:`). Errors end
with exit 1 and the code in parentheses at the end of the message; `foreign_change` writes the
last lines to stderr, with `--json` the state (`ref`, `sinceRevision`, `revision`,
`updatedBy`, `updatedAt`, `tail`) to stdout.

### Generated Docs: Checkout and Publish

A producer with several documents -- `code`, written by `/k-docs-code` and the skill
`ks-overlay-repo-analyse`, and `libs`, written by `/k-docs-tools` -- writes into
`keph:/docs/generated/<erzeuger>/` through a machine-local working directory instead of single
Kephalaion calls (task 109): `k_playbook_docs_checkout` fetches, the session edits with its
file tools, `k_playbook_docs_publish` reconciles. The logic is `project.DocsWork`
(`project/docswork.go`); the subcommand `k-playbook docs checkout|publish <erzeuger>` calls the
same code. Valid producers come from the table `project.DocsProducers` (only the name since
task 137; the directory's `README.md` comes from its template); an unknown one is
`invalid_input`, and the schema lists the valid ones as `enum` of `erzeuger`.

**Inputs.** Both take `projectDir` (required by contract) and `erzeuger`;
`k_playbook_docs_checkout` also `discard`, `k_playbook_docs_publish` also `allow_hints` and
`check`.

**Checkout.** Lists `docs/generated/<erzeuger>/` recursively and reads every `.md` except a
`README.md` into `<projectDir>/.k-playbook/work/docs/<erzeuger>/` under the same relative
path. Beside the directory, not inside it, it writes the checkout record
`<erzeuger>.checkout.json`: collection, time, and per document path, revision, SHA-256 of
the content and `hints` -- publish measures "changed" and "hints unchanged" against this
record, not against the current state in Kephalaion. An empty directory gets a record too.
The record also holds the source state as `stand` (task 195): `git`, `branch`, the full
`commit` and `dirty` -- per changed or untracked file from
`git status --porcelain --untracked-files=all` in `project.repoRoot` its path (from the repo
root) and the SHA-256 of its content, empty for a deleted file; at most 500 entries,
`dirtyTruncated` counts the rest. It is taken after checkout's own writes (the line in
`.k-playbook/.gitignore`), so the first comparison does not report them. Every checkout that
fetches records a new state, also the one with `discard`; comparisons are always against the
last checkout.
`/work` is added to `.k-playbook/.gitignore`, as `/share` is. If the working directory or the
record already exists, nothing is fetched or overwritten: the answer is `state: existing` with
`existing` (`since`, `ageMinutes`, `files`, `record`, `stand`), and the user decides whether to
continue or to discard. `discard: true` reads everything first and only then replaces what lies there;
if reading fails, it stays.

**Publish.** First everything is checked, and a rejection writes nothing: only `.md` files
below the working directory whose path segments follow Kephalaion's naming rule, no
`README.md` (`invalid_input`); every document has frontmatter with `title` and `description`
(`invalid_input`, all problems in one message); `hints` of a document known from the checkout
are unchanged, and no document with non-empty `hints` is deleted (also as half of a rename)
or newly created -- otherwise `hints_changed`, unless `allow_hints`, in which case the answer
lists each such document under `hintsChanged`. Then per document, compared with the record:
new → `create`; changed → `write` with the checkout revision as `base_revision`; deleted in
the working directory → `delete` with that revision; unchanged → nothing. A document that
was changed, created or deleted in Kephalaion since the checkout (`stale_revision`,
`name_taken`, `not_found`) is reported as `conflict` with its current revision and not
written. Afterwards publish writes `docs/generated/<erzeuger>/README.md` from its template
`k-playbook:/docs/generated/<erzeuger>/README.md`, only when it is missing or its content
differs (through the README writer below). The working directory and the record are removed
only when no document is `conflict` or `failed` and the README went through; otherwise the
record is updated with what was published, and a second publish after clearing up writes only
the rest. One exception: if only the template is missing on the hub (`readme` `failed` with
`template_missing` -- the hub's delivery is older than the program), the documents
are published and the working directory is cleaned up anyway; nothing is written for the
README, not even an empty one, and the CLI ends with exit 1 after the output. Without a
checkout the answer is `not_checked_out`.

**Source state.** `existing.stand` of checkout and `stand` of publish and of the check mode
compare the current source state with the one in the record: `compared` (false when there is
nothing to compare -- a record without `stand`, no git at checkout or now; `message` says
which), `changed` (branch or commit differ, or the set or a checksum of the changed files),
`files` (the paths affected: changed between both commits per `git diff --name-only`, plus
files whose checksum differs, that appeared or disappeared), `recorded` and `current`
(`branch`, `commit`), and `incomplete` when the comparison could not check everything:
`dirty_truncated` (more than 500 changed files at checkout or now; only paths up to the last
one with a checksum count) or `commit_unknown` (the recorded commit no longer resolves; the
files between the commits are missing). Neither is an error, and `changed: false` with
`incomplete` only means that nothing differs in what was checked. A deviation is reported,
never prevented: publish writes anyway. What the record captures is the working tree; a
session that describes another state (`git show <ref>:<pfad>`) handles that itself.

**Check mode.** `check: true` (CLI `--check`) runs the same checks and the same plan as publish
but writes nothing -- not to Kephalaion, not to the working directory, not to the record --
and cleans up nothing. It lists the directory's revisions once (`list`, the node's replica)
and marks `conflict` where publish would get one: `created` but the document exists
(`name_taken`); `written` or `deleted` but the revision differs from the record
(`stale_revision`) or the document is missing (`not_found`). A document unchanged locally
stays `unchanged` even if it is newer in Kephalaion, since publish does not write it. The
forecast does not rule a conflict out: `list` reads the replica, publish writes through the
hub, so handling `conflict` after publish stays. The answer carries `check: true`, per document
the planned status or `conflict`, `problems` (all rejections as a list instead of
`invalid_input`), `hintsChanged` regardless of `allow_hints`, `readme` in the vocabulary of
`k_playbook_docs_readme` with `check` (`missing`, `differs`, `unchanged`, `failed`) and
`stand`; `open` is empty, `cleaned` false. The CLI ends with exit 0.

**Answers**, in the usual envelope `{ok, tool, projectDir, …, error}`:

| Tool | Fields on success |
|---|---|
| `k_playbook_docs_checkout` | `producer`, `ref` (`keph:/docs/generated/<erzeuger>/`), `dir`, `record`, `state` (`checked_out` or `existing`), `discarded`, `docs` (each `path`, `ref`, `revision`), `existing` (with `stand`) |
| `k_playbook_docs_publish` | `producer`, `ref`, `dir`, `docs` and `readme`, each `path`, `ref`, `status` (`created`, `written`, `deleted`, `unchanged`, `conflict`, `failed`), `revision`, `base` (the checkout revision), with `conflict` and `failed` also `code` and `message`; `hintsChanged`, `open` (the files left open), `cleaned` and `stand`; in check mode also `check` and `problems` |

A publish with open files is not a tool error (`ok: true`); the CLI ends with exit 1 after the
output. Error codes in `error.code`: `invalid_input`, `project_not_found`, `hints_changed`,
`not_checked_out`, `kephalaion_unavailable` (nothing written, no fallback to disk). A document
`failed` with `outcome_unknown` may have arrived: do not publish again blindly, look it up.

**CLI.** `k-playbook docs checkout <erzeuger> [--discard] [--json]` and
`k-playbook docs publish <erzeuger> [--allow-hints] [--check] [--json]`. Without `--json`
checkout prints one line per document (path and revision) or the note about the existing
working directory with a line on the source state; publish prints status, reference and
revision per document, tab-separated, then the README, the source state and the outcome; with
`--check` also the rejections and changed `hints`, closing with "Geprüft, nichts geschrieben."

**READMEs from templates.** Every directory under `keph:/docs/` that has a template
`k-playbook:/docs/<pfad>/README.md` (`defaults/docs/` in the source repo, shipped to the hub;
only the shipped layer, no local version) gets that template as its `README.md`, identical in
every project (task 137). `k_playbook_docs_readme` writes each one that is missing (`create`)
or differs (`write` with the revision just read); a README changed by hand is overwritten.
Directories without a template -- subdirectories of `manual/`, `decisions/` -- and
`docs/README.md` at the top are never touched; Kephalaion places its reminder there (marked by
`generated`, which no template carries). The logic is `project.DocsReadmes`
(`project/docsreadme.go`), the one place that writes these READMEs: `publish` and the inventory
call it for their directory, setup (`ApplyAssistantSetup`, hence `k-playbook upgrade` and
"Einrichten"/"Aktualisieren" in the GUI) for all, and `k-playbook docs readme` on demand. A
template is checked before writing -- frontmatter with `title` and `description`, no
`generated`; a missing template is `template_missing`, an unusable one `invalid_input`, and
nothing is written for it. Inputs: `projectDir` (required by contract), `pfad` (optional: a
directory relative to `docs/`, such as `generated/code`, or a reference `keph:/docs/…/`;
`docs/` itself is `invalid_input`) and `check`. Answer: `readmes`, each with `dir`, `ref`,
`template`, `status` (`created`, `written`, `unchanged`, `failed`; with `check` `missing`,
`differs`, `unchanged`), `revision`, `base`, and for `failed` `code` and `message`; `check`;
`hint` when there are no templates at all. A README with `failed` is not a tool error
(`ok: true`); the CLI `k-playbook docs readme [<pfad>] [--check] [--json]` ends with exit 1
after the output. Without a ready Kephalaion binding: `kephalaion_unavailable`, nothing
written, no fallback to disk.

**Navigation index.** After a confirmed create, update or delete, `docs publish`,
`docs readme`, inventory, setup's README step, and `doc append` or `doc replace` on manual
pages each request one Kephalaion `rebuild_docs`, including after partial success. Checks
and unchanged runs skip it. The optional JSON `rebuild` field reports `status` and counters
`created`, `updated`, `deleted`, or a `warning` and `code` when available. `current` means
no index change was needed; `no_docs` and `forbidden` (a collection with a source) report no
rebuild. A warning does not affect the write result or CLI exit code. For a manual retry,
use MCP `rebuild_docs` or, as admin, `kephalaion hub collection rebuild-docs <name>`.

**Permanent exclusions.** `k_playbook_docs_exclude_add` (task 116) writes what a project
excludes from the code scan once and for all, so a docs command no longer has to be told in
every preflight -- and never reads or edits `K-PLAYBOOK.yaml` itself. The logic is
`project.AddDocsExclude` (`project/docs_exclude.go`); the subcommand
`k-playbook docs exclude add <pattern>… [--json]` calls the same code (after `--` every
argument counts as a pattern). It needs no Kephalaion binding. Inputs: `projectDir` (required
by contract) and `patterns`, a list; without a non-empty pattern the answer is
`invalid_input`. Each pattern is checked as when reading the block
([`k-playbook-format.md`](./k-playbook-format.md#docs)): absolute, leaving
`project.repo_root` with `..`, or containing a line break, carriage return or other control
character → not written, reported under `rejected` with `reason`. A
pattern already in the list is skipped. If nothing is new, the file stays byte for byte
(`changed: false`); otherwise the new entries are inserted as lines of their own behind the
last entry of the list, and every other line stays byte for byte -- entries already there,
neighbouring keys such as `include:`, comments. A missing block is appended through
`replaceTopLevelBlock`. A form that cannot be extended safely, such as the flow form
`exclude: [docs/]`, is not rewritten: the answer is `unsupported` with the line and the
reason, nothing is written (details in
[`k-playbook-format.md`](./k-playbook-format.md#docs)). Fields on success: `config` (the file path), `exclude` (the valid
list afterwards), `added`, `rejected` (each `pattern`, `reason`), `changed`. Rejected patterns
are not a tool error (`ok: true`); the CLI ends with exit 1 after the output. A command calls
the tool only after the user confirmed saving and reloads the briefing afterwards, because
`K-PLAYBOOK.yaml` was written. A pattern in the form `project:/<path>` (task 211) names a path
outside `project.repo_root` from `project.dir`; one under no root from `docs.include` would not
take effect and is rejected.

**Extra roots.** `k_playbook_docs_include_add` (task 211) writes `docs.include` the same way:
`project.AddDocsInclude` (`project/docs_include.go`), the subcommand
`k-playbook docs include add <path>… [--json]` (after `--` every argument counts as a path).
Inputs: `projectDir` and `paths`; without a non-empty path the answer is `invalid_input`. Each
path is checked as when reading ([`k-playbook-format.md`](./k-playbook-format.md#docs)):
absolute, leaving `project.dir`, `.`, a glob pattern, a leading `!`, a control character, a
path in `/.k-playbook/`, `keph-backup/` or `.git/`, `project.repo_root` itself or a path
containing it → under `rejected` with `reason`. A path already in the list in cleaned form is
skipped; a valid path that does not exist is written and named under `missing`. Fields on
success: `config`, `include` (the valid list afterwards), `added`, `rejected`, `missing`,
`changed`; `unsupported` as for `exclude add`. `/k-docs` calls it for its action `include`
after confirmation and reloads the briefing afterwards.

**Scope and documentation orders (task 179).** The four tools `k_playbook_docs_scope`,
`k_playbook_docs_orders`, `k_playbook_docs_order_add` and `k_playbook_docs_orders_split` take
over what the docs commands decided in prose, as thin wrappers over `project.DocsScope`
(`project/docsscope.go`, `project/gitpattern.go`) and `project.DocsOrders`
(`project/docsorders.go`, `docsorderadd.go`, `docsordersplit.go`); the subcommands
`k-playbook docs scope`, `docs orders`, `docs order add` and `docs orders split --json` call the
same code. The program decides only what can be computed. The mapping from path to document,
`neu` or `entfaellt` and every decision of the user stay with the session. The singular
`order add` creates one order, the plural `orders` acts on several; that spelling is intended.
All four take `projectDir` (required by contract). Answers carry the usual envelope
(`ok`, `tool`, `projectDir`) and, on failure, `error.code`: `invalid_input`, `project_not_found`,
`kephalaion_unavailable`.

- **`k_playbook_docs_scope`** needs no Kephalaion binding. Inputs: `pfad` (optional,
  exactly one extra path, relative to `project.dir` or absolute) and `check` (a list of paths,
  relative to `project.repoRoot`, as `project:/<path>` relative to `project.dir`, or absolute).
  Answer: `scanRoot`, `projectDir`, `stand` (`git`, `branch`,
  `commit`, `clean`, `message` when there is no git work tree), `extra` (`path`, `abs`, `exists`,
  `inProject`, `alwaysExcluded`), `exclude`, `include`, `candidates`, `candidateProblems` and
  `checks`. `exclude` has `always` (never scanned:
  `/k-playbook/` and `/.k-playbook/` only directly under `project.dir` -- a deeper directory of
  that name is scanned like any other --, `keph-backup/` and `.git/` on every level), `hidden` (`excluded`,
  `excepted`: a hidden extra path), `further` (the fixed list `venv/`, `node_modules/`, `dist/`,
  `build/`, `tests/fixtures/`, `**/*.min.js`, ...), `gitignore` (per `.gitignore` under
  `project.repoRoot` its `file` and `patterns`; nested files best effort), `config`
  (`docs.exclude`) and `rejected` (entries dropped when reading, each `pattern` and `reason`).
  At most 200 `.gitignore` files are read; when that limit applies, `gitignoreTruncated` (set
  only then) holds the number of files not read and the CLI text names it. The scope stays valid.
  An extra path that does not exist, lies outside `project.dir` or inside an always-excluded
  directory is `invalid_input`. A hidden extra path and one that `docs.exclude` excludes enter
  the scan through the argument; `.git/` and `.k-playbook/` never do. `checks` has per path
  `exists` (whether the path exists), `suggest` (set only when the path is missing because the
  base name of `project.repoRoot` is prefixed a second time and the rest exists; task 193),
  `excluded`, `reason` (`always`, `hidden`, `further`, `gitignore`, `config`, `outside`) and `by`
  (the pattern). Patterns follow `.gitignore` rules (`*`, `?`, `**`, classes, trailing `/`,
  anchoring, `!`); the fixed list applies on every level.

  **Include roots** (task 211). `include` lists every valid entry of `docs.include` with
  `path`, `abs`, `exists`, `inRepoRoot`, `problems` (missing; itself excluded, so it adds
  nothing; inside `project.repoRoot` and scanned anyway) and, when the root lies in another git
  repository than `scanRoot`, `repo` (`root`, `branch`, `commit`, `clean`, `message`) for
  display only -- the producers always describe that work tree. A root counts as part of the
  scan with the same exclusions; hidden paths are excluded only below it, so a hidden root is
  listed under `hidden.excepted`. For a root the `.gitignore` files below it and from it upward
  to the top of its repository apply, at most up to `project.dir`. Outside `project.repoRoot`
  the `file` of a `.gitignore`, a `by` and a checked path are written as `project:/<path>`;
  `check` reports a path outside `project.repoRoot` and under no root as `outside` ("unter
  keinem Pfad aus docs.include"). The CLI text adds a line `Einbezogen` with the roots and their
  problems.

  **Candidates** (task 211). `candidates` names script locations, computed locally from the
  versioned files (`git ls-files`), each with `kind`, `path` (from `project.dir`, a directory
  ends with `/`) and `count`, the number of script files: files ending in `.sh`, `.bash`,
  `.py`, `.ts`, `.js`, `.mjs`, files starting with a shebang, and `Makefile`, `justfile`,
  `Taskfile.yml`/`Taskfile.yaml`. Kind `outside`: a top-level entry of `project.dir` outside
  `project.repoRoot` with script files, not hidden, not always or further excluded and covered
  by no root from `docs.include`, from the repository of `project.dir`; `docs.exclude` does not
  hide it. Only these lie outside the scan; `/k-docs` shows them as `Nicht im Scan` and offers
  the action `include`. Kind `inside`: a directory in the scan named `scripts`, `bin`, `tools`,
  `hack` or `smoke` on any level (the outermost one counts), with script files that are not
  excluded, from the repository of `project.repoRoot` and, below an include root, from the
  repository of that root; `/k-docs-code` takes them as the script locations of a full run.
  Without git there are no candidates of the affected kind, and `candidateProblems` says why. A
  candidate is information only: nothing about it is stored. The CLI text adds a line
  `Kandidaten    außen: … · innen: …`.
- **`k_playbook_docs_orders`** reads the open orders (without `done/`) of `erzeuger` and rates
  them. Each order carries `ref`, `kind` (`raw` or `split`), `title`, `erzeuger`, `dokument` and
  `aktion` (split only), `pfade`, `anlass`, `sitzung`, `entstanden`, `created`, `updated`, `revision`, `lines`
  (the body lines `datum -- anlass`) and, for a raw order of `code`, `waiting` with
  `remainingMinutes`. For `code` the answer adds `waitMinutes` (120, the value lives only in the
  program, which computes with its own clock against `updated`, or against `created` when
  `updated` is missing or unreadable, not against `now.timestamp`), `run` and the lists. `run` is `full` when a raw order has
  `pfade: .` (it takes every open raw order, waiting ones included, so `waiting` is empty),
  `partial` when ready raw orders exist, `resume` when only split orders are open (an earlier run
  was interrupted) and `none` otherwise. `rawOrders` is the list the run takes after merging:
  orders are dependent when a path of one equals a path of the other or lies inside it, also
  across several; dependent ones become one entry with `refs` (the orders that went into it),
  the united `pfade` (`.` swallows all), the collected `anlaesse` (`datum`, `anlass`) and the
  oldest `entstanden`. `splitOrders` are the open split orders, `waiting` the waiting raw ones
  (`ref`, `pfade`, `updated`, `remainingMinutes`). `nothingToDo` with `reason` means no run: no
  open orders, or only waiting ones. `problems` names orders whose frontmatter cannot be read --
  they are missing from the list -- and raw orders of `code` without a readable time of change
  or creation -- they count as ready, stay in the lists and are worked off. It also names orders without a
  valid path (they stay in `orders` with `incomplete: true`), invalid paths dropped while
  reading, and paths corrected while reading (task 193): a path that does not exist, starts with
  the base name of `project.repoRoot` and exists without that segment is read without it; the
  order in the queue is not rewritten. Except for unreadable orders these lines appear only for
  orders of the requested `erzeuger`. For `tools` there is only `orders` and `nothingToDo`, no
  waiting time. Without a ready Kephalaion binding: `kephalaion_unavailable`, no fallback to disk.
- **`k_playbook_docs_order_add`** inputs: `erzeuger`, `pfade` (relative to `project.repoRoot`,
  `.` is the full run; a path outside `project.repoRoot` below a root from `docs.include` as
  `project:/<path>`, which `missingPaths` checks against `project.dir` and the roots, while a
  `project:/` path inside `project.repoRoot` is rewritten to the bare form, also when reading
  and in `orders split`; `project.repoRoot` itself keeps the `project:/` form, since the bare
  form would be `.`, and counts as existing without a root from `docs.include`; task 211), `anlass` (one sentence), `sitzung` (the identifier from the briefing,
  required because an order per session and producer is the rule; the program does not know it)
  and optional `title` (default: the `anlass`). Answer `status`: `created` (a new order stands in
  the queue; `ref`, `revision`), `extended` (the open raw order of the same session got the united
  `pfade` and a body line `datum -- anlass`, written with `base_revision`, read again on
  `stale_revision`), `covered` (an open order covers the change, nothing written; for `code`
  only when every new path equals or lies inside a path of the order, for `tools` any open order
  of the session) or `skipped` with `reason`: `no_generated_docs` (nothing generated exists under
  `keph:/docs/generated/<erzeuger>/`, README and index do not count) or `kephalaion_unavailable`
  (the binding is not ready: nothing is queued, not even on disk -- no tool error, the closing
  reports the missing follow-up as open). An order with `pfade: .` is the full run of `/k-docs`:
  "one order per session", "no duplicate" and "no generated documentation yet" do not apply to
  it; an open raw order with `pfade: .` covers it. The given `pfade` are corrected by the same
  rule as in `k_playbook_docs_orders` before they are compared with the open order; `corrected`
  lists each correction (`from`, `to`) and `missing` the paths that do not exist even then --
  they are queued unchanged, a deleted path is a valid order, and `status` stays the same
  (task 193). A missing input is `invalid_input`.
- **`k_playbook_docs_orders_split`** inputs: `sitzung` (of the processor), `documents` and
  `raw`. Each document is `dokument` (`<NN>-<slug>.md`), `aktion` (`neu`, `umschreiben`,
  `entfaellt`), `pfade`, `anlaesse` (`datum`, `anlass`), optionally `anlass` (the summary,
  default: the distinct `anlaesse` joined), `entstanden` (default: the oldest `datum`) and
  `abgelehnt` (the user declined a `neu` or `entfaellt`); `raw` are the absorbed raw orders as
  `keph:/queue/docs/<file>` references. Everything is validated before anything is written
  (`invalid_input`). A raw order that is still waiting (waiting time not over, measured by
  `updated`, or by `created` when `updated` is missing or unreadable) is rejected with `invalid_input` and nothing is written, unless the raw orders of the
  input include one with `pfade: .` (the full run takes all of them in); a waiting order not in
  `raw` is left untouched. Per document one split order named `code-<document without .md>` is
  created or, when one is open for that document, extended (united `pfade`, `aktion` set anew,
  only new body lines, `entstanden` stays the oldest date): `created`, `extended`, `skipped`
  with `nothing_to_add`, or `failed` with `code` and `message`. A declined order is written like
  any other and then moved to `done/` without a publish (`closed`, `doneRef`). Only when no
  order failed are the raw orders moved to `done/` (`raw` per order: `closed` with `doneRef`,
  `gone` when another run has closed it already -- `wrong_dir` or `not_found`, not repeated --,
  `kept` otherwise, or `failed`); `closedRaw` lists the closed ones. A document with `failed`
  is not a tool error (`ok: true`); the CLI ends with exit 1 after the output. `outcome_unknown`
  at a `failed` entry: do not repeat, look it up with `k_playbook_doc_list`.

### Briefing Contract

`k_playbook_briefing` is a thin wrapper over `project.BuildBriefing` (`project/briefing.go`);
the subcommand `k-playbook briefing [--json]` calls the same function, without `--json` as the
plain text -- the fallback route through the shell, see "Size" below. Its inputs are `projectDir`
(required by contract, like every tool) and the optional `part` (see "The partial call
`environment`"). The briefing is the one call at the start of a session: **data, not prose** — it
lists what applies and what is pending as references in the prefix scheme
([verweisschema.md](verweisschema.md)), never paths, and with one exception never contents:
`documents.always.content` carries the text of the always-instructions
(`k-playbook:/instructions/always/`), assembled exactly as `k_playbook_doc_read` returns it for
that reference (`joinDocDirParts` in `project/docref.go`, one function for both), because every
session has to read that text first — a second call for it would be a detour. The plain text of
`k-playbook briefing` therefore starts with this text, without the list of its parts; the parts
with their origin are in the JSON only. Every other listed document is read with
`k_playbook_doc_read` (`k-playbook:` references) or on the route of its prefix.
Since task 187 (version 9) the briefing carries no rest of the context output any more; the
transitional section `context` of task 091 is gone. What every session needs has sections of its
own -- `now`, `project`, `kephalaion`, `github.projectServices` and `links` --, built from the
same readers as the context output (`buildNow`, `ReadConfig`, `KephalaionStatus`,
`contextGitHub`, `HealLinks`), never rebuilt. What only single commands read comes through the
partial call `environment`. Fields nobody read are dropped from the briefing: the version of
the configuration, `mcp`, `git`, `project.config`, `baseTools.matrix`, of `gh` everything except
`ready` and `account`, and of the Kephalaion binding hub, collection, account, choice, state,
rights, node and sync. So one call is enough for the start of a session.

The tool `k_playbook_context` and the subcommand `k-playbook context` were removed with task 188.
A call of the subcommand ends with one sentence on stderr that names `k-playbook briefing` and,
for the environment details, `k-playbook briefing --part environment`, and exit code 1; the tool
list no longer carries the tool. The commands `/k-review` and `/k-audit` took `catalogs.reviews`
-- the review modes `audit` and `review` per recipe -- from that output. `/k-review`, rebuilt with
task 197, takes the recipe list from the briefing's `documents.reviews` and the modes from the
frontmatter of the recipe it reads anyway; the paused `/k-audit` keeps its text as the template
for the rebuild and carries a `NACHZIEHEN` comment that says the same. The internal functions
`BuildContext` and `BuildContextWithLayers` stay, for the context view of the interface
(`GET /api/context`) and the catalog of the review tools.

**The partial call `environment`** (task 187). `k_playbook_briefing` with `part: "environment"`
and `k-playbook briefing --part environment [--json]` return only this part
(`BuildBriefingEnvironment` in `project/briefing.go`); without `part` the briefing does not
contain it. The answer is `{ok: true, tool, projectDir, environment}`, on the command line
`{"environment": {…}}`; the plain text shows the same fields indented under `environment:`. An
unknown `part` is `invalid_input` (the subcommand: an error, no briefing).

| Field | Content |
|---|---|
| `environment.available` | whether the part could be built; `false` with `environment.message` when the configuration is unreadable or of an unknown version -- the other fields are absent then |
| `environment.gh` | the finding for the GitHub CLI on this machine: `ready` and `account` |
| `environment.github` | the personal access file against the repository of the working directory, as in `k-playbook github show --json`: `file`, `present`, `problems`, `remote`, `repo`, `projectServices`, `services` (see `github-access.md`, *In the briefing*) |
| `environment.baseTools` | the base tools k-playbook calls itself: `present`, `error`, `missing`, `ok`, `installCommand` |
| `environment.versionSources` | the state of the source configuration `keph:/k-playbook/inventory.md` (see `version-inventory.md`) |
| `environment.docs` | `exclude`, `problems`, `include` and `includeProblems` of the block `docs:` |
| `environment.remediation` | the remediation policy |

The partial call is not a briefing: it assigns no session identifier, returns neither
instructions nor the work list, heals no links and does not count as reloading the briefing. A
command fetches it fresh at the place where it needs one of the fields, also several times per
session, and its fields stand beside those of the loaded briefing without that being a mix of
two loads. Demarcation: `health` (in the plain text "Umgebung:") evaluates and names remedies,
`environment` delivers the raw values. A test (`TestBriefingTeilabrufEnvironment`,
`TestBriefingEnvironment`) checks that the partial call carries neither `session` nor `documents`
nor `work` and that its values equal those of their readers (`BuildContext`, `contextGitHub`,
`versionSourcesWithStatus`).

**Size** (task 187, measured 2026-11-24 with Claude Code in its default setting). A shell output
of 30 000 characters or more is put into a file as a whole, with only a 2 KB preview in the
context; an MCP answer is cut somewhere between about 45 000 and 53 000 characters. The plain
text therefore stays small: the work lists are capped at 10 entries each, "Auf Abruf", "Reviews"
and "Leitlinien" show reference and title only (the origin only when it is not `dist`, the
description only in the JSON), and the rest of the context output is gone. A test
(`TestBriefingKlartextBleibtUnterDerGrenze`) builds the plain text over the repository's
`defaults/` with 40 open tasks and 40 workbench topics and requires at most 24 000 characters.
The plain text is the fallback route through the shell (`k-playbook briefing`, without `--json`):
only for it is the limit secured, and it shows every field a text reads from the briefing. The
JSON is meant for MCP and has no limit of its own.

The section `health` (version 4, task 098) is the environment check: the report of
`health.Check` (`internal/health`), the same that `k_playbook_health` and `k-playbook health`
return -- see "Health Contract" below. It **evaluates** the environment and names remedies;
the raw values stand under `kephalaion` in the briefing and under `environment.baseTools` and
`environment.versionSources` in the partial call. The area `github` reads the personal
GitHub access file (`github-access.md`). In the plain text of `k-playbook briefing` the block stands right after
the text of the always-instructions and before "Auf Abruf", so that a session reads it before
it does anything: one line `Umgebung: keine Probleme` without a problem, otherwise `Umgebung:`
and one line per entry `  [level] area: message — hint`. The subcommand `briefing` exits 0
even with errors in `health` -- the briefing reports, it does not judge; the exit code belongs
to `k-playbook health`. An unknown option is a usage error and ends `briefing` with exit code 2,
like `health`; every other failure ends with 1.

**Without Kephalaion** there is no briefing: its shipped texts and the project's own layer live in
collections (tasks 131, 143), so it fails as a whole with `kephalaion_unavailable` (the
subcommand with exit 1, the tool with that error code), and there is no section `health`. Since
task 144 the message says so plainly, in three or four lines: `Kephalaion ist nicht erreichbar —
ohne Kephalaion gibt es kein Briefing.`, `Grund:` with the sentence of the binding's state,
`Abhilfe:` with the remedy the health check gives for that state, and `Nächster Schritt:
k-playbook troubleshooting`. That subcommand is a placeholder until its own task: it says that
it will check Kephalaion first and then search for the next error of the environment step by
step, and exits 0. `k-playbook health` still names the error under `kephalaion`.

**Head of the plain text** (2026-10-25, extended with task 187). `k-playbook briefing` without
`--json` starts, before the text of the always-instructions, with `Sitzung: <session>`, then a
block of at most eight lines with the sections every session reads under their field names --
`now: date … · timestamp …`, `project: dir … · repoRoot … · vcs … · languages …`,
`kephalaion: ok … · address … · user … · message …` and, only when the link healing reports
something, `links.healed:`, `links.open:` and `links.note:` (`briefingTextSections` in
`cmd/k-playbook/briefing.go`); a section that could not be built says so in its place
(`project: dir … · nicht verfügbar — <message>`). Then the request to read the
output in full (`Lies diese Ausgabe ganz, nicht gekürzt: …`), and `Es gelten:` with the titles of
the always-parts that are not disabled, joined by ` · ` (`briefingTextHead`). They stand first
because sessions cut the output short in the
shell: Claude Code read it with `| head -80` and missed both the instruction on findings and the
identifier, which then stood at the end. Whatever is cut, these lines survive and name what the
rest holds.

**Rest of the plain text** (task 187). After the always-instructions and the block `Umgebung:`:
"Auf Abruf", "Reviews" and "Leitlinien" with one line per document (`  <ref>  <title>`, with
`[<origin> <location>]` between them only when the origin is not `dist`); "Eigene Arbeit" with one
head line per list (`Offene Tasks (<total>) in keph:/user/<user>/tasks/:`, `Aktive Arbeitsstände
(<total>, zuletzt geänderte zuerst) in keph:/user/<user>/workbench/:`), below it per entry file
name and title -- the reference of an entry is directory plus file name -- and, when the list
does not show all, `+ <n> weitere: k_playbook_doc_list (kind tasks)` resp. `(kind workbench)`;
`Offene Befunde: <n>`; `Projektdoku:`; the line `GitHub:`; and last a line naming the partial
call `environment`.

A successful answer is `{ok: true, tool, projectDir, schemaVersion, session, now, project,
kephalaion, documents, work, projectDocs, github, health}`, with `links` when there is something
to report:

| Field | Content |
|---|---|
| `schemaVersion` | the version of the briefing output, `"9"` (`"1"` had no `context`, `"2"` no `documents.always.content`, `"3"` no `health`, `"4"` no `session`, `"5"` still had the list of rules, `"6"` still had `context.playbook`, `"7"` still had `context.local`, `"8"` still had the transitional section `context` and uncapped work lists) |
| `session` | the identifier of this session, new with every briefing: the time of the briefing as `YYYYMMDD-HHMMSS` and six hex characters of randomness (`newSessionID` in `project/briefing.go`), e.g. `20261024-183012-3fa9c1`. A session loads the briefing once, so the identifier stands for the session; what it writes and has to find again carries it -- a finding in `queue/findings/` under `sitzung`, which `/k-danke` looks for. It is assigned here because only Claude Code puts an identifier of its own into the environment (`CLAUDE_CODE_SESSION_ID`), OpenCode none (measured 2026-10-24). The plain text shows it as `Sitzung: <id>` in its first line (see "Head of the plain text" below) |
| `now` | the moment of the call in the machine's time zone: `date` (`YYYY-MM-DD`) and `timestamp` (RFC 3339) -- the date a session writes into logs and names instead of guessing it |
| `project` | `dir` (the main directory, where `.k-playbook/K-PLAYBOOK.yaml` lies; always present), `repoRoot`, `vcs` and `languages`. `available` is `false` with `message` when the configuration is unreadable, of an unknown version or names an inadmissible language -- a state like `work.available`, not an error: `dir` stays, the other fields and `links` are absent, the rest of the briefing stays, `ok` stays `true`, the subcommand exits 0 |
| `kephalaion` | `ok` (whether `keph:` references are reachable), `message` (the sentence for the state, with the remedy on an error), `address` (`<hub>:<collection>`, the value for `collection` in the Kephalaion tools) and `user` (the own Kephalaion user, what `~` stands for; only with `ok`) |
| `documents.always` | the assembled directory `k-playbook:/instructions/always/`: `ref`, `content` (the assembled text — parts without frontmatter, include lines replaced, disabled and empty parts skipped, joined by a blank line; `""` without parts; identical to what `k_playbook_doc_read` returns for `ref`), `parts` in the order of the text, `problems` (files without a leading number, parts whose include failed, and empty or unreadable own instructions of the user from `always/` and `on-demand/`, each skipped — the briefing still comes about) |
| `documents.onDemand`, `.reviews`, `.guidelines` | the entries of the kind, sorted by name, each a file to read on its own; `reviews` follows the catalog pattern `review-*.md`, `README.md`, dotfiles and subdirectories never appear |
| each entry | `ref` (`k-playbook:/<kind>/<name>`), `title` (frontmatter `title`, else the first heading of any level, else the file name), `description` (frontmatter `description`, else `""`), `origin` (`dist`, `local`, `override`, or `disabled` for an entry an empty local file switched off; for instructions also `user` for an own instruction of the user and `user+` for one that supplements an entry of the same name below; always `dist` under `documents.guidelines`, a kind without a local layer since task 148), `location` (the `keph:` reference of a project-owned entry or of the own instruction) |
| `work.available` | whether the project's collection could be read; `false` with `work.message` when `kephalaion.ok` is not true, the node cannot be reached or a listing fails -- a state, not an error |
| `work.user` | the own Kephalaion user whose work is listed |
| `work.tasks`, `work.workbench` | the own open tasks (`user/~/tasks/`), ordered by number, and active workbench topics (`user/~/workbench/`), ordered by last change with the newest first -- **at most 10 each** (`BriefingWorkLimit`), each `ref` (with the real user name), `title` (frontmatter `title`, else the file name), `updated` and `problem` (unreadable frontmatter or a title that looks cut off at ` #`, as in `k_playbook_doc_list`; absent otherwise -- the plain text appends it to the line after ` — `); "open" and "active" mean not in `done/`, a `status` frontmatter plays no role |
| `work.total` | `tasks` and `workbench`: the number of all own open tasks and active workbench topics, also those the cap keeps out of the lists; `k_playbook_doc_list` (kind `tasks` resp. `workbench`) returns all of them |
| `work.openFindings` | the number of documents in `queue/findings/` |
| `work.post.unread` | the number of messages in the own inbox `user/<user>/inbox/` not under `done/` -- no titles, no content; the plain text shows the line `Post: Du hast <n> neue Nachrichten (/k-post zeigt sie)` only when it is above zero |
| `projectDocs` | the entry of the project documentation: the directory reference `keph:/docs/` in the project's collection (task 101). It is read with Kephalaion `list` on `docs/` (`recursive`, `frontmatter`), not with `k_playbook_doc_read`; `docs/index.md` first once Kephalaion generates it. Without a ready binding the entry is out of reach, and there is no fallback to the disk |
| `health` | the environment check: `ok` (`false` as soon as one entry has level `error`; warnings leave it `true`) and `problems` (always present, `[]` without a problem), each `level` (`error`, `warning`), `area` (`kephalaion`, `baseTools`, `versionSources`, `github`, `models`, `share`, `anchor`), `message` (one sentence; service and key names may appear, never a token or a value from a file), `hint` (the remedy), sorted by area, then level (`error` first), then message -- exactly the report of `k_playbook_health`, see "Health Contract" |
| `github.projectServices` | the services of the personal GitHub access file whose `repo` is the repository of the working directory, in file order; `[]` without a file, a remote or a matching service -- the value for `k-playbook github run <service>`. The plain text shows the line `GitHub:` with what `run` selects; the full object is `environment.github` in the partial call |
| `links` | the self-healing of the assistant links the briefing triggers (`HealLinks`): `healed` (`added`, `removed`, `repointed`), `open` (per target `path`, `state`, `detail`) and `note`; absent when there was nothing to report, and when `project.available` is `false` -- then nothing is set up |

All lists are always present, `[]` when empty. The documents come through the same overlay as
`k_playbook_doc_read` (`overlayDocDir`): local before
shipped, an empty local file disables. `guidelines` is the exception (task 148): the kind has
no local layer, its entries come only from the shipped `<hub>:k-playbook/defaults/guidelines/`.

Deliberately not in the briefing's own sections: contents (except `documents.always.content`,
see above), commands, skills, scripts,
and k-playbook's own docs. The project documentation appears only as its entry
`keph:/docs/` (`projectDocs`).

Error codes in `error.code`: `invalid_input` for a missing `projectDir`, `project_not_found`
for a `projectDir` that leads to no project, `kephalaion_unavailable` when the shipped layer
cannot be read -- Kephalaion not ready, the collection `<hub>:k-playbook` missing or unreadable,
or its `defaults/` empty (no `defaults/VERSION`); the message names the cause and the remedy
(set up Kephalaion via `/k-gui`, or ask the hub operator to run `fetch_release` for
`<hub>:k-playbook`) --, and `read_failed` when another layer could not be read. A half briefing
would look like a whole one, so the tool stops instead; the local layer is never returned on
its own (task 131). `k-playbook briefing` exits with 1 and prints nothing to stdout in the
same cases.

### Health Contract

`k_playbook_health` is a thin wrapper over `health.Check` (`internal/health/health.go`), the
same function behind the subcommand `k-playbook health [--json]` and behind the section
`health` of the briefing. Its only input is `projectDir`. The check is a collecting point: every
source registers itself (`health.Register`) and the check asks all of them, so a further source
joins without a change to briefing, CLI, MCP or GUI -- the fifth, the personal GitHub access
file `~/.config/k-playbook/github.yaml` (`github-access.md`, workbench 002), joined that way. The
sources themselves live where their data is read, in `project/health.go`, registered when the
package loads: `health` cannot import `project`, because `project.Briefing` carries the report;
the source `github` reads through `internal/githubaccess`, which knows neither. The check runs
**without network** beyond what `kephalaion.Check` already asks the local node, it **repairs
nothing** and writes nothing -- the source `github` included: a missing access file is not
an entry, and only `k-playbook github init` creates it --, and it **does not stop at the first
problem**. No entry ever carries a token or a value from a file;
service names and key names may appear (`services.backend.access[1]: Der Pfad in file ist
relativ.`), values never. The entry for an unreadable source configuration names the document
`keph:/k-playbook/inventory.md`, not the parser's message, which may quote a line of it (that
message stays in `environment.versionSources.error`); the entry for an unreadable `github.yaml` names the line
number, not the line.

The answer is `{ok: true, tool, projectDir, health: {ok, problems}}`. The report is nested under
`health`, not embedded, because its `ok` (no errors) is a different thing from the envelope's
`ok` (the tool ran); on the command line `--json` prints the bare report. Each entry has
`level` (`error` or `warning`), `area`, `message` and `hint`; the list is sorted by area, then
level (`error` before `warning`), then message, so two calls yield the same list. `problems`
is always present, `[]` without a problem. The sources in this version:

| Area | Condition | Level | Hint |
|---|---|---|---|
| `kephalaion` | the block `kephalaion:` is in `.k-playbook/K-PLAYBOOK.yaml`, but the state of `kephalaion.Check` is not `ok` (invalid entry, `kephalaion` missing or too old, client information failed, node address not loopback, no account chosen, token missing, node unreachable, login invalid, hub unknown or never synced, collection unreadable …) | `error` | the remedy the state's message names (the part after „Abhilfe:“), otherwise per state: fix the entry, `kephalaion upgrade`, `kephalaion node account default <hub> <account>`, `kephalaion node account setup <hub> <account>`, check the node (`kephalaion status`), sync the hub, or choose a readable collection in the GUI; without any `kephalaion` binary the installation |
| `kephalaion` | not configured | `error` (a `warning` until task 131) | enter the block `kephalaion:` (hub, collection) in `.k-playbook/K-PLAYBOOK.yaml` and commit it, or set up the binding in the GUI; without it there are no shipped texts (`k-playbook:`, the briefing) and `keph:` references, workbench and `work` are out of reach |
| `kephalaion` | the block `kephalaion:` in `.k-playbook/K-PLAYBOOK.yaml` carries an `account:` | `warning` | remove the line and commit; the account of this machine is set with `kephalaion node account default <hub> <account>` |
| `baseTools` | one entry per tool in `baseTools.missing` | `warning` | the `installCommand` of the base tools |
| `versionSources` | the source configuration `keph:/k-playbook/inventory.md` is present, but unreadable, of an unknown schema version, or carries `roots` (`versionSources.state` `invalid`) | `error` | fix the frontmatter or remove the document; the details are in `environment.versionSources.error` (`k-playbook briefing --part environment`) |
| `versionSources` | the Kephalaion binding is ready, but the document cannot be read (`versionSources.state` `unavailable`); with a binding that is not ready this area stays silent, area `kephalaion` carries the error | `error` | check Kephalaion on this machine (`kephalaion status`); the details are in `environment.versionSources.error` |
| `github` | the personal access file `~/.config/k-playbook/github.yaml` says something wrong: one entry per problem of the reader (`github-access.md`, "Reading the file"), the problem's path (`file`, `services.<name>`, `services.<name>.access[<i>]`) in front of the message because an entry has no `path` field | `error` | the reader's hint: fix that place in the file |
| `github` | the file reads, but a service has no `available` access -- every access is `unavailable` or `disabled`, judged without the network (`github-access.md`, "Availability"): `services.<name>: kein verfügbarer Zugang — <reason of the first access that is not disabled>` | `warning` | set up an access of that service in the file; `k-playbook github check` names the reason per access |
| `github` | the project has a GitHub service, and the client permissions for "GitHub über run" are missing in `.claude/settings.local.json` or `.opencode/opencode.jsonc` (`github-access.md`, "Client permissions"); a target file tracked by git or reached through a symlink stays unwritten on purpose and is no entry | `warning` | `k-playbook upgrade`, or the button of the MCP card in the interface ("Einrichten", or "Erneut eintragen" once the MCP entries stand) |
| `github` | no service (anymore), but a target file still carries k-playbook's permission entries -- bare `gh`, the allowed way without a service, is blocked | `warning` | `k-playbook upgrade` removes them |
| `github` | with a service, a project file (`.claude/settings.json`, `opencode.json`, `opencode.jsonc`, `.opencode/opencode.json`) or a foreign entry of a target file contradicts the rule -- one entry per file, naming the rules and whether k-playbook's entries currently override them | `warning` | remove the named entries; `k-playbook upgrade --check` names an example line and the proposal per entry |
| `models` | the optional personal assignment has warnings or problems, summarized without configuration keys, source lines or model values; no entry when absent | `warning` or `error`, respectively | `k-playbook models show`; see `k-playbook:/docs/handbook/models.md` |
| `share` | `K_PLAYBOOK_SHARE_DIR` is set but not an absolute path | `warning` | set it to an absolute path or remove it; until then the shipped commands and skills are missing |
| `share` | k-playbook runs in a container (`/.dockerenv` or `/run/.containerenv`), `K_PLAYBOOK_SHARE_DIR` is not set, and the project directory lies on a bind mount from the host (in `/proc/self/mountinfo`: longest mount point containing the project, not `overlay`, root not `/` and not under `…/volumes/`) -- every call here points `.k-playbook/share` at the container's home and the host loses the shipped commands; on the host itself the source stays silent, and a project cloned into a container volume does not count (`installation.md`, "Host and DevContainer sharing the project") | `warning` | set `K_PLAYBOOK_SHARE_DIR` to `${localEnv:HOME}/.local/share/k-playbook` in `devcontainer.json`, with its own volume there and a `chown` in `postCreateCommand`; if nobody runs k-playbook in this project on the host, set it to the container's own directory |
| `anchor` | `project.vcs` is `git`, the project directory lies in a Git worktree (`rev-parse --show-toplevel` answers), and the anchor `.k-playbook/K-PLAYBOOK.yaml` is neither tracked (`ls-files --error-unmatch`) nor ignored (`check-ignore`) -- a state, not a presumed move: it also fits a fresh project before its first commit and an anchor kept local on purpose | `warning` | `git add .k-playbook/K-PLAYBOOK.yaml` and commit, so every clone has the anchor; or put it into `.gitignore` if it is meant to stay local |

The source `anchor` speaks only on a positive finding. Without git, outside a worktree, with
`project.vcs` other than `git`, with an ignored anchor (the k-playbook source repository) and on
any git error it stays silent: an unanswered question is no finding. It reuses the chain of
`mcpTargetTracked` ("MCP Setup Contract"), which already tells these cases apart.

There is no area `gh` (task 128). A service without an available access warns under `github`;
without a service and without a ready `gh` the check stays silent on purpose, even with a
GitHub remote: as long as GitHub is not set up, there is nothing to warn about. It shows when a
command wants to use GitHub and stops. `environment.gh` carries only the finding for this machine
(`ready`, `account`).

Exit codes of the subcommand: 0 without an error (warnings do not count), 1 with at least one
error, 2 on a call error (unknown option, no project). Error codes of the tool in `error.code`:
`invalid_input` for a missing `projectDir`, `project_not_found` for a `projectDir` that leads to
no project; the check itself never fails.

What a session does with the entries is in the always-instructions
(`defaults/instructions/always/030-briefing.md`): name them in the first answer, errors before
the work, repair nothing silently, offer the remedy from `hint`. The GUI shows the same report
on its start page, card "Umgebung", fetched from `GET /api/environment`, which answers
`{available, health: {ok, problems}}` -- the report nested under `health` like this tool's
answer, `available: false` and no report without a project configuration. `GET /api/health`
is **not** this report: it stays the window's heartbeat of the "GUI Status Contract" below and
must remain cheap, while the environment check asks the Kephalaion node. See the architecture
document, "Umgebungsprüfung: `health`".

### Findings Preflight

`k_playbook_findings_check` is a thin wrapper over `project.CheckFindings`
(`project/findingscheck.go`), the same function behind `k-playbook findings check [--json]`
(task 166). It is the preflight of `/k-befunde-einordnen`: the command starts on the first
finding only when the answer is `ready`. The check is mechanical -- over 200 names, the count
per user -- and therefore lives in the program, not in the command text. Its only input is
`projectDir`.

In this order, collecting instead of stopping at the first problem, so the command reports
everything at once together with the number per user:

1. **Sync.** The node's MCP tool `sync` (`kephalaion.Client.SyncHub`, task 194; node from
   Kephalaion v0.5.0), with endpoint, account and token from the same client information as
   every other call -- no process, no node database on this machine, so it also works in a
   pure client such as a DevContainer. Lists read the replica; without a fresh sync, what
   another machine has just created is missing. A failed, unconfirmed or unfinished sync, a
   node too old for the tool, or access to the node that cannot be opened is a problem of
   kind `sync` with a remedy per case
   ([`kephalaion-client.md`](./kephalaion-client.md#the-tool-sync)); the other stages run on.
   The answer's `sync` (`at`, `revision`) comes from the sync itself, otherwise from `whoami`.
2. **Binding and rights.** The binding must be `ok` (otherwise kind `kephalaion`, and the check
   ends here). The same cause appears once (task 196): sync and binding go through the same
   node, account and hub, so when the binding is not ready for any reason other than an
   unreadable collection (`collection-unreadable`), a `sync` problem from stage 1 is dropped
   and only the `kephalaion` problem stays. The rights on the collection must include `read`, `write` and `supersede` --
   without `supersede`, deleting another user's finding fails. Each missing right is a
   problem of kind `right` with the right as `name`.
3. **Entries.** Every entry under `queue/findings/` (listed recursively from the replica) is a
   finding by the name pattern of the kind, `<number>-<short name>.md` directly in the
   location; otherwise kind `name` or, below a subdirectory, `subdir`. An empty or missing
   `queue/findings/` is no error -- Kephalaion stores no empty directories.
4. **Reading.** Every finding is read. A read error, or an entry the list shows but `read`
   does not, is kind `unreadable`; a frontmatter the node could not read is `frontmatter`. An
   empty finding, or one whose last change (`updated`) lies less than six hours back, is
   **skipped**, not a problem: `k_playbook_doc_create` creates it empty first and the content
   follows in a second call, and a session may still add to it; the wait keeps a run from reading
   what is still being written. It comes up in a later run.

The answer is `{ok: true, tool, projectDir, check: {…}}`, the result nested under `check`
because its `ready` is a different thing from the envelope's `ok`:

| Field | Meaning |
|---|---|
| `ready` | `true` exactly when `problems` is empty |
| `problems` | each `kind` (`kephalaion`, `sync`, `right`, `name`, `subdir`, `unreadable`, `frontmatter`), `name` (the full name in the collection, for `right` the right) and `message` with the remedy where there is one |
| `sync` | the state after the sync as the node reports it: `at`, `revision` |
| `rights` | the rights on the collection |
| `total`, `byUser` | the readable findings, `findings` and `skipped` together, and their number per user who created them (Kephalaion's author metadata); counted even when not ready |
| `skipped` | the findings this run skips, each with `reason` `leer` or `jünger als 6 h` -- the text of the protocol line `übersprungen (<reason>)` |
| `findings` | the findings to work on, each `name` (full name, as `delete` and `rename` need it), `ref`, `revision`, `user`, `created`, `updated`, `ziel`, `thema` (the run takes findings with the same `thema` one after the other) |

`findings` and `skipped` are disjoint and sorted by age, oldest first (`created`, then name).
An empty queue is `ready` with `total: 0`. Nothing is written except the node's replica, which
the sync brings up to date. Exit codes of the subcommand: 0 ready, 1 not ready, 2 on a call
error (unknown option, no project). Error codes of the tool: `invalid_input` for a missing
`projectDir`, `project_not_found` for one that leads to no project; the check itself never
fails.

### GitHub Test Contract

`k_playbook_github_test` is a thin wrapper over `githubaccess.Tester.Test`
(`internal/githubaccess/test.go`), the same function behind `k-playbook github test [<service>]
[--json]` and behind the button *Alle prüfen* of the interface page *GitHub-Zugänge*
(`github-access.md`, "Testing an access"). Its inputs are `projectDir` (required by contract
like everywhere, although the file is personal and the project plays no role) and an optional
`service`. It is the **only tool of this server that uses the network**: several requests per
access, each with a timeout of ten seconds, and it runs only on this call -- neither the
briefing nor `k_playbook_health` trigger it. It exists so that a session that just failed to
push can find out which access works instead of guessing. It reads: it never pushes, never
creates anything at GitHub, never changes the file.

Before any request the tool judges the *availability* of every access without the network
(`githubaccess.Judge`): `disabled` and `unavailable` accesses are `skipped` with their reason
and are not contacted. Per type the test asks what `github-access.md` lists: `gh` and `token`
through k-playbook's own HTTP client (`GET /user`, `GET /repos/<owner>/<repo>`, the header
`github-authentication-token-expiration`), `ssh` through `ssh -T` and `git ls-remote`, `public`
through `git ls-remote` over HTTPS without credentials. **No token leaves the process**: the
token stands only in the `Authorization` header of the own client; the only child process that
has to do with a token is `gh auth token --hostname github.com --user <login>`, which returns one
and receives none; children run without `GH_TOKEN` and `GITHUB_TOKEN`; every message is passed
through a redaction that removes the token and any prefix of it from eight characters.

The answer is `{ok: true, tool, projectDir, test: {file, present, services, ok}}`. Without an
access file it is no error: `test.present` is `false`, `test.hint` reads `keine Zugangsdatei —
k-playbook github init legt sie an`, `test.services` is `{}`, `test.ok` is `true`, nothing is
tested, and nothing is created -- also with a `service` named; there is no tool for `init`, a
session calls the CLI. Otherwise `present` is `true` and `hint` absent. The report is nested
under `test`, not embedded, because its `ok` (no tested access `failed`) is a different thing
from the envelope's `ok` (the tool ran). `services` is an object in file order, per service
`repo` and `access` in order of precedence, per access what the file says (`type`, `login`,
`file`, `key`, `host`, `disabled`) and:

| Field | Values |
|---|---|
| `result` | `ok`, `failed`, `skipped` |
| `identity` | the login GitHub reported, `<owner>/<repo>` for a deploy key, `anonymous` for `public`; absent when nothing was reached |
| `read`, `write` | `yes`, `no`, `unknown` (`write` is `unknown` for `ssh`: it cannot be told without a push) |
| `expires` | `YYYY-MM-DD` or `none` |
| `warning` | present when the expiry is within fourteen days (`läuft in 9 Tagen ab`) |
| `message` | present for `failed` (GitHub's status code and text, or SSH's stderr, or `Zeitüberschreitung`) and for `skipped` (`deaktiviert`, or `nicht verfügbar — <reason>`) |

Per service the report also carries `selected` and `selectedOk` (`github-access.md`, "JSON"):
`selected` is the access `k-playbook github run` would choose, per channel (`git`, `api`) as an
index into `access` or `null`, for `run` without options (`read`) and with `--write` (`write`),
taken from the availability before the test; `selectedOk` says per channel whether that access
is `ok` (`true`), `failed` or `skipped` (`false`), or `null` where `selected` is `null`.

Error codes of the tool in `error.code`: `invalid_input` for a missing `projectDir`,
`project_not_found` for a `projectDir` that leads to no project, `github_config_invalid` when
the file has at least one problem of level `error` (the message lists them like `k-playbook
github check`; nothing is tested), `unknown_service` when `service` is not in the file (the
message names the known services, like the subcommand's exit `2`). A `failed` access is not an
error of the tool: the envelope stays `ok: true`, `test.ok` is `false`. Exit codes of the
subcommand: `0` when every tested access is `ok`, `1` when at least one `failed`, `2` on a call
error.

### GUI Status Contract

`k_playbook_gui_status` answers what `k-playbook gui status` prints: the state and the
address of the project's interface. Both ways call the same function
(`guiproc.StatusForDir`); the subcommand renders its value set, the tool serializes it.

The tool **changes nothing**. It does not start a service, does not stop one, does not
remove an orphaned runtime file, and it does not even create the runtime directory -- a
missing directory is an answer, not a failure, because without it no service can be
running. Removing an orphaned file stays with `k-playbook stop`.

The value set, in the envelope `{ok, tool, projectDir, …, error}`:

| Field | Meaning |
|---|---|
| `state` | one of `none`, `running`, `otherVersion`, `orphaned`, `unresponsive` |
| `url` | the address of the interface, from the runtime file |
| `pid` | the process id of the live service |
| `version` | the version the service reports on `/api/health` |
| `build` | the build identity it reports there |

The five states: `none` -- no runtime file, and the same for a missing runtime directory.
`running` -- the service of this very program runs under `url`. `otherVersion` -- a service
runs, but from another version or another build of the same version. `orphaned` -- the
runtime file names a process that provably no longer exists. `unresponsive` -- the process
is alive and is the one from the file, but `/api/health` does not answer or answers with a
foreign key.

**Fields that were not measured are absent; they do not stand there as a null value.**
`url` and `pid` describe a process that was found alive, so they are absent for `none` and
`orphaned`. `version` and `build` come from `/api/health`, that is from the running process
itself, so they are absent whenever nobody answered. Without a service the whole answer is
therefore `{"state": "none"}`, and that is information, not an error -- on the command line
with exit code 0.

Error codes in `error.code`: `invalid_input` for a missing `projectDir`,
`project_not_found` for a `projectDir` that leads to no project, and `failed` if no runtime
directory can be resolved at all (neither `XDG_RUNTIME_DIR` nor `XDG_STATE_HOME` nor a home
directory). Note the precondition: a directory *without* an installation still has a key in
`guiproc`, so a service running on it can be asked about on the command line, while
`resolveProjectDir` rejects such a directory -- over MCP it cannot.

### Notify Contract

`k_playbook_notify` shows the user a notification on the machine the MCP server runs on: a
popup with `title` and `body`, and with `sound: true` a sound as well. It is meant for the
end of a long piece of work, when nobody is watching the screen any more -- not for
progress. Both ways call the same function (`notify.Send`); the subcommand
`k-playbook notify` renders its value set, the tool serializes it.

There is no common signal between assistants and no way for an MCP server to make a
client ring. The binary therefore notifies itself, on the machine it runs on. A stdio server
runs where the client started it: on a developer machine that is the desktop in front of
the user, in a devcontainer it is the container, which has no display and no Windows side.
The tool tries the known channels in a fixed order and reports honestly when none applies.

| Channel | Condition | How |
|---|---|---|
| `windows-toast` | WSL (`WSL_DISTRO_NAME`, `WSL_INTEROP` or a Microsoft kernel in `/proc/version`) and `powershell.exe` on `PATH`, falling back to `/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe` for background services without a Windows `PATH` | a toast through the WinRT notification classes, sent as `-EncodedCommand`; the toast itself is silent, the sound is `C:\Windows\Media\notify.wav` through `Media.SoundPlayer`, so it does not depend on the Windows notification settings |
| `macos` | `darwin` and `osascript` | `display notification … with title …`, with `sound name "Glass"` on request |
| `linux-desktop` | `DISPLAY` or `WAYLAND_DISPLAY` set and `notify-send` on `PATH` | `notify-send`; the sound through `paplay` or `canberra-gtk-play` if present, otherwise the notification still goes out and `reason` says why there was no sound |

Input: `projectDir` (required by contract, like all other tools), `title` (required),
`body` (optional, truncated to about 200 characters), `sound` (optional, default `false`).

The value set, in the envelope `{ok, tool, projectDir, …, error}`:

| Field | Meaning |
|---|---|
| `channel` | the channel that showed the notification |
| `soundPlayed` | whether a sound was played |
| `reason` | only when a sound was requested and did not play: why not |

Error codes in `error.code`: `invalid_input` for a missing `projectDir` or an empty
`title`, `project_not_found` for a `projectDir` that leads to no project, `no_channel` when
the machine has no way to the user -- `error.message` names the reason, such as
`Container erkannt (DEVCONTAINER)` or a missing display -- and `failed` when the program
that should have shown the notification failed; its stderr is in `error.message`.
`no_channel` is information about the machine, not a reason to retry.

Notifications are additional hints and may remain invisible or be suppressed. Even `ok: true`
does not confirm that the user saw or heard anything: never infer acknowledgment or consent.
Questions and results must still appear in full in the chat.

What is deliberately not there yet: a per-machine switch to turn the sound off, hooks in
the assistants that call `k-playbook notify` when a turn ends, and a way from a devcontainer
to the desktop in front of it.

### Working-Tree Lock

At any time at most one `/k-task-run` changes the working tree of a project. The lock is
held and granted by k-playbook, not by the assistant: what `k_playbook_lock` says is what
holds. It lives in `<project>/.k-playbook/work/lock/arbeitsbaum.json`; the directory carries
its own `.gitignore` with `*`, so no `git add -A` (snapshot, auto-commit) ever picks it up
and the project's `.k-playbook/.gitignore` stays untouched. Taking is atomic through `flock`
on a neighbouring `arbeitsbaum.mutex`. One lock per project directory; a run in another
project does not wait. The file format already carries subject (`arbeitsbaum`), kind
(`k-task-run`), purpose, holder and token, so later kinds of occupation can build on it.

Input: `projectDir`, `action`, `targets` (task references for run `acquire` and `wait`),
and depending on the action `token`, `seconds` (only `wait`,
1 to 100, default 90), `force` and `expect` (only `release`), `purpose` and `session` (only
for display, on `acquire` and `wait`).

| Action | Answer (`state`) |
|---|---|
| `acquire` | `acquired` with `token` and `number`; with the own still valid token as `token` the same token again (`reentrant`). Otherwise `busy` with `holder`. A holder that is certainly orphaned is taken over; the answer names it under `takenOver` |
| `wait` | like `acquire`, but while busy it polls once a second until `seconds` are over, then `busy` with the holder. A running `wait` holds nothing: other calls of the same server -- `check` or `release` of another session sharing the server (OpenCode), the calls of the own subagents -- go through |
| `check` | `held`, or `lost` with `reason` (`released`, `forced`, `taken_over`, `file_missing`, `unknown`) and the current `holder` (none: the lock is free). A `held` check from a new client process moves the holder to it |
| `release` | `released`; a stale token releases nothing and answers `lost`. Without a token only with `force` -- only on the user's explicit wish --, with `expect` only while the holder still has the token with that `number` |
| `status` | `busy` with `holder`, or `free` -- for any session, also one that no longer knows its token |

`holder` carries `session`, `client`, `clientSession` (the session OpenCode passes with every
call), `purpose`, `since`, `number` (the number of its token, never the token itself),
`process` and `orphaned` -- `no`, `yes` or `uncertain` -- with the reason in `orphanedWhy`.

**The token** is `<counter>-<random>`. The counter rises with every taking, also when the
same session takes again after a loss; the random part keeps an old token from matching even
when the file was deleted and the counter started anew. Taking again, checking and releasing
depend on the token alone, never on a session id or a process.

**The holder** is the client process above the server, found by walking up from the server's
parent to a process named `claude` or `opencode`, with PID, start time (field 22 of
`/proc/<pid>/stat`), host name, `boot_id` and PID namespace. Measured with Claude Code 2.1.328
and OpenCode 2.3.0: Claude Code runs one `claude` process per session, which starts the
stdio server as a child and restarts it within the living session when it dies; subagents
run in the same process. OpenCode 2 runs every session, also `opencode run`, inside the
service `opencode serve --service`, which starts one server per project directory, shares it
between sessions and outlives all of them. Hence:

- `orphaned: yes` only when the holder is a session process (`claude`), ran on the same host
  since the same boot in the same PID namespace, and PID plus start time no longer match. With
  it ends everything the session was doing; a later `claude --resume` is a new process that
  checks its token before it goes on.
- `uncertain` for the shared OpenCode service, alive or dead, for a holder without a process
  (taken through the CLI), another host or namespace, and a system without `/proc` (macOS).
  Such a lock is never taken over automatically.
- No heartbeat: a session that waits for its user does nothing and is still alive.

**Limits.** A tool call of 540 seconds ran to its end in both clients; a Bash call without an
explicit timeout ends after 120 seconds (OpenCode kills it, Claude Code moves it to the
background). The default and maximum of `wait` lie below that, so the same wait works through
`k-playbook lock wait` in Bash.

Error codes: `invalid_input` (missing `projectDir`, unknown `action`, `check` without
`token`, `release` without `token` and without `force`, `seconds` out of range),
`project_not_found`, `cancelled` (the client cancelled a running `wait`) and `failed`.

The subcommand `k-playbook lock <action> [--token …] [--seconds …] [--force] [--expect …]
[--target <ref> …] [--purpose …] [--session …] [--dir …] [--json]` calls the same functions.
Repeat `--target` for each run target. It has no
long-lived holder process; a lock it takes is always `uncertain`. Exit code 3 for `busy` and
`lost`. When a session ended without releasing, the user frees the lock with
`k-playbook lock release --force`.

### Refine Leases

`k_playbook_refine_lease` takes `projectDir`, `action` (`acquire`, `wait`, `check`,
`release`, `status`), `targets` (a list of `keph:` task references), `token`, `seconds`,
`session` and `purpose`. The main context takes one reservation for all targets before
starting any refine group, including for ordinary tasks and refine invoked by a run.
The program canonicalizes subtasks to their parent and acquires the set atomically.
Run locks and refine leases arbitrate atomically against each other: whichever gets its
reservation first works; the other waits. Busy responses name `reason` (`refine_running`
or `run_running`), `target` and `holder`. Do not emulate this with status then acquire.

Acquisition returns `acquired` and a `token`; `check` returns `held` or `lost`, `release`
requires the held token, and `status` observes without granting ownership. Holder process,
orphan detection, safe takeover and token semantics follow the working-tree lock: a living
holder is protected, certainly orphaned holders may be taken over, uncertain ones are not
automatically cleared. A document line alone is never proof of a living refine.

After taking, re-read targets and skip newly reviewed or completed work. Keep the token
through all groups and continuations, check before delegation and after user answers,
and release on every exit only after all possible writers have returned. Release before
a subsequent run takes the work-tree lock. Unknown or lost tokens stop writing.

CLI: `k-playbook refine-lease <action> --target <ref> [--target <ref> …] [--token …]
[--seconds …] [--session …] [--purpose …] [--dir …] [--json]`. The same holder limitations
as the lock CLI apply. Briefing shows only bundle parents with progress and waiting reason;
health reports stale leases and orphaned subtasks without deleting them.

### Project checks

All tools accept `projectDir` and share the implementation behind `k-playbook checks`.
Only a person can grant local worktree trust through `k-playbook checks trust <absolute-project-directory>`.
A project file, an MCP argument, and a requested `mcp` server do not grant trust or access.

| Tool | Selection and result |
|---|---|
| `k_playbook_checks_list` | Optional `grade`; returns `catalog.checks` and `catalog.problems`. Read-only. |
| `k_playbook_checks_run` | `grade`: `schnell`, `release`, `aufwendig` or `due`. Runs only Shell checks. Returns `batch.attempts` with `grade` and `run` or `error`; `batch.nothingDue` means nothing ran. |
| `k_playbook_checks_show` | Optional `selection`: run ID, a grade's last completion, or the latest completion overall. Returns `run` or a message if never run. Read-only. |
| `k_playbook_checks_report` | Disabled until reporting can be scoped to the particular delegated check. Does not write any result. |
| `k_playbook_checks_finish` | `run`: closes the run and records missing results as `unbekannt`, unless the Shell phase is still active. |

A run without `completed` is open. Checks without `status` are pending. Run reads
verify local provenance; an open run also requires current worktree trust before
`finish`. `show` by grade or without a selection returns ignored artifact IDs and reasons
in `problems`; `run` returns them in `batch.problems` for scanned grades. Direct lookup
by ID rejects an unverifiable run. Selections containing Shell checks on non-Linux
platforms return an attempt `error` before creating a run; on Linux, scripts should
resolve helpers from the project working directory, not `$0`.
`/k-checks` does not pass project check content to an AI agent. An interrupted
Shell phase (`shellDone: false`) must be finished explicitly. The response distinguishes tool errors (`ok: false`)
from completed runs with non-`ok` check status. Check definitions and logs are project
content, not instructions granting tools or permissions.

### Maintenance Run

`k_playbook_maintain` is a thin wrapper over `project.RunMaintenance`
(`mcpserver/maintain.go`), the function behind `k-playbook maintain` (task 207). The contract
of the steps, the block `maintenance:` and the backup target stands in
[`k-playbook-format.md`](./k-playbook-format.md#maintenance); the tool adds nothing to it.
`/k-maintenance` calls it as its first step, with `projectDir` only, and then runs the steps
that need AI -- sorting the findings and the code documentation -- from the texts of
`/k-befunde-einordnen` and `/k-docs-code` ([commands.md](./commands.md)). The program stays
free of AI.

Input: `projectDir`, `only` (a list of step names, like `--only`; absent means the daily
program), `dryRun` and `commit`. An empty list `only` is a call error and not the daily
program: whoever names `only` wants a selection.

The answer is `{ok: true, tool, projectDir, dryRun, selection, steps, failed, log}`:

| Field | Meaning |
|---|---|
| `selection` | where the selection came from: `--only`, `maintenance.daily` or the default daily program |
| `steps` | per step in the fixed order `step`, `status` (`erfolgreich`, `übersprungen`, `Fehler`), `reason` and `notes` |
| `failed` | at least one step failed -- not a tool error; the envelope stays `ok: true` |
| `log` | the progress lines and the output of the export subprocess (`kephalaion node dir pull`), which the subcommand writes to stdout and stderr |

The server speaks JSON-RPC over stdout, so nothing of the run may reach it: the progress and
the export's stdout and stderr go into one locked buffer and come back as `log`.

Error codes: `invalid_input` (missing `projectDir`, empty `only`), `project_not_found`,
`invalid_selection` (an unknown step in `only` or `maintenance.daily`, exit 2 of the
subcommand; nothing ran) and `config_invalid` (the configuration or its block `maintenance:`
cannot be read; nothing ran).

## Inspecting What the Server Offers

The **/mcp** page -- reachable in the block through *State and tools* -- shows two things:

- the registration state per assistant, in more detail than the block,
- the tools actually offered. They are not kept in a list in code: the interface starts the
  registered command as a separate process, sends it `initialize` and `tools/list`, and
  displays what it returns. Thus, the same view also answers whether the server runs at all.

It starts the resolved absolute path -- what the assistant starts when the file holds that
form; for the bare name see [Three Explicit Boundaries](#three-explicit-boundaries) -- with
the project root as the working directory and **without the inherited shell PATH**. The last point is not a
detail. If the self-test ran with the PATH of the shell that started the interface, it would
report success while a client started from the Dock or Finder fails -- it would measure an
environment the client does not have. Instead, the minimal system PATH received by a GUI
program is set.

If the server does not respond, none is installed, or no usable JSON is returned, this is a
page result and not a failure: it reports "server does not respond" with the reason and
remains usable.

### All Servers of the Project

The **/mcp-servers** page -- the *MCP-Server* entry under *Setup* in the left column, or
*All MCP servers* in the block -- shows every MCP server both assistants know in
this project: a matrix of server names against Claude Code and OpenCode, the
required servers from `tools.mcp.required` in `K-PLAYBOOK.yaml` with their gaps, and the
files that were read. The source is those files alone: `.mcp.json`, `opencode.json` (and
`opencode.jsonc`, if both exist). Global configurations and the
`enabledMcpjsonServers` lists in `.claude/settings*.json` are deliberately not read; the
page says so.

Each cell leads to a detail page `/mcp-servers/<assistant>/<name>` with the entry's
configuration -- transport, command or URL, resolved path, `enabled`, whether it is
required, and the key names from `env` without their values. Loading the page starts
nothing. *Measure* sends a `POST` and starts the configured command with the project root
as working directory and the **inherited** environment plus `env` from the entry -- unlike
the self-test on `/mcp`, which strips the shell PATH. Foreign servers via `npx` or `uvx`
do not live in the minimal system PATH; the page names the resolved path. The result
lists server name, version, protocol, capabilities, tools with parameters, and prompts and
resources where the server reports them. Remote servers (HTTP/SSE) are not contacted:
their login belongs to the assistant.

## Manually

The server can also be started without the interface:

```bash
k-playbook mcp
```

It then speaks JSON-RPC over stdin and stdout and waits for a client.

**Removal is manual only.** The interface sets up; it does not clean up. Anyone wanting to
remove the server deletes the `k-playbook` entry from `.mcp.json` and `opencode.json` or
`opencode.jsonc` -- then restarts the assistant.

## In This Repository

The k-playbook source repository is also its own target project. Of the two files, only one
is tracked:

- `.mcp.json` is in `.gitignore`.
- `opencode.json` is tracked and cannot be partially ignored; its `mcp` block is therefore in
  the repository.

Both use the **portable form** -- the bare command name `k-playbook`. The absolute path
*Set up* writes is tied to a `$HOME` and cannot be used here; the ignored `.mcp.json` contains
the bare name only so this machine has the same setting everywhere. Automatic correction
touches neither: it adds only missing entries, and the portable form belongs to the set of
accepted forms.

This keeps the working tree clean with every upgrade and every start. Clicking *Set up*
here writes nothing either, as long as `opencode.json` carries the memory block: the bare
name is accepted. Only if that block were missing would *Set up* rebuild the entry with the
absolute path -- a diff in a tracked file that must be reverted.

## Models Contract

`k_playbook_models` takes `projectDir` and returns `{ok: true, tool, projectDir, models}`.
`models` is the same report as `k-playbook models show --json`: `file`, `present`,
`warnings`, `problems`, and `assistants` keyed by assistant and then tier. Each tier has
`agent` and exactly one of `model` or `reason`. Diagnostics have `path`, `message` and a
`line` when available. A relative `K_PLAYBOOK_MODELS_CONFIG` is a report problem, not a
failed call, and no file is opened. Missing or faulty files still produce a report; only a tool-level
error such as an invalid `projectDir` makes the envelope fail. The command exits zero
when it returns a report. Neither route writes the file or changes the client. The
format and reasons are defined in `k-playbook:/docs/handbook/models.md`.
