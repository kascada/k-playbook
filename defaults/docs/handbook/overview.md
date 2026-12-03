---
title: Overview
description: What k-playbook is for — three kinds of work, the means that apply to all of them, and the project documentation in the collection they all draw on.
---

# Overview

k-playbook exists for three kinds of work. They are separate occasions with
separate flows, but they share the same two things: the same means on one side,
and the same knowledge on the other.

```mermaid
flowchart LR
    Means["Means<br>guidelines<br>commands · skills<br>review recipes<br>scanners"]

    Means --> Build
    Means --> Diagnose
    Means --> Quality

    Build["1 · Building"]
    Diagnose["2 · Diagnosis"]
    Quality["3 · Quality"]

    Build <--> Docs
    Diagnose <--> Docs
    Quality <--> Docs

    Docs["Project documentation<br>keph:/docs/ in the<br>project collection,<br>searched by Kephalaion"]
```

## The three kinds of work

**1 · Building** — implementation planning, solution engineering, code
generation. A piece of work is written down before it is done, hardened, and
only then executed: `/k-task-create`, `/k-task-refine`, `/k-task-run`. Details
in [`task-flow.md`](./task-flow.md).

**2 · Diagnosis** — a ticket or a bug arrives, the cause is looked for, the
system is troubleshot, and the solution is worked out and presented. This is the
one of the three that produces its result as an argument rather than as a
diff: what was measured, what was ruled out, how certain the finding is. It is
carried by the instruction `k-playbook:/instructions/on-demand/befunde.md` and
the `ks-befunde` skill, which write one document per finding to the project
collection's `queue/findings/` while the work is still going on, and by
`/k-danke`, which presents them at the end of the session and has the user
choose what each one should become. A finding is knowledge for later only: the
bug itself is never a finding. It is fixed in the session or created as a task,
a todo or, when someone else has to fix it, a report via `/k-feedback`, so that
it cannot get lost among the findings.

**3 · Quality** — code quality analysis, code review, audits, remediation.
`/k-review` runs a single recipe. The paused `/k-audit` path orchestrates a sweep
with scanners, evidence recipes, merge and perspectives. `/k-remediation` goes
through one report under `keph:/results/review/`, creates tasks after approval,
and ticks off bundles without changing code.
Details in [`code-review.md`](./code-review.md) and
[`review-runs.md`](./review-runs.md).

### The way back

Two of the three do not end at a report. What diagnosis establishes as a cause,
and what a review leaves standing as an accepted finding, becomes a task file and
re-enters the building flow:

```mermaid
flowchart LR
    Diagnose["2 · Diagnosis<br>cause established"] --> Task
    Quality["3 · Quality<br>review bundle approved for a task"] --> Task
    Task["Task file<br>from conversation or /k-remediation"] --> Refine["/k-task-refine"]
    Refine --> Run["/k-task-run"]
    Run --> Build["1 · Building"]
```

## The means, on the left

Guidelines, commands, skills, review recipes and the scanner
matrix are not owned by any one of the three. They exist once and apply to all
of them. Commands, skills and review recipes exist twice — shipped with k-playbook and
project-owned, in `.k-playbook/` or in the project collection — and what actually applies
is the union, with the project-owned entry winning for the same name. Guidelines
are read shipped only; project-owned guidelines live in the project collection under
`keph:/docs/guidelines/` and are not merged with the shipped ones (task 148).

Nothing works this out for itself. `k-playbook briefing` resolves it once per
session and hands out the same answer to every command: the directories
and the documents with `dist`, `local` and
`override` already merged. The core model behind it is in
[`manual.md`](./manual.md#core-model), the contract in
[`k-playbook-format.md`](./k-playbook-format.md).

## The project documentation, on the right

All three draw on the same documentation, and all three feed it. It lives in the
project's Kephalaion collection under `keph:/docs/` — generated code documentation,
library profiles and the version inventory under `generated/`, hand-written
documentation under `manual/` — and Kephalaion searches it in full text. The briefing
names the entry, and a session reads it before it reads code. Findings from analysis
and debugging go to `keph:/queue/findings/` while the work is still going on. There is
no inbox for raw material; external sources are to be linked under `docs/sources/`.

This is what makes the three cheap to run. A review does not re-read the
repository, a diagnosis does not re-derive what a previous session already
established, and planning starts from what the project knows rather than from a
fresh analysis. The producers `/k-docs-code`, `/k-docs-tools` and `/k-doc-inventory`
write into it, and `/k-danke` collects the findings of a session.

## The same picture, filled in

What sits behind the two outer boxes: on the left, the means are shipped and
project-owned at once, and `k-playbook briefing` resolves what actually applies.
On the right, the documentation and the findings live in the project collection,
reached through MCP.

```mermaid
flowchart LR
    Guidelines["Guidelines"] --> Effective
    Skills["Commands · skills"] --> Effective
    Recipes["Review recipes"] --> Effective
    Scanners["Scanners · tool matrix"] --> Effective

    Effective["Effective set<br>shipped plus project-owned,<br>resolved by k-playbook briefing"]

    Effective --> Build
    Effective --> Diagnose
    Effective --> Quality

    Build["1 · Building<br>implementation planning<br>solution engineering<br>code generation"]
    Diagnose["2 · Diagnosis<br>root cause analysis<br>troubleshooting<br>solution and its presentation"]
    Quality["3 · Quality<br>code quality analysis<br>code review · audits<br>remediation"]

    Build <--> MCP
    Diagnose <--> MCP
    Quality <--> MCP

    MCP["MCP<br>reads and writes"]

    MCP --- Docs["Project documentation<br>keph:/docs/ · generated and manual<br>full-text search by Kephalaion"]
    MCP --- Findings["Findings<br>keph:/queue/findings/"]
```
