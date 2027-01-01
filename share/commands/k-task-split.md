---
description: Entwirft einen neuen Task-Verbund, teilt einen bestehenden Task auf oder löst mit detach einen subtask. Änderungen erst nach Bestätigung; nur ein abschließendes Wort run beauftragt die Ausführung. Dünne Hülle über dem Text k-playbook:/commands/k-task-split.md.
argument-hint: "[short-name|number|task-ref] [detach] [run]"
allowed-tools: [Read, Glob, Grep, Task, Agent, mcp__k-playbook__k_playbook_briefing, mcp__k-playbook__k_playbook_doc_read, mcp__k-playbook__k_playbook_doc_list, mcp__k-playbook__k_playbook_task_split, mcp__k-playbook__k_playbook_split_status, mcp__k-playbook__k_playbook_refine_lease]
---

# k-task-split

Der Text dieses Commands steht unter `k-playbook:/commands/k-task-split.md`. Lies ihn
nach der Verweisregel aus dem Briefing — MCP `k_playbook_doc_read` mit dem Verweis als
`ref`, ersatzweise `k-playbook read k-playbook:/commands/k-task-split.md` in der
Shell — und befolge ihn. Das Argument des Aufrufs ist `$ARGUMENTS`; ist es leer, wurde
keins übergeben. Diese Datei selbst enthält sonst nichts.
