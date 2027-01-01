---
description: Legt aus dem laufenden Gespräch einen Task an und bietet in der Entwurfsbestätigung Refine im Hintergrund an. Mit light oder auf ausdrücklichen Wunsch wird der Entwurf nicht erfragt und das leichte Refine startet im Hintergrund. Nur ein abschließendes Wort run beauftragt die Ausführung. Dünne Hülle über dem Text k-playbook:/commands/k-task-create.md.
argument-hint: "[short-name] [light] [run]"
# model: github-copilot/gpt-5.5
allowed-tools: [Read, Bash, Glob, Grep, Task, Agent, mcp__k-playbook__k_playbook_briefing, mcp__k-playbook__k_playbook_doc_read, mcp__k-playbook__k_playbook_task_create, mcp__k-playbook__k_playbook_task_split, mcp__k-playbook__k_playbook_split_status, mcp__k-playbook__k_playbook_doc_list, mcp__k-playbook__k_playbook_doc_grep, mcp__k-playbook__k_playbook_doc_replace, mcp__k-playbook__k_playbook_doc_set_field, mcp__k-playbook__k_playbook_refine_lease, mcp__k-playbook__k_playbook_notify, mcp__kephalaion__read]
---

# k-task-create

Der Text dieses Commands steht unter `k-playbook:/commands/k-task-create.md`. Lies ihn
nach der Verweisregel aus dem Briefing — MCP `k_playbook_doc_read` mit dem Verweis als
`ref`, ersatzweise `k-playbook read k-playbook:/commands/k-task-create.md` in der
Shell — und befolge ihn. Das Argument des Aufrufs ist `$ARGUMENTS`; ist es leer, wurde
keins übergeben. Diese Datei selbst enthält sonst nichts.
