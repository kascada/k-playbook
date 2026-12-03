---
description: Zeigt und pflegt die eigenen Anweisungen in diesem Projekt unter keph:/user/~/instructions/always/ und on-demand/ — Regeln, die nur für dich gelten und Mitgeliefertes und Projektregeln ergänzen, nie ersetzen; ohne Argument listen, mit einem Text eine neue Regel anlegen (erklärt always/ und on-demand/, schreibt erst nach Bestätigung), mit edit oder delete und einem Namen ändern oder löschen. Dünne Hülle über dem Text k-playbook:/commands/k-instructions.md.
argument-hint: "[text | edit <name> | delete <name>]"
# model: github-copilot/gpt-5.5
allowed-tools: [Bash, mcp__k-playbook__k_playbook_briefing, mcp__k-playbook__k_playbook_doc_read, mcp__kephalaion__list, mcp__kephalaion__read, mcp__kephalaion__create, mcp__kephalaion__write, mcp__kephalaion__delete]
---

# k-instructions

Der Text dieses Commands steht unter `k-playbook:/commands/k-instructions.md`. Lies ihn
nach der Verweisregel aus dem Briefing — MCP `k_playbook_doc_read` mit dem Verweis als
`ref`, ersatzweise `k-playbook read k-playbook:/commands/k-instructions.md` in der
Shell — und befolge ihn. Das Argument des Aufrufs ist `$ARGUMENTS`; ist es leer, wurde
keins übergeben. Diese Datei selbst enthält sonst nichts.
