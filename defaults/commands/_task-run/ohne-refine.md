---
title: Ohne Task-Refine
description: Modul für /k-task-run, vom Hauptkontext gelesen in Schritt 3, wenn ein ungeprüfter Task aus dem automatischen Refine zurückfiel (mit norefine nie) — die Rückfrage trotzdem ausführen, abbrechen oder zuerst reviewen, mit Grund je Task, und warum sie eine Rückfrage und kein Abbruch ist.
---

# Ohne Task-Refine

Dieses Modul liest der Hauptkontext von `/k-task-run` in Schritt 3, wenn nach dem
automatischen Refine mindestens ein gesammelter Task kein `## Review-Log` trägt, weil er
zurückfiel — sein `Ergebnis` ist nicht `geprüft` (etwa `keine-subagenten`, eine gescheiterte
OpenCode-Session oder eine abgelehnte Rückfrage). Es betrifft nur diese Tasks, volle wie
leichte, jeden mit dem Grund (etwa `014-setup-tts.md — light, Refine: keine-subagenten`); alle
stehen in derselben einen Rückfrage. Er hat die betroffenen Tasks.

Mit `norefine` wird dieses Modul nicht gelesen: Das Wort ist die Entscheidung des Nutzers, die
Tasks laufen ohne Refine und ohne diese Rückfrage.

Die Fertig-Meldung (`Rückfrage: ohne Task-Refine`) ist schon gesendet. Nenne die betroffenen
Tasks in **einer** Nachricht und frage:

```
Ohne Task-Refine:
  - 014-setup-tts.md — Refine: keine-subagenten
  - 015-integrate-tts.md — light, Refine: abgebrochen

Diese Tasks wurden nicht mit /k-task-refine gegengelesen.
Trotzdem ausführen? (ja / nein / zuerst reviewen)
```

- `ja` — weiter mit Schritt 4.
- `nein` — abbrechen, nichts ausführen.
- `zuerst reviewen` — abbrechen und wörtlich `/k-task-refine <TASK_REF>` je Task nennen,
  danach `/k-task-run` erneut starten. Den Task-Refine-Command nicht selbst aufrufen.

Ein fehlender Block heißt: nie durch Task-Refine gegangen. Das bleibt eine Rückfrage und kein
Abbruch: Ein von Hand geschriebener Task kann sachlich in Ordnung sein — das entscheidet der
Nutzer.
