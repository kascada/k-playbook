---
description: Zeigt den Stand der Projektdoku unter keph:/docs/ — Inventar, Doku aus dem Code, Steckbriefe der Libraries und Tools, Handdoku —, meldet Lücken, alte Köpfe, fehlende oder abweichende README und Abweichungen der Steckbriefe vom Inventar und bietet die Erzeuger an; code startet keinen Lauf, sondern reiht den vollen Lauf der Code-Doku als Doku-Auftrag ein, den /k-docs-code abarbeitet; mit alle laufen Inventar und Tools nacheinander, die Code-Doku wird eingereiht, danach die README aus den Vorlagen; include nimmt Skriptorte außerhalb des Scans nach Bestätigung in docs.include auf. Ohne Wahl read-only. Dünne Hülle über dem Text k-playbook:/commands/k-docs.md.
argument-hint: "[status|inventory|code|tools|alle|include] [zusatz-pfad nur bei tools und alle | pfade bei include]"
# model: github-copilot/gpt-5.5
allowed-tools: [Read, Write, Edit, Bash, Glob, Grep, WebFetch, TodoWrite, mcp__k-playbook__k_playbook_briefing, mcp__k-playbook__k_playbook_doc_read, mcp__k-playbook__k_playbook_doc_list, mcp__k-playbook__k_playbook_doc_grep, mcp__k-playbook__k_playbook_doc_done, mcp__k-playbook__k_playbook_doc_create, mcp__k-playbook__k_playbook_docs_checkout, mcp__k-playbook__k_playbook_docs_publish, mcp__k-playbook__k_playbook_docs_readme, mcp__k-playbook__k_playbook_docs_exclude_add, mcp__k-playbook__k_playbook_docs_include_add, mcp__k-playbook__k_playbook_docs_scope, mcp__k-playbook__k_playbook_docs_orders, mcp__k-playbook__k_playbook_docs_order_add, mcp__kephalaion__list, mcp__kephalaion__read, mcp__kephalaion__write]
---

# k-docs

Der Text dieses Commands steht unter `k-playbook:/commands/k-docs.md`. Lies ihn
nach der Verweisregel aus dem Briefing — MCP `k_playbook_doc_read` mit dem Verweis als
`ref`, ersatzweise `k-playbook read k-playbook:/commands/k-docs.md` in der
Shell — und befolge ihn. Das Argument des Aufrufs ist `$ARGUMENTS`; ist es leer, wurde
keins übergeben. Diese Datei selbst enthält sonst nichts.
