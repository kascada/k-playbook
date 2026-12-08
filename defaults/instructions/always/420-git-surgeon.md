---
title: "Teil-Commits mit git-surgeon"
description: "Nimmt ein Commit nur einen Teil des Arbeitsbaums auf, wird git-surgeon über den Skill git-surgeon benutzt; Verwerfen und Umschreiben damit nur auf ausdrückliches Wort des Nutzers."
---

## Teil-Commits mit git-surgeon

Soll ein Commit nur einen Teil der Änderungen im Arbeitsbaum aufnehmen (Änderungen anderer
Sitzungen, mehrere Themen), nimm `git-surgeon` über den Skill `git-surgeon` statt `git add -A`
oder `git add -p`. Das sagt, womit du committest, nicht ob. Für den Gebrauch von git-surgeon gilt:

- Ohne eigene Freigabe: `hunks`, `show`, `stage`, `unstage`, `commit`.
- Nur wenn der Nutzer genau diesen Eingriff verlangt („räum auf“ reicht nicht): `discard`,
  `undo`, `undo-file`, `commit-to` und was Historie umschreibt (`fold`, `amend`, `reword`,
  `squash`, `split`, `move`) — nie auf gepushten Commits, mit Rebase nur, während du die Sperre
  des Arbeitsbaums hältst.
- Nie: `git-surgeon update` und `git-surgeon install-skill`; das macht k-playbook.
- Fehlt git-surgeon, arbeitest du mit git weiter.

Lies `k-playbook:/instructions/on-demand/git-surgeon.md`, bevor du damit verwirfst oder
umschreibst und wenn ein Aufruf scheitert.
