---
description: Regelmäßige Wartung des Projekts in einem Aufruf — zuerst der Wartungslauf ohne KI (k-playbook maintain über das MCP-Werkzeug k_playbook_maintain), dann alle Befunde in keph:/queue/findings/ einordnen (der Text von /k-befunde-einordnen, in mehreren Läufen, bis keiner mehr drankommt), zuletzt die offenen Doku-Aufträge für code abarbeiten (der Text von /k-docs-code); Aufträge aus dem Einordnen warten ihre Frist ab und stehen mit Restzeit im Abschluss. Nimmt kein Argument. Dünne Hülle über dem Text k-playbook:/commands/k-maintenance.md.
# model: github-copilot/gpt-5.5
allowed-tools: [Read, Write, Edit, Bash, Glob, Grep, TodoWrite, mcp__k-playbook__k_playbook_briefing, mcp__k-playbook__k_playbook_maintain, mcp__k-playbook__k_playbook_findings_check, mcp__k-playbook__k_playbook_doc_read, mcp__k-playbook__k_playbook_doc_list, mcp__k-playbook__k_playbook_doc_grep, mcp__k-playbook__k_playbook_doc_create, mcp__k-playbook__k_playbook_doc_append, mcp__k-playbook__k_playbook_doc_replace, mcp__k-playbook__k_playbook_doc_done, mcp__k-playbook__k_playbook_todo_list, mcp__k-playbook__k_playbook_todo_add, mcp__k-playbook__k_playbook_todo_update, mcp__k-playbook__k_playbook_docs_checkout, mcp__k-playbook__k_playbook_docs_publish, mcp__k-playbook__k_playbook_docs_exclude_add, mcp__k-playbook__k_playbook_docs_scope, mcp__k-playbook__k_playbook_docs_orders, mcp__k-playbook__k_playbook_docs_orders_split, mcp__kephalaion__list, mcp__kephalaion__read, mcp__kephalaion__search, mcp__kephalaion__create, mcp__kephalaion__write, mcp__kephalaion__rename, mcp__kephalaion__delete]
---

# k-maintenance

Der Text dieses Commands steht unter `k-playbook:/commands/k-maintenance.md`. Lies ihn
nach der Verweisregel aus dem Briefing — MCP `k_playbook_doc_read` mit dem Verweis als
`ref`, ersatzweise `k-playbook read k-playbook:/commands/k-maintenance.md` in der
Shell — und befolge ihn. Das Argument des Aufrufs ist `$ARGUMENTS`; ist es leer, wurde
keins übergeben. Diese Datei selbst enthält sonst nichts.
