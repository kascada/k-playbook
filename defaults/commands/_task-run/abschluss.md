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
(`cd` und `pwd -P`). Ohne Diff (`DIFF_ENABLED=false` oder Ausführung ausdrücklich ohne
Snapshot) erfasse nur den Pfad, **ohne Git-Aufruf**. Anforderungen eines ausdrücklichen
`## Ausführungskontext` gelten unabhängig davon weiter.

Mit Diff ermittle auch Art und Wert von HEAD: die volle Branch-Ref (`git symbolic-ref --quiet
HEAD` in `EXEC_ROOT`, nur `refs/heads/…`) oder bei detached HEAD die volle Commit-Kennung
(`git rev-parse --verify HEAD^{commit}`). Unterscheide detached HEAD von einem Git-Fehler;
bei nicht prüfbarem Rahmen nicht delegieren. Bei erneutem 5c denselben Ausgangsrahmen prüfen,
nicht still ersetzen. Ein vorgegebener `Work branch` muss der ermittelten Branch-Ref entsprechen.

## Abschlussrahmen nach Ausführung speichern

In 5f, nach bestätigtem `Status: erfolgreich`, Revisionsabgleich und Etappenprüfung, aber
**vor** dem Ausführungskopf und dem Review: Prüfe die Sperre und ermittle den Rahmen in
`EXEC_ROOT` erneut. Kanonischer Pfad, Art von HEAD und ggf. Branch-Ref müssen unverändert
sein. Nur hier darf sich bei durchgehend detached HEAD die Commit-Kennung ändern: Ein
legitimer Task-Commit baut auf dem vor der Delegation ermittelten Commit auf (`git merge-base
--is-ancestor <HEAD-vorher> <HEAD-nachher>` in `EXEC_ROOT` muss erfolgreich sein) und muss
zur gerade bestätigten Ausführung gehören. Prüfe dafür, dass der Auftrag das Committen
erlaubte und der tatsächliche Commit-Bereich zur gemeldeten Ausführung passt (Git-Log ohne
Diff). Bei Abweichung, Git-Fehler oder ungeklärter Zuordnung anhalten, keinen Ausführungskopf
oder Review schreiben und keinen Branch wechseln.

Speichere den bestätigten **Nachstand** mit dem Ausführungskopf als einzeiliges `RAHMEN_JSON`:
`root` (kanonischer Pfad), `headKind` (`branch` oder `detached`), `head` (volle Ref bzw.
Commit-Kennung), `snapshot` (unveränderte Task-Basis) und `scope` (`REVIEW_SCOPE`). Ohne Diff
sind `headKind`, `head`, `snapshot` und `scope` alle `null`. Keine Werte aus der Rückgabe des
Sub-Agenten übernehmen. Ab jetzt gilt genau dieser Rahmen; ein späterer detached Commit ist
eine Abweichung, auch wenn er auf dem gespeicherten aufbaut.

## Abschlussrahmen prüfen

Prüfe die Sperre und den gespeicherten Abschlussrahmen aus 5f, Schritt 2. Der kanonische
Pfad von `EXEC_ROOT` muss exakt mit `root` übereinstimmen. Bei einem Rahmen ohne Diff
(`headKind`, `head`, `snapshot` und `scope` sind `null`) prüfe nur den Pfad, ohne Git-Aufruf.
Sonst müssen auch Art und Wert von HEAD (volle Branch-Ref oder detached Commit, ermittelt
wie in 5c) exakt mit `headKind` und `head` übereinstimmen. Beim ausdrücklich bestätigten
Alt-Abschluss nach `nicht-abgeschlossen.md` prüfst du nur die Sperre und die Revisionskette;
es gibt dort keinen Rahmen zu prüfen oder nachzutragen.
Zwei Branches mit demselben Commit oder Tree gelten nicht als gleich. Bei Abweichung oder
nicht prüfbarem Rahmen: „Abschluss blockiert“. Weder Branch wechseln noch einen anderen
Rahmen übernehmen, auch nicht nach „(b) trotzdem weiter“. Prüfe den Rahmen erneut unmittelbar
vor der Abschlussmeldung und dem Verschieben. Ein bereits gespeicherter älterer Rahmen mit
Branch oder Commit und `snapshot: null` behält seine HEAD-Prüfung.

## Gesamtdiff zum Abschluss

Nach allen automatischen oder manuellen Änderungen: Ist im Rahmen ein `SNAPSHOT` gespeichert,
ist der Gesamtdiff vom Task-Snapshot bis zum aktuellen Arbeitsbaum Pflicht. Auch ein gültiger
Fix-Diff oder ein früherer Gesamtdiff ersetzt ihn nicht. `REVIEW_SCOPE` bleibt unverändert.
Ist ein gespeicherter Snapshot nicht als Tree in `EXEC_ROOT` verfügbar oder ist Git jetzt
nicht verfügbar, ist der Abschluss blockiert; keinen Ersatz-Snapshot bilden. Bei gespeichertem Rahmen entfällt
der Abschlussdiff nur mit `snapshot: null` (im Ergebnis nennen). Der ausdrücklich bestätigte
Alt-Abschluss ohne Rahmen überspringt dieses Modulstück und verwendet den dokumentierten Stand.

Beim späteren Abschluss muss der geprüfte `ABSCHNITT` vor der Delegation bis zum
Dokumentende reichen; sonst läge ein angehängter Pflichtdiff außerhalb dieses Laufs und der
Abschluss ist blockiert.

Delegiere nur Teil 1 von `DIFF_REVIEW_MODULE` (Verweis aus Schritt 4, bei Bedarf direkt
`k-playbook:/commands/_task-run/diff-review.md`), mit `TASK_REF`, `REVISION`, `projectDir`,
`EXEC_ROOT`, geprüftem Rahmen, Typ `Abschlussdiff`, Basis `SNAPSHOT` und `REVIEW_SCOPE`.
Kein Rezept, kein weiteres Review und keine Änderung am offenen Befundbestand. Vor und nach
der Delegation `^### Diff: Geänderte Dateien$` zählen und `REVISION` nach der Revisionskette
übernehmen. Nur `Diff: geschrieben` und genau eine neue Überschrift bestätigen den Pflichtdiff.
Bei `foreign_change` gilt die bestehende Rückfrage; beim Fortsetzen erst den Rahmen und
beim späteren Abschluss den `ABSCHNITT` für die neue Revision erneut prüfen. Bei anderem
Fehlschlag gilt „Abschluss blockiert“.

Falls vor dem Anhängen ein geprüfter `ABSCHNITT` vorlag, ist er danach nicht mehr aktuell. Prüfe ihn
nach `nicht-abgeschlossen.md`, „Abschnitt und Rahmen nachweisen“, mit der neuen `REVISION`
und derselben `ZEILE` erneut. Derselbe gespeicherte Rahmen und die bisherigen Abschnittsgrenzen
müssen bestehen bleiben; nur das bisherige Dokumentende darf durch den angehängten Diff
wachsen. Bestätige mit einer vollständigen Trefferliste derselben Revision, dass die neue
Zeile `### Diff: Geänderte Dateien` ab dem bisherigen Dokumentende und innerhalb des so
bestätigten Abschnitts außerhalb von Codeblöcken liegt. Sonst gilt „Abschluss blockiert“.
Ein Lesergebnis aus der früheren Revision nicht weiterverwenden.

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
beim späteren Abschluss), verwende den `ABSCHNITT` der aktuellen `REVISION`. Fehlt er,
ermittle ihn nach `nicht-abgeschlossen.md`, „Abschnitt und Rahmen nachweisen“ (in 5f
nur die Leseprüfung). Starte damit den Befund-Leser. Ein Ergebnis aus der vorherigen
Alt-Abschlussabfrage darfst du nur bei unverändertem `ABSCHNITT` samt `REVISION`
weiterverwenden. Lies als Hauptkontext keinen Bericht. Bei `Review: Abschnitt nicht
verifiziert` ist der Abschluss blockiert. Bei `Review: kein Abschnitt` nichts sammeln,
bei `Review: Bestand nicht lesbar` oder formwidriger Rückgabe die fehlenden Befunde
ausdrücklich nennen, nicht als leeren Bestand ausweisen.

## Befund-Leser

General-Purpose-Sub-Agent (OpenCode: `general`, Claude Code: `general-purpose`), reines
Nachschlagen ohne Briefing: `k-playbook:/commands/_task-run/befund-leser.md`, `TASK_REF`,
`projectDir` und `ABSCHNITT` ausdrücklich mit `ZEILE`, `ENDE`, den Codeblockbereichen und
`REVISION`. Er liefert den letzten Bestand genau dieses Abschnitts, bei Alt-Läufen ggf.
den letzten Review-Abschnitt. Prüfe sein Rückgabeformat; fehlende Hinweiszeilen werden nicht
als Todo gesammelt. Er schreibt nichts und liefert keine neue Revision.

## Verschieben, Pfade, Snapshot

Prüfe Sperre und Rahmen erneut. Erst nach bestätigtem Pflichtdiff, bei ausdrücklich ohne
Snapshot gespeichertem Rahmen oder beim ausdrücklich bestätigten Alt-Abschluss hänge beim
späteren Abschluss nach 5a, Option (a), mit `k_playbook_doc_append` und
`since_revision: REVISION` an (vorher zählen nach Revisionskette):

```text
**Status nach Review:** abgeschlossen vom Nutzer (<now.date>)
```

Beim Alt-Abschluss ergänze in derselben Zeile `— nur dokumentierter Review-/Diff-Stand,
kein geprüfter Endstand` (einzeilig). Ohne bestätigtes Anhängen nicht verschieben. Danach:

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
3. Snapshot freigeben — nur bei geprüftem Git-Rahmen. Beim Alt-Abschluss und bei einem
   Rahmen ohne Git entfällt dieser Schritt vollständig. Sonst wird die Ref mit dem
   Verschieben nach `done/` entfernt:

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
