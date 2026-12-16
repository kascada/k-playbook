---
title: Task ausgeführt, nicht abgeschlossen
description: Modul für /k-task-run, vom Hauptkontext gelesen, wenn in 5a die Kennzeile „ausgeführt“ eines Tasks trifft — die Rückfrage mit den Optionen abschließen oder anhalten, und was „abschließen“ tut (Befund-Leser, Status nach Review, Abschluss ohne erneute Ausführung).
---

# Task ausgeführt, nicht abgeschlossen

Dieses Modul liest der Hauptkontext von `/k-task-run`, wenn in 5a die Kennzeile „ausgeführt“
eines Tasks **trifft**: Der Task ist ausgeführt, aber nicht abgeschlossen — nach der
Stopp-Abfrage in 5f angehalten, oder eine Sitzung endete zwischen Kopf und `done/`. Er hat
`TASK_REF`, `TASK_FILE`, `REVISION` und die Zeilennummer `ZEILE` der letzten Kennzeile
„ausgeführt“, die trifft. Der Task wird weder gelesen noch erneut ausgeführt.

Fertig-Meldung (`Rückfrage: nicht abgeschlossen`), dann:

```
<TASK_FILE>: bereits ausgeführt, nicht abgeschlossen — Review, sein Ergebnis oder
kritische Befunde offen (siehe ## Ausführung).

Wie weiter?
  (a) abschließen  - offene Punkte erledigt oder akzeptiert, Task wandert nach done/
  (b) anhalten     - der Lauf endet hier, keine weiteren Tasks
```

- (a): Suche mit `k_playbook_doc_grep` und Zeilennummern nach
  `^<!-- k-task-run: abschlussrahmen <TASK_FILE> (.+) -->$` (Punkte im Dateinamen maskieren,
  Revisionsabgleich). Nur der Eintrag unmittelbar nach `ZEILE` zählt. Prüfe, dass alle
  Felder gemäß 5f, Schritt 2, vorhanden und gültig sind. Fehlt der Rahmen (auch bei
  Alt-Läufen) oder ist er uneindeutig: nach `abschluss.md`, Abschnitt „Abschluss blockiert“,
  anhalten. Nicht den gerade ausgecheckten Branch oder eine ältere Kennzeile übernehmen.
- Löse bei (a) `EXEC_ROOT` lesend nach `ausfuehrungskontext.md` aus `Target repo` in
  `## Ausführungskontext` auf (`section`, erster Treffer, Revisionsabgleich), sonst gilt
  die Projektwurzel. Führe dabei keinen Branch-Preflight mit Wechsel oder Anlage aus.
  Übernimm `SNAPSHOT` und `REVIEW_SCOPE` ausschließlich aus dem gespeicherten Rahmen.
  Weiter mit `abschluss.md` wie in 5f, Schritt 6: Rahmen prüfen, ggf. Pflichtdiff schreiben,
  letzten gültigen offenen Befundbestand mit dem Befund-Leser und `ZEILE` lesen und den
  Abschluss vollziehen. Bestätigt behobene Befunde kommen nicht erneut in die Todo-Abfrage.
  Die Abschlussmeldung schreibt allein `abschluss.md` nach seinen Prüfungen. 5f.1 läuft
  nicht; steht dort `PR required: true`, nennt der Command den PR als offenen Schritt.
  Erst nach erfolgreichem Abschluss weiter mit dem nächsten Task.
- (b): Der Lauf endet, keine weiteren Tasks.

Kein automatisches Beheben, kein erneutes Review, keine erneute Ausführung.
