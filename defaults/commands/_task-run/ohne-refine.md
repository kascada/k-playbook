---
title: Ohne Task-Refine
description: Modul für /k-task-run, vom Hauptkontext gelesen in Schritt 3, wenn ein ungeprüfter Task aus dem automatischen Refine zurückfiel (mit norefine nie) — die Rückfrage trotzdem ausführen, abbrechen oder zuerst reviewen, mit Grund je Task, und warum sie eine Rückfrage und kein Abbruch ist.
---

# Ohne Task-Refine

Dieses Modul liest der Hauptkontext von `/k-task-run` in Schritt 3, wenn nach dem
eigenen automatischen Refine dieses Runs mindestens ein gesammelter Task kein `## Review-Log` trägt, weil er
zurückfiel — sein `Ergebnis` ist nicht `geprüft` (etwa `keine-subagenten`, `abgebrochen`
oder eine abgelehnte Rückfrage). Es betrifft nur diese Tasks, volle wie
leichte, jeden mit dem Grund (etwa `014-setup-tts.md — light, Refine: keine-subagenten`); alle
stehen in derselben einen Rückfrage. Ein abgeschlossener erfolgloser Hintergrundversuch aus
Create zählt nicht als eigener Refine-Versuch dieses Runs. Bei einer noch offenen
Refine-Rückfrage nicht auf dieses Modul ausweichen.

Mit `norefine` wird dieses Modul nicht gelesen: Das Wort ist die Entscheidung des Nutzers, die
Tasks laufen ohne Refine und ohne diese Rückfrage.

Vor der Frage den aktuellen Prüfstatus und die Revision je betroffenem Task lesen; eine
bestehende eigene Revisionskette dabei unverändert abgleichen. Nur für diesen gezeigten
Stand gilt ein „ja“; Änderungen während der Rückfrage erkennt die spätere Neuprüfung.
Die Fertig-Meldung (`Rückfrage: ohne Task-Refine`) ist schon gesendet. Nenne die betroffenen
Tasks in **einer** Nachricht und frage:

```
Ohne Task-Refine:
  - 014-setup-tts.md — Refine: keine-subagenten
  - 015-integrate-tts.md — light, Refine: abgebrochen

Diese Tasks wurden nicht mit /k-task-refine gegengelesen.
Trotzdem ausführen? (ja / nein / zuerst reviewen)
```

- `ja` — für jeden betroffenen Task die gerade bestätigte Revision als
  `OHNE_REFINE_REVISION` merken (keine Änderung am Dokument), dann weiter mit Schritt 4.
  Diese Freigabe gilt nur für diesen Stand und diesen Lauf; bei unveränderter Revision
  übersteht sie Freigeben und erneutes Nehmen der Run-Sperre. Sie setzt nicht global
  `REFINE = nein`, gilt nicht für andere oder inzwischen geänderte Tasks und ersetzt keine
  Rahmenbestätigung.
- `nein` — abbrechen, nichts ausführen.
- `zuerst reviewen` — abbrechen und wörtlich `/k-task-refine <TASK_REF>` je Task nennen,
  danach `/k-task-run` erneut starten. Den Task-Refine-Command nicht selbst aufrufen.

Ein fehlender Block heißt: nie durch Task-Refine gegangen. Das bleibt eine Rückfrage und kein
Abbruch: Ein von Hand geschriebener Task kann sachlich in Ordnung sein — das entscheidet der
Nutzer.
