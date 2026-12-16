---
description: Zeigt die eigene Post — nennt die Zahl der neuen Nachrichten, zeigt sie auf Wunsch und fragt je Nachricht, ob sie abgelegt oder gelöscht wird; mit einem User, wahlweise einer Ziel-Collection und einem Text sendet er eine Nachricht, direkt in der eigenen Collection, sonst über den Ausgang keph:/queue/post/. Dünne Hülle über dem Text k-playbook:/commands/k-post.md.
argument-hint: "[alle | ausgang | <user> [<hub>:<collection>] [text]]"
# model: github-copilot/gpt-5.5
allowed-tools: [Bash, mcp__k-playbook__k_playbook_briefing, mcp__k-playbook__k_playbook_doc_read, mcp__k-playbook__k_playbook_post_send, mcp__k-playbook__k_playbook_post_list, mcp__k-playbook__k_playbook_post_read, mcp__k-playbook__k_playbook_post_done, mcp__k-playbook__k_playbook_post_delete]
---

# k-post

Der Text dieses Commands steht unter `k-playbook:/commands/k-post.md`. Lies ihn
nach der Verweisregel aus dem Briefing — MCP `k_playbook_doc_read` mit dem Verweis als
`ref`, ersatzweise `k-playbook read k-playbook:/commands/k-post.md` in der
Shell — und befolge ihn. Das Argument des Aufrufs ist `$ARGUMENTS`; ist es leer, wurde
keins übergeben. Diese Datei selbst enthält sonst nichts.
