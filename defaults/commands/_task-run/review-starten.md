---
title: Review starten
description: Modul für /k-task-run, vom Hauptkontext gelesen in 5f, Schritt 3 und 4 — das wirksame Review-Rezept aus dem Briefing bestimmen, den Review-Sub-Agenten mit seinen Werten starten, die Rückgabe auf Gültigkeit prüfen und die Revision setzen.
---

# Review starten

Dieses Modul liest der Hauptkontext von `/k-task-run` in 5f, wenn der Task den Kopf aus Schritt 2
trägt und `DIFF_ENABLED=true` mit Snapshot gilt. Er hat `TASK_REF`, `REVISION`, `EXEC_ROOT`,
`SNAPSHOT`, `REVIEW_SCOPE`, `DIFF_REVIEW_MODULE` und die Zeilen „Validierung“ aus der letzten
Rückgabe von Ausführung oder Behebung.

**3. Rezept bestimmen (einmal beim Erstreview)**, ohne es zu lesen: aus `documents.reviews` des Briefings der Eintrag
mit `ref` `k-playbook:/reviews/review-code.md`. So greift ein Overlay unter
`keph:/k-playbook/reviews/`.

- Vorhanden, Herkunft nicht `disabled`: `REVIEW_RECIPE = <ref>` — der Sub-Agent führt Teil 1
  und Teil 2 des Moduls aus.
- Herkunft `disabled` (leere projekteigene Datei): abgeschaltet. Der Sub-Agent führt nur
  Teil 1 aus; die Diff-Abschnitte bleiben, das Review entfällt, und Schritt 7 weist
  „Review: abgeschaltet“ aus. Eine Stopp-Abfrage aus dem Review gibt es dann nicht; meldet
  Teil 1 `Diff: fehlgeschlagen`, nennt Schritt 7 das dahinter.
- Fehlt der Eintrag: Der Sub-Agent führt ebenfalls nur Teil 1 aus. Das gilt als ungültiges
  Review (5f, Schritt 5).

`review.enabled` und `audit.enabled` steuern nur `/k-review` und `/k-audit` und wirken hier
nicht.

**4. Review-Sub-Agent.** Setze `REVIEW_TYP = Erstreview` für den ganzen Task bzw. für
`nur seit Fortsetzung`; verwende als Basis `SNAPSHOT`. Beim ersten Start sichere den Nachstand
als Tree mit temporärem Index wie in `snapshot.md`, aber **ohne** die Task-Ref zu ändern.
Halte ihn bis zum Abschluss mit `git -C "<EXEC_ROOT>" update-ref --no-deref`
unter `refs/k-task-run-fixes/<TASK_STEM>/<RUN>/erst-nach` fest (`RUN` = Revision des
Ausführungskopfs); die leere alte Kennung verlangt eine neue Ref.
Für einen Auftrag aus `fix-runde.md` dagegen ist `REVIEW_TYP = Nachreview`; Basis und
Nachstand sind `FIX_VOR` und `FIX_NACH`. Wiederholungen verwenden den gemerkten Auftrag;
bei wirksamem Rezept und abweichendem oder nicht prüfbarem Nachstand kein Review starten.
Fehlt die Fix-Vergleichsbasis, bleibt das ein eigener Stoppgrund. Die Prüfung nach
`fix-runde.md` gilt vor jedem Start und jeder Wiederholung eines Nachreviews.

Vor dem Start mit `k_playbook_doc_grep` und `count_only` zählen,
wie oft `^### Review: Befunde$` und die zum Typ passende Diff-Zeile (`^### Diff: Geänderte Dateien$`
für den Gesamtdiff, `^### Diff: Fix-Dateien$` für den Fix-Diff) im Task stehen; die
Revision aus dieser Antwort muss `REVISION` sein (Replica-Nachlauf nach
`k-playbook:/instructions/on-demand/tasks.md`). Dann einen neuen General-Purpose-Sub-Agenten
starten — nicht den ausführenden: Wer den Code geschrieben hat, prüft ihn nicht selbst. Er
bekommt:

- den Verweis `DIFF_REVIEW_MODULE` mit der Anweisung, das Modul mit `k_playbook_doc_read` zu
  lesen und zu befolgen,
- `TASK_REF` und `REVISION`, `projectDir` (`project.dir`), die Ausführungswurzel,
  `REVIEW_TYP`, Basis und Nachstand; beim Erstreview `REVIEW_SCOPE`, beim Nachreview
  den Umfang `nur Fix und unmittelbare Folgen` und `FIX_BEFUNDE`,
- die Zeilen „Validierung“ aus der letzten Rückgabe von Ausführung oder Behebung,
- `REVIEW_RECIPE` oder die Anweisung „nur Teil 1“.

Er fragt den Nutzer nicht und hängt seine Abschnitte selbst an den Task an. Seine Rückgabe
beschreibt das Modul; sie endet mit `Revision: <n>` oder `Foreign-Change: …`. Danach
dieselben Zeilen erneut zählen:

- Das Review ist **gültig**, wenn die Rückgabe dem Format des Moduls folgt — mit den Blöcken
  `Kritisch:` und `Wichtig:`, jeder mit Befundzeilen oder `keine` — und `### Review: Befunde`
  genau einmal mehr dasteht als vorher. Eine Rückgabe ohne `Wichtig:`-Block ist wie jede
  formwidrige kein gültiges Review. Nie gilt ein Lauf ohne das als „0 kritisch“. Der Block
  `Hinweise:` gehört zum Format, entscheidet aber nicht über die Gültigkeit: Fehlt er oder ist
  er formwidrig, oder stimmt die Zahl der Hinweise in `Review: …` nicht mit seinen Zeilen
  überein, bleibt das Review gültig; es gibt dann keine Hinweiszeilen, und die Zusammenfassung
  setzt hinter die Zeile „Review“ den Zusatz „— Hinweise nicht übermittelt“.
- Prüfe Typ, Umfang und Trees exakt gegen den Auftrag und die Zahlen für `Kritisch:`
  und `Wichtig:` gegen ihre Zeilen. Beim Nachreview müssen die passende Diff-Zeile und
  `Behoben:` vorhanden sein; jede aufgeführte ID muss eindeutig und in `FIX_BEFUNDE`
  enthalten sein. Eine Abweichung macht das Review ungültig.
- Die Diff-Abschnitte hat der Review-Lauf geschrieben, wenn die zum Typ passende Diff-Zeile
  genau einmal mehr dasteht. Ein Fix-Diff zählt nicht als Gesamtdiff.
- `REVISION` wird nach der Revisionskette gesetzt; `Foreign-Change:` führt zur Rückfrage aus
  Schritt 1, und nach „weiter“ läuft Schritt 4 erneut.

Nach einem gültigen Erst- oder Nachreview liest der Hauptkontext
`k-playbook:/commands/_task-run/befundbestand.md` und schreibt den Bestand fort. Erst danach
wertet er die Stoppgründe aus. Bei ungültigem Nachreview bleibt der letzte gültige Bestand
maßgeblich; hake die Runde nicht als geprüft ab und merke Auftrag und konkreten Stoppgrund
für die getrennte Wiederholungsoption. Bricht der Reviewer wegen fehlender Fix-Basis ab,
führe dies als eigenen Grund. Ein fehlgeschlagener Erstauftrag bleibt ein Erstreview.
