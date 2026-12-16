---
title: Behebung und begrenztes Nachreview
description: Gemeinsame Fix-Runde für automatisches Nachbessern und die Stopp-Abfrage; eigene Vergleichsbasis, unveränderliche Review-Eingaben und Stopp bei fehlenden Belegen.
---

# Behebung und begrenztes Nachreview

Dieses Modul liest der Hauptkontext für **jede** Behebung in `nachbessern.md` und bei
„(a) beheben lassen“ in `stopp-abfrage.md`. Er hat den bestätigten Rahmen aus 5f, Schritt 2, `TASK_REF`,
`TASK_STEM`, `REVISION`, `REVIEW_RECIPE`, `DIFF_REVIEW_MODULE` und die ausgewählten offenen
Befunde (`FIX_BEFUNDE`, mit ihren IDs). Der Task-Snapshot `SNAPSHOT` und `REVIEW_SCOPE`
bleiben unverändert. Dieses Modul startet kein Erstreview.

1. **Vor der Behebung.** Prüfe die Sperre. Sichere unmittelbar vor der Delegation den
   Stand `FIX_VOR`, einschließlich aller nicht committeten und nicht ignorierten
   ungetrackten Änderungen. Kopiere dafür den echten Index in ein frisches temporäres
   Verzeichnis und führe `git add -A` und `git write-tree` mit diesem Index aus:

   ```bash
   (
     cd "<EXEC_ROOT>" || exit 1
     d=$(mktemp -d) || exit 1
     trap 'rm -f -- "$d/index"; rmdir -- "$d"' EXIT
     idx=$(git rev-parse --git-path index) || exit 1
     if [ -e "$idx" ]; then cp -- "$idx" "$d/index" || exit 1; fi
     export GIT_INDEX_FILE="$d/index"
     git add -A && git write-tree
   )
   ```

   Halte den Tree mit `git -C "<EXEC_ROOT>" update-ref --no-deref "refs/k-task-run-fixes/<TASK_STEM>/<RUN>/<RUNDE>/vor" <FIX_VOR> ''`
   erreichbar. `<RUN>` ist die Revision des Ausführungskopfs, `<RUNDE>` eine je Behebungsversuch
   neue laufende Nummer (auch bei erneutem Start des Behebenden). Die leere alte Kennung
   verlangt eine neue Ref. Weder der echte Index noch der Arbeitsbaum noch
   `refs/k-task-run/<TASK_STEM>` werden geändert. Bei Fehler: keine Delegation, Stoppgrund
   „Fix-Vergleichsbasis fehlt“ mit konkretem Grund.
2. **Behebung.** Starte einen General-Purpose-Sub-Agenten, nicht den Reviewer, mit
   `k-playbook:/commands/_task-run/ausfuehrung.md`, Abschnitt „Behebung“, `TASK_REF`,
   `REVISION`, dem bestätigten Rahmen und `FIX_BEFUNDE`. Die Rückgabe hat das Format aus 5c;
   der Sub-Agent schreibt nicht in den Task. Merke `Validierung:` und die ausdrücklich
   nicht behobenen Befunde. Setze `REVISION` nach der Revisionskette.
3. **Nach der Behebung.** Prüfe die Sperre erneut. Sichere den Nachstand `FIX_NACH` mit
   demselben temporären Indexverfahren. Halte den Tree mit demselben `git -C "<EXEC_ROOT>" update-ref --no-deref`
   in der Ref derselben Runde mit Endung `/nach` fest, ebenfalls mit leerer alter Kennung.
   Gib den Review-Typ `Nachreview`, beide Tree-Kennungen, `FIX_BEFUNDE`, die Validierung und
   den Rahmen an `k-playbook:/commands/_task-run/review-starten.md`. Der Reviewer erhält
   damit eine in `EXEC_ROOT` direkt per Git lesbare Basis; keine OpenCode-CLI, kein
   Zugriff auf eine vorangegangene Sitzung und keine Kürzung des Fix-Diffs sind nötig.
   Mindestens bei `Status: erfolgreich` ist das Nachreview Pflicht, auch bei leerem Fix-Diff.
   Bei `teilweise` oder `blockiert` gelten zusätzlich die Fehlerregeln des aufrufenden
   Pfads; ist ein geänderter Nachstand gesichert und geht der Lauf weiter, prüfe ihn zuerst
   im Nachreview, ohne damit das technische Scheitern oder dessen Stopp aufzuheben.
4. **Prüfbarkeit und Wiederholung.** Merke den vollständigen Auftrag dieser Runde vor dem
   Start des Reviewers. Bei ungültiger Rückgabe: eigener Stoppgrund „kein gültiges
   Nachreview“ mit Begründung, auch ohne kritische Befunde. Fehlt ein Tree, lässt er sich
   nicht eindeutig der Runde zuordnen oder kann der Reviewer den vollständigen Fix-Diff
   nicht lesen: „Fix-Vergleichsbasis fehlt oder ist uneindeutig“, mit Begründung. Eine
   reine Wiederholung nimmt dieselben Trees, Befunde, Validierung und dasselbe Rezept;
   prüfe, ob beide Trees im Repo verfügbar und der Arbeitsbaum noch auf dem gesicherten
   Nachstand sind (Tree zur Kontrolle nach obigem Verfahren ermitteln, nicht als Ersatz
   verwenden). Ist der Auftrag nicht eindeutig wiederherstellbar, bleibt die Prüfung
   blockiert. Nie einen neuen Vor-Fix-Snapshot nachträglich bilden, aus dem Arbeitsbaum
   einen neuen Nachstand ableiten oder auf den Gesamtdiff als Review-Gegenstand ausweichen.

Die Fix-Refs dieses Tasks bleiben bis zum Abschluss erreichbar (`abschluss.md`); sie haben
keinen Einfluss auf den Gesamtdiff. Sperrverlust und `foreign_change` gehen immer in die
bestehende Rückfrage. Wird dort weitergemacht, wird nur der unterbrochene Schritt
fortgesetzt, nicht still eine weitere Behebung gestartet.
