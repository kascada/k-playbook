---
title: "Teil-Commits mit git-surgeon"
description: "Nimmt ein Commit nur einen Teil des Arbeitsbaums auf, wird git-surgeon über den Skill git-surgeon benutzt; Verwerfen und Umschreiben damit nur auf ausdrückliches Wort des Nutzers."
---

## Teil-Commits mit git-surgeon

Soll ein Commit nur einen Teil der Änderungen im Arbeitsbaum aufnehmen, nutze `git-surgeon`
über den Skill `git-surgeon`, nicht `git add -A` oder `git add -p`. Das regelt, womit du
committest, nicht ob. Fehlt git-surgeon, arbeite mit git. Für git-surgeon gilt:

- Ohne eigene Freigabe: `hunks`, `show`, `stage`, `unstage`, `commit`.
- Nur wenn der Nutzer genau den Eingriff verlangt: `discard`, `undo`, `undo-file`, `commit-to` und Historienumbau
  (`fold`, `amend`, `reword`, `squash`, `split`, `move`). Nie auf gepushten Commits; mit Rebase
  nur, solange du die Sperre des Arbeitsbaums hältst.
- Nie `git-surgeon update` oder `git-surgeon install-skill`.

Lies `k-playbook:/instructions/on-demand/git-surgeon.md` vor Verwerfen oder Umschreiben und
wenn ein Aufruf scheitert.
