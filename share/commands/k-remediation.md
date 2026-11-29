---
description: Geht ein Ergebnis unter keph:/results/review/ Bündel für Bündel durch, legt nach Freigabe Tasks an, auch Sammeltasks für kleine Bündel, und hakt im Ergebnis ab. Dünne Hülle über dem Text k-playbook:/commands/k-remediation.md.
argument-hint: "[keph:/results/review/<datei>.md]"
# model: github-copilot/gpt-5.5
allowed-tools: [Read, Write, Edit, Bash, Glob, Grep, TodoWrite, mcp__k-playbook__k_playbook_briefing, mcp__k-playbook__k_playbook_doc_read, mcp__k-playbook__k_playbook_doc_grep, mcp__k-playbook__k_playbook_doc_list, mcp__k-playbook__k_playbook_task_create, mcp__kephalaion__list, mcp__kephalaion__read, mcp__kephalaion__write]
---

# k-remediation

Der Text dieses Commands steht unter `k-playbook:/commands/k-remediation.md`. Lies ihn
nach der Verweisregel aus dem Briefing — MCP `k_playbook_doc_read` mit dem Verweis als
`ref`, ersatzweise `k-playbook read k-playbook:/commands/k-remediation.md` in der
Shell — und befolge ihn. Das Argument des Aufrufs ist `$ARGUMENTS`; ist es leer, wurde
keins übergeben. Diese Datei selbst enthält sonst nichts.
