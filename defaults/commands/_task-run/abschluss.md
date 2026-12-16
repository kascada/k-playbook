---
title: Abschluss eines Tasks
description: Modul für /k-task-run, vom Hauptkontext gelesen in 5f, Schritt 6 — die Befunde des Tasks für Schritt 7 sammeln (samt Start des Befund-Lesers), den Task mit k_playbook_doc_done nach done/ verschieben (neue Revision, outcome_unknown), die geänderten Pfade gegen den Snapshot für den Doku-Nachzug merken und die Snapshot-Ref freigeben.
---

# Abschluss eines Tasks

Dieses Modul liest der Hauptkontext von `/k-task-run` in 5f, Schritt 6, für jeden Task, der nach
`done/` geht. Er hat `TASK_REF`, `TASK_STEM`, `EXEC_ROOT`, `SNAPSHOT` (oder keinen) und die
Liste `CHANGED_PATHS` des Laufs.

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
   Verschieben: mit `git for-each-ref --format='%(refname)'` unter genau diesem Präfix
   ermitteln, je Ref `git update-ref -d` in `EXEC_ROOT`. Bei Anhalten bleiben sie erhalten.
