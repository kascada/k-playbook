---
title: Abschluss eines Tasks
description: Modul für /k-task-run, vom Hauptkontext gelesen in 5f, Schritt 6 — den Gesamtdiff zum tatsächlichen Endstand schreiben lassen, die Befunde des Tasks für Schritt 7 sammeln (samt Start des Befund-Lesers), den Task mit k_playbook_doc_done nach done/ verschieben (neue Revision, outcome_unknown), die geänderten Pfade gegen den Snapshot für den Doku-Nachzug merken und die Snapshot-Ref freigeben.
---

# Abschluss eines Tasks

Dieses Modul liest der Hauptkontext von `/k-task-run` vor der Delegation in 5c zum Erfassen
und in 5f, Schritt 6, zum Abschließen. Beim Abschluss hat er `TASK_REF`, `TASK_STEM`,
`EXEC_ROOT`, den gespeicherten Rahmen und die Liste `CHANGED_PATHS` des Laufs.

## Abschlussrahmen erfassen

In 5c vor der ersten Delegation: Ermittle den kanonischen absoluten Pfad von `EXEC_ROOT`
(`cd` und `pwd -P`) und die volle Branch-Ref (`git symbolic-ref --quiet HEAD` in
`EXEC_ROOT`, nur `refs/heads/…`); bei detached HEAD stattdessen die volle Commit-Kennung
(`git rev-parse --verify HEAD^{commit}`). Unterscheide detached HEAD von einem Git-Fehler;
bei nicht prüfbarem Rahmen nicht delegieren. Bei erneutem 5c denselben Rahmen prüfen, nicht
still ersetzen. Ein vorgegebener `Work branch` muss der ermittelten Branch-Ref entsprechen.

Merke für 5f, Schritt 2, `RAHMEN_JSON` als einzeiliges JSON-Objekt mit `root`, `headKind`
(`branch` oder `detached`), `head` (volle Ref bzw. Commit-Kennung), `snapshot` (Tree-Kennung
oder `null` bei ausdrücklich ohne Snapshot bzw. `DIFF_ENABLED=false`) und `scope`
(`REVIEW_SCOPE` oder `null` ohne Snapshot). Keine Werte aus der Rückgabe des Sub-Agenten
übernehmen.

## Abschlussrahmen prüfen

Prüfe die Sperre und den gespeicherten Abschlussrahmen aus 5f, Schritt 2. Der kanonische
Pfad von `EXEC_ROOT` und Art und Wert von HEAD (volle Branch-Ref oder detached Commit,
ermittelt wie in 5c) müssen exakt mit `root`, `headKind` und `head` übereinstimmen.
Zwei Branches mit demselben Commit oder Tree gelten nicht als gleich. Bei Abweichung oder
nicht prüfbarem Rahmen: „Abschluss blockiert“. Weder Branch wechseln noch einen anderen
Rahmen übernehmen, auch nicht nach „(b) trotzdem weiter“. Prüfe den Rahmen erneut unmittelbar
vor der Abschlussmeldung und dem Verschieben.

## Gesamtdiff zum Abschluss

Nach allen automatischen oder manuellen Änderungen: Ist im Rahmen ein `SNAPSHOT` gespeichert,
ist der Gesamtdiff vom Task-Snapshot bis zum aktuellen Arbeitsbaum Pflicht. Auch ein gültiger
Fix-Diff oder ein früherer Gesamtdiff ersetzt ihn nicht. `REVIEW_SCOPE` bleibt unverändert.
Ist ein gespeicherter Snapshot nicht als Tree in `EXEC_ROOT` verfügbar oder ist Git jetzt
nicht verfügbar, ist der Abschluss blockiert; keinen Ersatz-Snapshot bilden. Nur wenn im
Rahmen `snapshot: null` gespeichert ist, entfällt der Abschlussdiff (im Ergebnis nennen).

Delegiere nur Teil 1 von `DIFF_REVIEW_MODULE` (Verweis aus Schritt 4, bei Bedarf direkt
`k-playbook:/commands/_task-run/diff-review.md`), mit `TASK_REF`, `REVISION`, `projectDir`,
`EXEC_ROOT`, geprüftem Rahmen, Typ `Abschlussdiff`, Basis `SNAPSHOT` und `REVIEW_SCOPE`.
Kein Rezept, kein weiteres Review und keine Änderung am offenen Befundbestand. Vor und nach
der Delegation `^### Diff: Geänderte Dateien$` zählen und `REVISION` nach der Revisionskette
übernehmen. Nur `Diff: geschrieben` und genau eine neue Überschrift bestätigen den Pflichtdiff.
Bei `foreign_change` gilt die bestehende Rückfrage; beim Fortsetzen erst den Rahmen erneut
prüfen. Bei anderem Fehlschlag gilt „Abschluss blockiert“.

## Abschluss blockiert

Konkreten Grund melden (bei falschem Branch den erwarteten und den gefundenen Rahmen),
Task als angehalten behandeln und nach 5g weiter. Keine Abschlussmeldung anhängen,
nicht nach `done/` verschieben, keine Refs freigeben, kein PR und kein weiterer Task.
„Trotzdem weiter“ akzeptiert offene Review-Punkte, nicht einen fehlenden Pflichtdiff oder
einen fremden Branch. Der Task bleibt für einen späteren Abschluss offen.

## Befunde sammeln

Für jeden Task vor dem Verschieben: Sammle aus dem letzten gültigen **offenen Bestand**
(ggf. vom Befund-Leser) die wichtigen und nach „(b) trotzdem weiter“ oder späterem
„(a) abschließen“ auch die kritischen Befunde. Hinweise bleiben separat, nur zur Anzeige.
Übernimm die Zeilen ohne interne IDs in der Form `<Ort> — <ein Satz>`. Ein ungültiges
Nachreview ändert diese Auswahl nicht. Ein angehaltener Task behält den Bestand im
Dokument; für Schritt 7 wird er erst nach ausdrücklichem Abschluss gesammelt.

Liegt kein Bestand im laufenden Kontext vor (etwa bei einem ungültigen Erstreview oder
beim späteren Abschluss), starte den Befund-Leser mit `ZEILE` der letzten zutreffenden
Kennzeile „ausgeführt“, falls nicht schon bei 5a erledigt. Lies als Hauptkontext keinen
Bericht. Bei `Review: kein Abschnitt` nichts sammeln, bei `Review: Bestand nicht lesbar`
oder formwidriger Rückgabe die fehlenden Befunde ausdrücklich nennen, nicht als leeren
Bestand ausweisen.

## Befund-Leser

General-Purpose-Sub-Agent (OpenCode: `general`, Claude Code: `general-purpose`), reines
Nachschlagen ohne Briefing: `k-playbook:/commands/_task-run/befund-leser.md`, `TASK_REF`,
`projectDir`, `ZEILE`. Er liefert den letzten Bestand des Ausführungsabschnitts, bei
Alt-Läufen ggf. den letzten Review-Abschnitt. Prüfe sein Rückgabeformat; fehlende Hinweiszeilen
werden nicht als Todo gesammelt. Er schreibt nichts, `REVISION` bleibt unverändert.

## Verschieben, Pfade, Snapshot

Prüfe Sperre und Rahmen erneut. Erst nach bestätigtem Pflichtdiff (oder wenn der gespeicherte
Rahmen ausdrücklich keinen Snapshot vorsieht) hänge beim späteren Abschluss nach 5a, Option (a),
mit `k_playbook_doc_append` und `since_revision: REVISION` an (vorher zählen nach Revisionskette):

```text
**Status nach Review:** abgeschlossen vom Nutzer (<now.date>)
```

Ohne bestätigtes Anhängen nicht verschieben. Danach:

1. `k_playbook_doc_done` mit `TASK_REF`. Die Antwort nennt den neuen Verweis unter `done/`
   (`TASK_REF_DONE`) und `revision` — das Verschieben erzeugt eine neue Revision, und sie ist
   ab jetzt `REVISION` für alles, was noch an diesen Task angehängt wird (Schritt 6).
   `foreign_change` gibt es hier nicht. `outcome_unknown` heißt nach
   `k-playbook:/instructions/on-demand/tasks.md`, „`outcome_unknown` je Operation“: mit
   `k_playbook_doc_list` (Sorte `tasks`, `done: true`, `number` = die Nummer aus dem
   Dateinamen von `TASK_REF`) nachsehen, ob das Dokument unter
   `done/` liegt, dann die Revision mit `k_playbook_doc_grep` und `count_only` unter
   `TASK_REF_DONE` holen; nicht noch einmal verschieben, solange es dort liegt. Ein
   `not_found` unter `TASK_REF_DONE` direkt nach dem Verschieben ist der Replica-Nachlauf.
2. Geänderte Pfade merken — nur die Namen, für den Doku-Nachzug in Schritt 7. Mit Snapshot
   vergleicht ein temporärer Index den Stand nach dem Task mit ihm, neu angelegte Dateien
   eingeschlossen; Inhalte kommen nicht in den Hauptkontext:

   ```bash
   if command -v git >/dev/null 2>&1; then
     (
       cd "<EXEC_ROOT>" || exit 1
       tmp_dir="$(mktemp -d)" || exit 1
       cp "$(git rev-parse --git-path index)" "$tmp_dir/index" 2>/dev/null || true
       GIT_INDEX_FILE="$tmp_dir/index" git add -A &&
         GIT_INDEX_FILE="$tmp_dir/index" git diff --cached --name-only "<SNAPSHOT>"
       status=$?
       rm -rf "$tmp_dir"
       exit "$status"
     )
   fi
   ```

   Die Ausgabe ergänzt `CHANGED_PATHS`, die Pfade aller Tasks dieses Laufs, relativ zur
   Ausführungswurzel. Ohne Snapshot gibt es diese Liste nicht; dann merkst du dir den Task als
   „Pfade unbekannt“.
3. Snapshot freigeben — die Ref wird mit dem Verschieben nach `done/` entfernt:

   ```bash
   if command -v git >/dev/null 2>&1; then
     git -C "<EXEC_ROOT>" update-ref -d "refs/k-task-run/<TASK_STEM>"
   fi
   ```

   Lösche außerdem die Hilfs-Refs dieses Tasks unter
   `refs/k-task-run-fixes/<TASK_STEM>/` (einschließlich `erst-nach`) nach erfolgreichem
   Verschieben: mit `git -C "<EXEC_ROOT>" for-each-ref --format='%(refname)' "refs/k-task-run-fixes/<TASK_STEM>/"`
   ermitteln und jede gelieferte Ref mit `git -C "<EXEC_ROOT>" update-ref -d "<ref>"`
   löschen. Bei Anhalten bleiben sie erhalten.
