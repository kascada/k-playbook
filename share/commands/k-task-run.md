---
description: Führt Tasks aus der Projekt-Collection aus — ohne Argument die eigenen offenen Tasks in Nummernreihenfolge, mit Argument einen keph:-Verweis oder eine Tasknummer; ungeprüfte Tasks gehen vorher ungefragt durch /k-task-refine, mit dem Wort norefine nicht. Nimmt vor der ersten Änderung die Sperre des Arbeitsbaums bei k-playbook und wartet, solange ein anderer Lauf im Projekt sie hält. Ausführung, Diff und Code-Review laufen in Sub-Agenten, die ihre Ergebnisse selbst an den Task anhängen; ein erfolgreich abgeschlossener Task wandert nach done/, sofern kein kritischer Review-Befund den Lauf vorher anhält. Dünne Hülle über dem Text k-playbook:/commands/k-task-run.md.
argument-hint: "[ref-or-number] [norefine]"
# model: github-copilot/gpt-5.5
allowed-tools: [Read, Write, Edit, Bash, Glob, Grep, TodoWrite, Task, Agent, mcp__k-playbook__k_playbook_briefing, mcp__k-playbook__k_playbook_doc_read, mcp__k-playbook__k_playbook_doc_list, mcp__k-playbook__k_playbook_docs_order_add, mcp__k-playbook__k_playbook_doc_grep, mcp__k-playbook__k_playbook_doc_append, mcp__k-playbook__k_playbook_doc_replace, mcp__k-playbook__k_playbook_doc_set_field, mcp__k-playbook__k_playbook_doc_done, mcp__k-playbook__k_playbook_doc_reopen, mcp__k-playbook__k_playbook_doc_create, mcp__k-playbook__k_playbook_notify, mcp__k-playbook__k_playbook_todo_add, mcp__k-playbook__k_playbook_todo_list, mcp__k-playbook__k_playbook_lock, mcp__kephalaion__list, mcp__kephalaion__write]
---

# k-task-run

Der Text dieses Commands steht unter `k-playbook:/commands/k-task-run.md`. Lies ihn
nach der Verweisregel aus dem Briefing — MCP `k_playbook_doc_read` mit dem Verweis als
`ref`, ersatzweise `k-playbook read k-playbook:/commands/k-task-run.md` in der
Shell — und befolge ihn. Das Argument des Aufrufs ist `$ARGUMENTS`; ist es leer, wurde
keins übergeben. Diese Datei selbst enthält sonst nichts.
