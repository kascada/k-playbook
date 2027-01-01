# Task flow

The task flow is the standard path for planned work that should not be completed directly in a short chat step.

## Standard flow

```text
/k-task-create
/k-task-refine
/k-task-run
```

Tasks can arise directly from the conversation or from bundles in one review result under
`keph:/results/review/`. `/k-remediation` creates them only after approval and never edits
code. Each task names its source bundle with a `Remediation-Anker:` line and includes an
`## Ausführungskontext` with the target, branch and PR requirements. In both cases: refine
with `/k-task-refine`, then execute with `/k-task-run`.

## Where a task lives

A task is a document in the project's Kephalaion collection under `keph:/user/<user>/tasks/`; a completed task is moved to `done/` below it. There is no task on disk any more: without a usable Kephalaion binding (`kephalaion.ok` not `true`) the task commands stop and say so, instead of falling back to a directory. The shipped always-instruction `300-arbeiten-in-tasks.md` says when work becomes a task; everything about the form of a task -- location, name and number, header, structure, life cycle, marker lines, progress lines, the write path -- stands once, in `k-playbook:/instructions/on-demand/tasks.md`. The four commands and `/k-remediation` refer to it and do not repeat it.

In short:

- **Name and number.** `k_playbook_task_create` (CLI `k-playbook task create`) creates `<NNN>-<short-name>.md` in one step -- number, frontmatter, the heading `# Task <NNN> — <Title>` and the structure checks are the tool's, the session supplies title, short name and body (task 178); the number is the highest across all `user/*/tasks/` including `done/` plus one, starting at `001`. Only the file name has to be unique, not the number, so a number given as an argument is resolved with one `k_playbook_doc_list` call (`number`, `done: true`, task 181) over the own open and completed tasks -- the `done` field of each hit tells which is which -- and the user chooses when several match.
- **Header.** Frontmatter with `title`, the value in double quotes (a `"` inside as `\"`), so that every YAML reader gets exactly this text, also with `: ` or ` #` -- unquoted, `: ` makes the frontmatter unreadable and ` #` starts a comment that cuts the title off (task 136; the same rule holds for every free-text value, such as `thema` in findings or `anlass` in documentation orders). The briefing and `k_playbook_doc_list` show the title. A document whose frontmatter Kephalaion cannot read is listed with its file name as title and the node's reason under `problem`; a readable title that looks cut off at ` #` gets a hint there. Nothing is repaired. The state is the location (`done/`) and the marker lines in the body, not a frontmatter field. The only other field is the optional switch `rigor` (next point).
- **Lean flow (`rigor: light`).** A task may carry `rigor: light` as the second frontmatter line (task 210). It is set only on the explicit wish for the lean flow of this task -- `/k-task-create <short-name> light`, a wish in the conversation such as "ja, mach das in light" in reply to the assistant's offer to create a task, or later `k_playbook_doc_set_field` with `key: rigor` --, never at an assistant's own discretion, and no other command sets or changes it; words like "light" or "lean" that describe the solution do not count. `k_playbook_task_create` (`rigor`, CLI `--rigor light`) accepts only `light` and rejects anything else as `invalid_input`. Without the field, with `full` or with an unknown value the full flow applies, exactly as before; the commands read the field only from the frontmatter, never by grepping the whole document. What the switch changes: `/k-task-create` creates without asking about the draft and shows the created text, `/k-task-refine` runs one Critic round without an Editor -- also when `/k-task-run` sends an unreviewed light task through the review on its own --, and `/k-task-run` skips the fix loop. The lock, the revision chain, the snapshot, the code review with its stop on critical findings, the questions before delegation and the documentation follow-up stay.
- **Write path.** The whole document is written once, by `k_playbook_task_create`. Afterwards everything is appended with `k_playbook_doc_append`, changed with `k_playbook_doc_replace` or `k_playbook_doc_set_field`, read with `k_playbook_doc_read` (`section`, `lines`) and searched with `k_playbook_doc_grep` -- each with `since_revision`, the revision of the writer's own last write. A `foreign_change` answer means somebody else wrote in between: the command stops and asks the user who continues. The history of a task is its Kephalaion revisions, not Git.
- **Marker compatibility.** New `k-task-run` comments use `stage N done`, `progress reset`, `executed`, `closing-frame`, `aborted` and `reopened`; `snapshot` stays unchanged. Readers also accept their old German forms (`etappe N erledigt`, `fortschritt zurückgesetzt`, `ausgeführt`, `abschlussrahmen`, `abgebrochen`, `wieder geöffnet`), including mixed histories, with the same anchoring, task-file binding and section boundaries. Existing documents are not migrated and German headings stay unchanged.
- **Progress.** A task with `### Etappe N` headings gets one appended line per completed stage, `<!-- k-task-run: stage <n> done <date> --> <evidence>`; a reset is a line `<!-- k-task-run: progress reset <date> -->`. Per stage the last line after the last reset counts. There is no progress table (task 108).
- **References.** Every reference in a task carries a prefix (`project:/`, `k-playbook:/`, `keph:/`), the intent included; relative links and bare paths are reported, not guessed. What counts as a reference and how an old one is brought up to date is `k-playbook:/instructions/on-demand/verweise-nachziehen.md`; `/k-task-refine` checks it (see [verweisschema.md](verweisschema.md#bringing-references-up-to-date)).
- **Foreign and completed references.** A command that changes, appends to, moves or changes code on the strength of an existing task accepts only references whose user segment is `~` or the own user; a foreign one is rejected up front with `foreign_user`. Reading and searching (the `/k-remediation` comparison over all users) are exempt. A reference under `done/` leads to the same question as a number that only matches a completed task: `/k-task-run` offers to reopen it, `/k-task-refine` asks whether to review it anyway or stop.
- **Replica lag.** The node reads from its replica, which trails the hub. The write operations wait for it; `k_playbook_doc_grep` and `k_playbook_doc_read` do not. A read or count right after one's own write that shows a revision **below** one's own last one is the replica lagging -- wait briefly and read again, a few times; only a higher revision, or one that still differs after the retries, counts as `foreign_change`. The same holds for `not_found` right after one's own `k_playbook_doc_done`/`_reopen` under the new reference. Every append whose arrival is later checked by a heading or marker is counted first, and every `outcome_unknown` has a fixed path per operation (re-read, take the revision from that answer, write again only when nothing arrived). The rule stands once, in `tasks.md`, section "Lesen und schreiben".

The interface has no page for tasks: under Workflows it offers the pages Reviews and Todos, and the card "Tasks" of the overview explains the flow without a counter or a link. Tasks are read and worked on through `/k-task-create`, `/k-task-refine` and `/k-task-run` in the assistant.

## Task Bundles (Program Support)

### Runtime State And Completion

`k_playbook_split_status` (`k-playbook split status`) reads the parent runtime
without writing it. Both CLI operations take a JSON object on stdin; status
requires `ref` and optionally the current lock `token`. The answer includes
subtask states and attempts, the ready wave, running writers, path ownership,
replacement budget and missing completion evidence. The parent document is the
only runtime store; English `k-task-split: event` JSON comments are written by
the program, never manually by the controller.

`k_playbook_split_event` (`k-playbook split event`) takes `ref`, `token`,
`since_revision` and `event`. Event `type` is `started`, `done`, `failed`, `retry`,
`new-subtask`, `path-assigned`, `decision`, `user-answer`, `frame-confirmed`,
`review`, `intent` or `accept-critical`. Task-specific events name `subtask`.
Decisions, user answers and review/Intent evidence carry `message`; user answers
use `answer: ended|running`. A new subtask supplies `replaces` and a `draft`
(title, name, body, optional additional paths). Its predecessor edges are inherited.
The lock token authorizes each write while the lock mutex keeps ownership stable;
revision conflicts retain the normal document-operation errors. Event and validation
responses read the refine-lease snapshot under that same mutex, without taking it
again; ordinary status requests inspect the lease separately.

A start records the lock holder. With the same holder it remains running; with
a new holder only a proven-dead session process releases ownership without
consuming an attempt. A live foreign holder blocks starts. An uncertain holder
(including the shared OpenCode service) needs a recorded user answer. There is
one retry per subtask; after its failure a repair replaces it (`superseded`),
inherits its paths and predecessors and receives its successors. The replacement
limit is the smaller of the original subtask count and five; exhausted budgets
require the user. Assigned paths stay within the bundle's existing path union.
A green path check and full validation admit all ready members of the next wave,
not just its first start. A successor whose predecessor only finished during
an active wave waits for a new green barrier. A failed subtask remains failed
regardless of the check result; its successors still wait.

Generic document completion refuses unfinished parents: all children must be
done or superseded, the final path check and full validation must be green and
current, the review current with no unaccepted critical findings, and Intent
reached. Completion moves the listed subtasks (including superseded originals)
to `done/` with their parent; reopening the parent restores them together.
Children move first and the parent moves last. After a partial rename failure,
repeat the same operation on the parent at its original reference: children
already at the destination are checked and retained, and the remaining moves
resume without rollback or content writes. Until this completes, the inventory
continues to block ordinary split operations. Missing children, conflicting
source and destination documents, invalid membership, or stale completion
evidence stop the retry without overwriting documents or bypassing checks.
Changes to specifications, children or the validated Git tree invalidate evidence.
Validation and path-check event types cannot be submitted as model assertions.
`refineRunning` reports a live refine lease for the parent. The briefing counts only
parent tasks for a bundle and includes progress and the waiting reason; children do not
consume the list limit. Health reports stale refine leases and orphaned subtasks without
deleting them.

### Wave Paths And Full Validation

`k_playbook_split_validate` (`k-playbook split validate`, JSON on stdin) takes
`ref`, `token` and `since_revision`. Call after every wave, after all writers have
stopped, and again after repairs. It checks the confirmed frame checksum and all
commands before executing any command. A changed frame requires a recorded user
approval through `frame-confirmed` with `message`; it never silently reconfirms.
The existing restricted command grammar rejects GitHub deny-pattern matches,
including chained commands, absolute executable paths and uninspectable wrappers
such as `env`. This same check runs during split dry runs.

The first start captures a private-index Git tree including dirty and untracked
files. A new wave starts from the previous green barrier, preserving the overall
review snapshot. `done` and `failed` supply `changedPaths`, an exact list of changed
repo-relative files (including deletions). The program compares these claims to
the wave diff and current path assignments; it does not infer authorship from
Git. Unclaimed changes, multiple claims, claims without changes and changes
outside the claiming subtask's ownership make the path check red.

Only a quiet wave with a green path check runs the full command list, in order,
in `Target repo` resolved from the confirmed frame (the project root by default).
The execution root must be a Git repository root. Exit codes and durations,
root and tested tree are recorded in the event; full stdout/stderr stays in
`.k-playbook/work/split-validation-*.log`. Runtime files in `.k-playbook/work/`
are excluded from wave trees so logs and locks do not invalidate their own proof.
Baseline trees are retained under `refs/k-task-split/` for deterministic resumption.
The real Git index and overall review snapshot remain unchanged. Red commands,
cancellation or changes during validation leave red evidence and block successors.
`validationRequired: true` identifies a quiet wave missing current checks. The
controller checks even the last repair attempt before asking about the budget.
Retry and replacement require paired path and program evidence recorded after
the preceding wave's last writer return, even after direct `failed`, with
identical bytes or on resumption. An unexecuted or cancelled program check does
not count. After an executed red validation, only wave participants (or their
replacements) may repair; independent pending subtasks wait for green. Unquoted filename patterns
(`*`, `?`, `[`) are rejected by the shared command precheck before any command in
the list runs, including in the split dry run. Quoted and escaped literals remain
allowed. Review and Intent evidence record the execution root and working-tree
identifier: revalidation after a file change cannot refresh old evidence; both
checks must be submitted again for the changed tree.
Later changes invalidate completion and require validation again. Logs are local,
not a second runtime state store and not copied into the parent document.

### Creating And Detaching

Use `/k-task-split <short-name>` to draft a new bundle, `/k-task-split <number|task-ref>`
to convert an existing task, or append `detach` to turn a subtask into an ordinary task.
A bundle needs at least two independently verifiable parts with separate paths that can
run in the same wave. Complex or critical work stays in a single task.

`/k-task-create` offers a split only for suitable work and switches to the bundle draft
only if the user agrees. A declined offer, an unsuitable split or `light` leaves the
ordinary flow unchanged. The command uses `k_playbook_task_split` (`k-playbook task split`,
JSON on stdin) to check the draft without writes, then presents the finished proposal in
Block 1. Agreeing to explore the split does not authorize applying it. After approval
and a successful apply, group refinement starts in the background. Only a trailing `run`
requests execution, and it waits for refinement and any outstanding confirmations.

### Controller And Group Refine

Only a `subtasks` frontmatter field selects the controller in `k-task-run`; ordinary
tasks retain their existing sequential path. Direct child runs are rejected with a
detach hint. The main context never builds: it takes one shared lock, preflight and
snapshot, and delegates disjoint ready members in parallel. Each worker reports its
complete changed paths and runs only confirmed narrow tests. Shared files and resources
belong to a final child depending on all others.

The parent and its children are refined together under one lease. Only review logs after
the split count. The group checks overall intent coverage, dependencies, frame and whether
every wave can pass full validation without future integration work. All questions are
collected into one numbered Block 2; unresolved questions or a changed frame block execution.

The controller refreshes `k_playbook_split_status` at entry, after every return, after an
abort and after context compaction before making decisions. New lock ownership is not
proof that old workers stopped. An unclear previous writer triggers one user question per
resumption and a `user-answer` event; no starts or full validation until reconciled.

Only the controller writes the parent, through program events. After each quiet wave,
`k_playbook_split_validate` performs path checks and actual full validation. Red blocks
later waves. A completed participant of a red wave can be marked failed for budgeted retry;
a completed member can also be reopened with a reason after a current review. Attempts are
not reset. Exhausted retries lead to a critic-checked replacement describing all remaining
work; the original is superseded. Budget exhaustion, uncertain scope, foreign writes,
lock loss, blocked commands and changed frames require the user.

One common diff and the existing task review cover the whole group. Invalid review is
repeated; important/critical findings and intent gaps are delegated, then fully revalidated.
The intent critic runs before completion. Only a fresh finished program status permits
closing the parent. Task 241 enabled the split entry after all five acceptance cases
passed in fresh CLI main sessions in both Claude Code and OpenCode; see
`keph:/docs/manual/measuring-assistant-behaviour.md`.

### Draft Inputs

- `mode: new` takes `title`, `name`, `body` and `subtasks`; each subtask draft has a
  local `key`, `title`, `name`, `body`, `paths` and `after` (other draft keys).
- `mode: convert` takes an own open task `ref` and `since_revision`; its identity,
  Intent, references, completed stages and run history remain. `body` supplies the
  new `Zu bauen` and `Ausführungskontext` sections. Removing `rigor: light` requires
  `allowFull: true` after user confirmation.
- `mode: detach` takes the subtask `ref`, `since_revision` and its confirmed own
  `intent`. The number and document ID remain; `subtask-` disappears from the name.
  Dependencies on it are removed, or `detachDependents: true` also detaches its
  transitive dependents. The remaining parent stays, even with one child.
- `dryRun: true` returns the complete write plan and dependency waves without
  writing documents or taking the work-tree lock. `mode: check` only reconciles
  the own open tasks' parent lists and child pointers.

A parent has a `subtasks` list of file names; children have `subtask-of`, `after`
and `paths`, all within the same user's task directory. Cycles, foreign
predecessors and unordered overlapping paths are rejected. Subtasks are omitted
from unfiltered lists and the briefing, but remain resolvable by number or name.
They cannot be executed as ordinary tasks; detach them first.

The parent execution frame uses the English keys documented in
`k-playbook:/commands/_task-run/ausfuehrungskontext.md`. Full validation commands
are mandatory. Applying a split records the frame checksum and an English split
marker; review logs before that marker no longer establish a reviewed bundle.
Appending a review log or runtime section, including its separating blank lines
and `---`, does not change the confirmed frame. Changes within the frame still
block starts and validation until explicitly confirmed again.

Applying holds the work-tree lock and writes children before the parent. Detach
writes the parent first, remaining children next, then renames and updates the
detached children. No rollback or per-document locks are used. An interrupted
write may leave a remainder; reconciliation blocks starts and health reports it.
An uncertain write is read back, never blindly retried.

## /k-task-create

`/k-task-create [short-name] [light] [run]` creates a task from the current conversation. The command is a hull with the assistant and a text under `k-playbook:/commands/k-task-create.md`. Only a final `run` requests execution; it is stripped before checking for `light`.

The command:

- reads `on-demand/tasks.md` first and follows it for location, name, header, structure, intent rule and scope.
- derives the short name from the argument or from the topic of the conversation.
- includes relevant references and special tools in the draft.
- writes the body, renders the draft with `k_playbook_task_create` and `dryRun: true` (violations of the structure come back at once and are worked in before the user sees anything), shows it with the warnings, and only after confirmation creates the task with the same call without `dryRun`; the answer names the `keph:` reference. There is no empty intermediate document and no second write.
- creates the task "light" when the last word of the argument is `light` (any case; it is taken off like `norefine` in `/k-task-run`) or the conversation explicitly asks for the lean flow of this task -- the common case is the user answering "ja, mach das in light" to the assistant's offer to create a task. Then it passes `rigor: "light"`, skips the question about the draft and creates the task right after a clean dry run (no `invalid_input` left); afterwards it shows the created text and the warnings, and a later correction goes through `k_playbook_doc_replace`, not a second create. Questions needed before the draft -- an ambiguous reference prefix, whether a task is the last of a series -- are still asked.

The existing draft confirmation offers plain yes, yes with background Refine, or revision of the draft. There is no separate question. A light task starts lean background Refine automatically. Create holds the task's Refine lease from before dispatch until no reviewer can still write; open Refine questions prevent handoff.

With `run`, Create waits for any background review to finish and release the lease, then hands the exact task to the normal Run entry point. Run reads the task again: it skips a completed review and reviews an unreviewed task itself, including after a completed but unsuccessful background attempt with no outstanding question. Only if Run's own review fails does it ask whether to proceed without it. Consent applies to the revision shown and this run only, even if the lock is reacquired; it does not carry over to another revision or replace required execution-context confirmations. Without `run`, no execution starts.

Tasks should be written so that `/k-task-run` can execute them without further chat context.

Substantial work is not split into many small tasks, but structured in one document under `## Zu bauen` as `### Etappe N — Titel`. Split only what is substantively separate: different context, meaningful on its own, verifiable on its own. The reason to split solely because of size does not apply because `/k-task-run` tracks progress per stage.

### Refine And Run Exclusion

Every task refine, ordinary or bundled, takes `k_playbook_refine_lease` before any writer
or group starts. The initiating main context reserves all targets atomically as one set;
the program canonicalizes a subtask to its parent. Groups never take their own lease.
A competing refine or run waits, whichever started first. Run acquisition and lease
acquisition share atomic arbitration; a separate status check is not sufficient.

After acquisition, including immediate acquisition, the main context reads the targets
again and skips work completed or newly reviewed in the meantime. An explicit repeat
applies to the previously seen state, not a review another holder just completed. Rebuild
groups and modes from the new state, without adding work. Hold the lease through all group
returns, questions and continuations, check before delegating and after user answers, and
release on every exit only when all writers have returned. Lost or unknown tokens stop new
writes and require a user decision, never silent reacquisition. The same rule applies to
refine invoked by a run; release its lease before acquiring the run lock. This does not
start background work or a run automatically.

A run only records the user's permission to reopen a completed task during collection.
It acquires the run lock before moving the document or appending the reopening marker,
then re-reads the target, including after waiting for a refine. A changed completed target
needs renewed reopening approval. If the reopened task still needs refine, the run releases
its lock and clears its token before taking the refine lease; it reacquires and rechecks
before execution. Its own revision chain continues through reopening and refine.

Approval to execute after a refine fallback is per task and per confirmed document revision,
not a global `norefine` switch. Lock reacquisition does not repeat refine or the same question
for that unchanged revision. A different revision invalidates this approval and requires a
fresh assessment. Explicit `norefine` still skips refine, never exclusion or re-reading.

## /k-task-refine

`/k-task-refine [ref-or-path] [nochmal]` hardens tasks or instruction files before execution. Without an argument it takes only the own open tasks from the collection (`k_playbook_doc_list` with `compact`, paged by `next.after` when the answer is `truncated`) that carry no review log yet -- a line starting with `## Review-Log`, the same check `/k-task-run` uses. If there are open tasks but none unreviewed, it says so and ends without writing anything. With an argument it takes a `keph:` reference, a task number or -- as before -- an instruction file or directory on disk; if that target already carries a review log, it asks first whether to review it again, unless the call ends in `nochmal`, `erneut` or `again`. The word alone, without a target, takes all own open tasks, reviewed ones included.

Without a target the main context splits the tasks into groups on every run. Two tasks belong together when one names the other as prerequisite, dependency or shared goal, or when both change the same file; a file a task only reads or names as a model does not count, and in doubt tasks count as related. The relation is transitive. The start overview shows the groups with the reason for each group of more than one task. Each group is reviewed by its own subagent, all in parallel; the subagent is the moderator for its tasks, starts Critic and Editor itself and appends the review logs. It never asks the user: it stops and returns the question with its intermediate state, and the main context asks and starts a new subagent that continues from there. Claude Code and OpenCode use this same flow (two levels including MCP verified in Claude Code 2.1.358 and OpenCode v2.7.0, M1, 2026-12-30). Where a client cannot start nested subagents, the general `keine-subagenten` fallback remains: the main context forms the same groups and reviews them itself one after another. When all groups are done, a lean Critic checks once for overlaps between groups and with the already reviewed open tasks (same file, same contract, a required order); its hits appear in the final summary with a one-line recommendation each, without a further review log and without a question.

The command uses a structured Critic/Editor dialogue:

- Critic and Editor are read-only; they read a task themselves with `k_playbook_doc_read`.
- The moderator is the only writer: edits to a task go through `k_playbook_doc_replace` with `since_revision`, edits to a file on disk through the edit tool.
- The actual state takes precedence after every change.
- Accepted edits and decisions are recorded in the review log, appended with `k_playbook_doc_append`.
- At the end, it checks against the specified `## Intent`, if present.

A task with `rigor: light` is reviewed in the lean mode (module `k-playbook:/commands/_task-refine/leicht.md`): exactly one Critic round without the reference check against `verweise-nachziehen.md`, no Editor -- the moderator applies clear recommendations itself as minimal edits through the same write path and puts everything else under "Offen" --, no follow-up rounds and no alignment check; `ask-user` stays. The mode is read per target from the frontmatter before groups are formed; a group with mixed tasks runs in the full mode, since the stricter one wins, and the start overview and the summary name the mode per target and group. The command never sets or changes `rigor`.

Every reviewed task receives a `## Review-Log (<date>)`, including one that needed no changes, with the note "keine Änderungen". In the lean mode the log is shorter -- `**Modus:** light`, `### Critic-Issues`, `### Geänderte Dateien`, `### Offen (nicht gefixt)` -- under the same heading line. The log is the only evidence that a review took place; `/k-task-run` uses the heading line to identify whether a task was reviewed.

## /k-task-run

`/k-task-run [ref-or-number] [norefine]` executes tasks sequentially. Without an argument it takes the own open tasks from the collection, sorted by number; with an argument a `keph:` reference or a task number. Directories are no longer an argument. Unreviewed tasks first go through `/k-task-refine` without a question (see [Mode refine](#mode-refine)); the word `norefine` -- alone or after the reference or number -- turns that off. The old word `refine` in the same place is still accepted and changes nothing.

The command:

- never executes tasks in parallel, and never two runs in one project at the same time: before the first change to the working tree it takes the working-tree lock (see [The working-tree lock](#the-working-tree-lock)).
- sends a task without a review log through `/k-task-refine` first and asks only when it falls back from that review; with `norefine` it runs unreviewed tasks without the review and without the question.
- clarifies open questions before delegating to subagents, from the task alone.
- has each task executed and then reviewed by subagents that append their results to the task themselves.
- stops before a task moves to `done/` when its review reports a critical finding.
- moves successfully completed tasks to `done/` with `k_playbook_doc_done`; the intent check is appended to the new reference under `done/`.
- leaves aborted or partially executed tasks open.
- queues the follow-up of the generated documentation when the run changed code (task 124): before releasing a task's snapshot the main context notes the changed file names against it (names only, no diff), and at the end it queues one documentation order per producer in `keph:/queue/docs/` following `k-playbook:/instructions/on-demand/doku-auftraege.md` -- not when there is no generated documentation yet or an order of this session already exists; for `code` an open raw order of the session is extended with the changed paths instead of being left as it is, because the paths decide which documents `/k-docs-code` writes (task 167). The execution subagents do not load the briefing and do not queue anything.

If a task contains `### Etappe` headings, the execution subagent appends a progress line immediately after every completed stage, not only at the end, so progress survives a hard interruption. A later `/k-task-run` reads the lines and offers to resume at the first open stage. The lines are the only source of progress; nothing is inferred from the code or `git log`.

If a task contains `## Ausführungskontext`, `/k-task-run` evaluates `Target repo`, `Base branch`, `Work branch`, and `PR required`, among other values. The branch/dirty-worktree preflight and, where applicable, PR handoff are then part of the flow.

### The working-tree lock

Every `acquire` and `wait` supplies `targets`, the run's task references (CLI: repeated
`--target`), including with `norefine`. A live lease returns `busy`, `reason: refine_running`,
`target` and `holder`; wait rather than bypassing it or forcing the work-tree lock free.
After taking the lock, re-read membership, completion and review state before execution.
If another refine is still needed, release the lock and return to refine first; never
refine under the run lock. Revision protection still applies once own writing has begun.

At any time at most one `/k-task-run` changes the working tree of a project; a second one
waits instead of writing in between (task 171). The lock is held and granted by k-playbook
(`k_playbook_lock`, `k-playbook lock`, see [mcp.md](./mcp.md#working-tree-lock)), not by the
assistant: what the tool says holds, even against what a session believes about itself.

- **Taking.** After step 3 -- that is, after the review --, before the first change to
  the working tree, the main context calls `acquire` and keeps the token as `LOCK_TOKEN`.
  When the lock is busy it reports the holder and the user's ways out (abort, or free it with
  `k-playbook lock release --force`) and then calls `wait` in a loop without a time limit; a
  waiting run continues by itself once the lock is free. A holder that is certainly orphaned
  is taken over by `acquire` itself. For an uncertain one (the shared OpenCode service, a lock
  taken through the CLI) the user is asked once per holder: wait, free and take over, or abort.
- **Checking the list again.** After taking, also after waiting, the run drops only what
  changed since it collected its list: a task that moved to `done/` or disappeared, or one
  whose marker "ausgeführt" appeared since then. A task it reopened itself and that another
  writer changed meanwhile is a `foreign_change`. An empty list releases the lock and ends.
- **Checking.** `check` with the token before a branch switch, before every snapshot, before
  every delegation to the execution or fix subagent, before the push and after every answer
  of the user. Subagents never take or check the lock; the check before their delegation
  covers their commits. A lost lock (`lost` with the reason: released by the user, taken over
  as orphaned, file missing) stops the run before the next change and asks the user -- wait
  and take again, or abort --, saying that writes may have happened since the last check; a
  running subagent is not interrupted. A session that no longer knows its token (after a
  context summary) asks `status` and then always the user; nothing is taken over or taken
  again silently.
- **Releasing** happens at one fixed point: when the run leaves step 5 (no further task, also
  after a stop or abort), before the intent check and the summary, which only write to the
  collection. By then every task the run executed carries its marker or lies under `done/`,
  so a waiting run that checks its list finds that state.
- **Without the MCP tool** the run takes the lock through `k-playbook lock` in the shell. Such
  a lock knows no long-lived holder and is never treated as orphaned; if the session ends
  without releasing it, the user frees it with `k-playbook lock release --force`.

The lock protects only the project's own working tree: a task whose `Target repo` lies
outside the project is not covered. Task refine uses its own per-target lease and mutually
excludes a run on those targets, but does not take this working-tree lock. The release, `/k-docs-code` and a
briefing line are not part of it yet.

### Mode refine

Unless the call ends in `norefine`, step 3 has the unreviewed tasks -- full and light --
reviewed by `/k-task-refine` first, before the lock is taken, without a question. A call
ending in the old word `refine` behaves the same as one without a word; with `norefine` the
review and the question "Ohne Task-Refine" are both skipped, and the summary names every
unreviewed task as run without review. Already reviewed tasks never go through the review
again. Questions the review itself asks (`ask-user`, the order hint of the overlap Critic)
stay.

- `/k-task-run` without an argument works like `/k-task-refine` without an argument: the main context forms
  the groups, one subagent reviews each group, and the overlap Critic runs at the end. Its hints
  on order are shown; the order stays by number, and a hint that contradicts it becomes a
  question.
- `/k-task-run <ref-or-number>` reviews the one target like `/k-task-refine <target>`,
  but in a subagent as a group of one, without the overlap Critic. An already reviewed target
  is not reviewed again.
- The main context never moderates itself and sees nothing from Critic or Editor. Only a task
  that comes back `geprüft` goes on without a question. A question of the review or a
  `foreign_change` is asked and continued as in `/k-task-refine`. `keine-subagenten`,
  `abgebrochen`, or a missing or malformed return lets that task fall back to the question of
  step 3, with the reason.
- Claude Code and OpenCode use the same group moderator subagent, which starts its own
  Critic and Editor subagents. Two levels including MCP access were verified in Claude Code
  2.1.358 and OpenCode v2.7.0 (M1, 2026-12-30; see
  `keph:/docs/manual/measuring-assistant-behaviour.md`). No independent OpenCode moderator
  session is created. If a client cannot nest subagents, the general `keine-subagenten`
  fallback remains: `/k-task-refine` moderates in the main context; `/k-task-run` asks
  "Ohne Task-Refine" instead of executing an unreviewed task silently.
- Afterwards the main context reads the intent and the tools again and names a changed tool
  list; the final summary carries one line per reviewed task and a line on the lock.

### Lean tasks (`rigor: light`)

Step 3 reads the mode of every task from its frontmatter. Unreviewed light tasks go through the review together with the full ones, without a question and before the lock is taken; a group runs in the lean mode only when all its tasks are light, a mixed group runs in the full mode. Afterwards at most one question "Ohne Task-Refine" follows, for tasks that fell back from the review (result not `geprüft`, e.g. `keine-subagenten`, `abgebrochen`, `foreign_change` or a declined question), with the reason per task. With `norefine` light tasks run without review as well.

Execution, diff and the one code review run as usual, and a critical finding still stops the run. For a light task the fix loop (5f, 4a) is skipped: critical findings go straight to the stop prompt, important ones to the todo prompt at the end. The intent check of step 6 is skipped only when every task executed in the run is light; otherwise it runs as before. The summary names every light task with "Modus: light" and "refined" when the lean review ran, and a task with an unknown `rigor` value as running in the full mode.

### A lean main context

Several tasks can run in one session without the main context growing noticeably with each
one. The main context steers and asks; subagents work and write. Per task it sees no diff, no
file contents apart from the sections of the task it needs, no logs, and no full review -- only
the fixed short returns of the subagents. The execution subagent gets the reference of the task
and its current revision, not the content, and returns status, summary, validation, where it
stopped, blockers and the revision of its last write. The main context reads a task only with
`k_playbook_doc_read` and `section` or `lines`, searches with `k_playbook_doc_grep` and writes
only with `k_playbook_doc_append`; after the execution note it reads no section at all. The
document operations keep the content in the program, which is why they exist (task 104).

### The revision chain

A task has one writer at a time. The main context remembers the revision of its own last
write and passes it to every subagent; the subagent appends with `since_revision` and returns
`Revision: <n>`. Before every handover the main context counts the marker line the subagent
is going to write (`k_playbook_doc_grep`, `count_only`) and remembers count and revision;
afterwards it takes the revision from the return, or -- when the return carries none -- counts
again and accepts the revision from that answer only when the count has grown. A subagent that
gets `foreign_change` stops, writes nothing further and returns
`Foreign-Change: <revision> <updatedBy> <updatedAt>`; the main context then sends the
notification and asks the user who continues. After "weiter" the revision from that answer is
the next `since_revision`.

### Diff and review

With `project.vcs: git` and `git` available (`environment.baseTools.missing` does not name it), every task gets a diff and a code review:

- **Snapshot per task.** Before its first delegation, the main context records a snapshot of
  the working tree in the execution root, including uncommitted and untracked changes of
  earlier tasks. It is a tree object built through a temporary index; the real index and the
  worktree stay untouched. A ref `refs/k-task-run/<task>` keeps it safe from `git gc` until
  the task moves to `done/`. Its ID is appended to the task as a line
  `<!-- k-task-run: snapshot <file> <id> -->`, so a restart after a blocker or a later run
  reuses it. If the ID is missing although the task ran before, or can no longer be resolved,
  a new snapshot is taken and the review covers only the changes since the resumption; the run
  says so and asks before the task moves to `done/`. Files excluded by `.gitignore` are in
  neither the snapshot nor the diff. The task document lives in the collection and is never
  part of the diff.
- **Review subagent.** A separate subagent, not the one that wrote the code, compares the
  state after the task with the snapshot, including newly created files. It follows the
  module `k-playbook:/commands/_task-run/diff-review.md`
  ([`defaults/commands/_task-run/diff-review.md`](../../../defaults/commands/_task-run/diff-review.md)),
  which it reads itself, and appends `### Diff: Geänderte Dateien`, `### Diff: Code-Änderungen`,
  and `### Review: Befunde` to the task with `k_playbook_doc_append` and `since_revision`.
  Its return to the main context carries the counts, one line per critical finding under
  `Kritisch:` and one line per important finding under `Wichtig:` (`Kritisch: keine` and
  `Wichtig: keine` when empty) and one line per note under `Hinweise:` (`Hinweise: keine`
  when empty). A return without the `Wichtig:` block counts as malformed, like any other; a
  missing or malformed `Hinweise:` block does not invalidate the review, the summary then adds
  "Hinweise nicht übermittelt". The summary shows the notes under the task's "Review" line;
  they are never offered as todos and trigger neither the stop prompt nor the fix loop.
  Criteria and the classification into critical, important, and note are defined only in the
  recipe [`reviews/review-code.md`](../../../defaults/reviews/review-code.md), section
  `## Ergebnisform für den Diff eines Tasks`; this page does not repeat them. The recipe is
  the entry `k-playbook:/reviews/review-code.md` under `documents.reviews` of the briefing, so
  a project-owned overlay under `keph:/k-playbook/reviews/` in the project collection takes
  effect. No
  assistant-specific skill is involved; the review behaves the same in Claude Code and
  OpenCode.
- **Notification.** Before every question to the user and at the end of the run, the main
  context sends a desktop notification through `k_playbook_notify` (title
  `<project>: <task> – fertig|Rückfrage: …|abgebrochen`, body what happened, with sound), as
  the module `k-playbook:/commands/_task/fertig-meldung.md`
  ([`defaults/commands/_task/fertig-meldung.md`](../../../defaults/commands/_task/fertig-meldung.md))
  describes; `/k-task-refine` includes the same module. `<task>` is the file stem of the task
  document. A `no_channel` answer, for example in a devcontainer, changes nothing: the
  question and the summary stay in the chat.
- **Switching it off.** Only an empty project-owned `keph:/k-playbook/reviews/review-code.md`
  switches the review off for `/k-task-run`. The diff sections are still written, and the
  final summary shows "Review: abgeschaltet". `review.enabled` and `audit.enabled` only
  affect `/k-review` and `/k-audit`. An overlay that lacks the section for the diff of a task
  stops every task.

Without git there is no diff, no review, and no stop.

### When the run stops after review

Before moving a task to `done/`, the run asks about open critical findings, an invalid
review, a missing or ambiguous fix baseline, or an initial review limited to changes since
resumption. An invalid follow-up blocks the run even when no critical findings are open.
An important finding by itself does not stop the run.

```text
(a) fix           - fix the open critical findings and review only that fix
(r) repeat review - no fix; same review type, inputs and scope
(b) continue      - complete the task and keep the open findings on record
(c) stop          - keep the task open; do not start another task
```

The run offers only actions that apply. Fix and repeat are separate choices when both
apply. Repeating an invalid follow-up uses the very same before/after trees and selected
findings; if those inputs cannot be recovered, the review remains blocked. Stopping appends
`**Status nach Review:** angehalten — <reason>` without moving the task.

### Fixing and reviewing findings

The initial review compares the task against its original snapshot when available. After a
valid initial review with a critical or important finding, a full-mode run tries up to three
rounds of unambiguous fixes. It does not do so when the initial review covers only changes
since resumption. A finding left open after an attempt drops out of the automatic loop, not
out of the open findings. The explicit (a) choice runs one fix without restarting the loop.

Both routes use `fix-runde.md`. The main context checks the lock and records a separate
before-fix tree immediately before delegating the fix; it also records the after-fix tree.
A temporary index includes uncommitted changes and non-ignored untracked files without
changing the real index or work tree. Separate refs in the execution repository keep these
trees available without changing the task snapshot. The run lists and deletes the refs in
that same repository after completion, even when `Target repo` points outside the project.
The reviewer can read the trees without access to the previous assistant session.

The follow-up checks the full **fix diff**, the findings assigned to that fix, and direct
consequences in relevant tests, callers and contracts, including unchanged files. Only
failures attributable to the fix are new regressions; pre-existing or unattributed failures
and missing evidence are reported separately. The report names type, basis and scope. No
extra full review follows. Before moving a task to `done/`, a diff-only subagent compares the
saved task snapshot with the actual final worktree. This also covers manual fixes, explicit
continuation, and later completion of a stopped task. The execution header records the
canonical execution root, full branch ref (or detached commit), snapshot and scope after
confirmed execution. A legitimate task commit on detached HEAD may advance the starting
commit at that point; later HEAD changes are rejected. The completion path checks the
saved context before the diff and again before completion; it never switches branches.
With Git diff disabled, it records and checks only the execution root, without adding a
Git prerequisite. Git requirements from an explicit execution context still apply.

A mismatched or malformed saved context blocks completion. The legacy path requires a
verified execution section with the old success header, no frame marker and no unknown or
malformed marker candidates outside code fences. Boundary detection is separate from marker
validation, which reads only the verified section. A reserved run namespace can identify a
candidate even if its marker name is unknown. Conversely, a leading prefix ending in a colon,
followed by the frame keyword, task filename and opening JSON brace, identifies a candidate
without an intact run namespace. Ordinary HTML notes are allowed. A capped boundary search
can be replaced only by a complete raw line scan
at the same revision. Incomplete data, ambiguous boundaries, or unresolved revision mismatches
block completion. Only then can separate, explicit consent
allow completion using the documented review and diff as-is. That path reports missing
evidence and does not compute a new overall diff, verify the current end state, switch
branches, or clean up Git refs. For tasks with a recorded snapshot, a missing snapshot or
a failed final diff blocks completion and leaves the refs in place. The earlier overall diff
records the initial review's state, not the final one; fix diffs remain separate. If the original snapshot was unavailable and the task resumed
with a new baseline, the available diff cannot cover the full task.

### Findings as todos

After each valid review the main context appends the complete open findings to the task.
Only explicit confirmation closes an assigned finding; untouched or unverified findings
stay open, and confirmed regressions are added. An invalid follow-up does not replace the
last valid state. For a completed task, the run collects open important findings and, after
explicitly accepting the stop or completing a stopped task later, open critical findings.
Notes are shown separately and never offered as todos.

The final summary shows the collected lines below each task's `Review:` line, critical ones
prefixed with `kritisch:`. After the documentation follow-up and before the final
notification, the run asks once -- with its own notification `Rückfrage: Befunde als Todo`
-- listing all collected findings numbered across the whole run:

```text
Als Todo übernehmen? (alle / keine / alle außer <nummern> / nur <nummern>)
```

`alle` is the default. Each accepted finding becomes one `k_playbook_todo_add`: a required title (up to 100 characters),
a summary (up to 300 characters) for short content, or full text plus summary for long content. The content is
the finding in one self-contained sentence with its location, the origin is
`Task <NNN> — <reference under done/>`; the summary names the created IDs in the line
`Todos`. On `outcome_unknown` the run looks the todo up with `k_playbook_todo_list`
(`search`) instead of adding it again. The question also comes when the run stopped or
aborted earlier (5e, a stop, `foreign_change`), for the tasks completed until then; without
collected findings there is no question. An automatic todo per finding was rejected: review
findings are not always right, and unchecked todos fill the briefing with noise.

### Executed but not completed

Together with the success note, the run appends a marker line
`<!-- k-task-run: executed <file> -->` carrying the task's own file name. A task with
this marker has been executed but not completed: it was stopped at the review question, or a
session ended between the note and the move to `done/`. A later `/k-task-run` recognizes the
marker before reading the task, neither reads nor executes it again, and asks:

- **(a) complete** -- open points are done or accepted; the task gets
  `**Status nach Review:** abgeschlossen vom Nutzer (<date>)` only after the recorded
  context and any required final diff have been verified, or after explicit legacy consent
  as described above. It then moves to `done/`. The finding reader uses the same verified
  section bounds and document revision as the completion check. Quoted execution headings
  in code fences do not end the section. After a final diff is appended, the bounds are
  verified again at the new revision. The reader reads the last open finding state in
  that section, not the last raw review report. It returns the still-open
  critical and important findings for the summary and todo question; confirmed fixes do not
  reappear. For older runs without this state, it can read the last legacy review report.
  A missing or unreadable state is reported as such. The PR handoff does not
  run; if the task requires a PR, the run names it as an open step.
- **(b) stop** -- the run ends here, no further tasks.

There is no automatic fix, no new review, and no re-execution; the finding reader only
reads. A task that merely quotes
the marker template carries a placeholder or another file name there and does not count as
executed. All marker lines are listed in `on-demand/tasks.md`, section "Kennzeilen".

Since task 108 two more marker lines exist:

- `<!-- k-task-run: reopened <file> <date> -->` -- appended by the main context after
  `k_playbook_doc_reopen`, when a completed task is run again. The marker "ausgeführt" only
  counts after the last such line, so a reopened task is executed again instead of being
  offered for completion.
- `<!-- k-task-run: aborted <file> -->` -- the head of an aborted run (5e), written like
  "ausgeführt" as the first line after `## Ausführung` and the blank line.

A reader that wants the task without the sections of earlier runs cuts at the last
`## Ausführung` line before the first marker "ausgeführt" or "abgebrochen"; without such a
marker at the first `## Ausführung`, without that the whole task is its body.

## Core and modules

`/k-task-run` and `/k-task-refine` are each a core text that describes the normal flow completely, plus modules that are read only when a case occurs or that a subagent reads itself as its order. The core names at every fork the condition, the module and the values handed over; a module is a reference `k-playbook:/commands/_…/<file>.md` read with `k_playbook_doc_read`. A project-owned file of the same path under `.k-playbook/commands/` replaces it. Tests keep the core at 32,000 bytes and every module at 20,000 bytes with includes resolved.

- `commands/_task/` -- shared by both commands: `fertig-meldung.md`, `revisionskette.md` (since_revision, counting, `foreign_change`, the return lines `Revision:` and `Foreign-Change:`), `sub-agenten.md` (subagent type per client, briefing line, read paths), `ziel-aufloesen.md`.
- `commands/_task-run/` -- special cases of the main context (`sperre.md`, `nicht-abgeschlossen.md`, `nachbessern.md`, `fix-runde.md`, `befundbestand.md`, `stopp-abfrage.md`, `snapshot.md`, `abschluss.md`, `review-starten.md`, `pr.md`, `abbruch.md`, `etappen-fortsetzen.md`, `ausfuehrungskontext.md`, `wieder-oeffnen.md`, `liste-neu-pruefen.md`, `ohne-refine.md`, `refine-modus.md`, `intent-alignment.md`, `doku-nachzug.md`, `befunde-als-todo.md`, `zusammenfassung.md`) and orders that a subagent reads itself (`ausfuehrung.md`, `befund-leser.md`, `intent-check.md`, `diff-review.md`).
- `commands/_task-refine/` -- `dialog.md` (the Critic/Editor dialogue; whoever moderates reads only this, also a group subagent, plus `leicht.md` in the lean mode for tasks with `rigor: light`) and `gruppen.md` (forming groups, reviewing them in subagents, the overlap Critic; read by the main context of both commands, with a table of what applies per caller).

The step numbers of `/k-task-run` stay; modules carry sections named by content, and only the core of `/k-task-refine` has step numbers. How the clients follow the module forks is checked by the user after a release.
