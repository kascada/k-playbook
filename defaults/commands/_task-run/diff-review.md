---
title: diff-review
description: Ablauf des Review-Sub-Agenten von /k-task-run — den Diff eines Tasks gegen seinen Snapshot bilden, die Abschnitte mit k_playbook_doc_append an den Task anhängen, nach dem übergebenen Rezept prüfen und das Ergebnis samt Revision in festem Format zurückgeben.
---

# diff-review

Dieses Modul ist kein Review-Katalog-Rezept. Es beschreibt den Ablauf des
Review-Sub-Agenten von `/k-task-run`: beim Erstreview den Gesamtdiff gegen den Task-Snapshot,
beim Nachreview nur den Fix-Diff bilden, anhängen und prüfen. Beim Abschlussdiff bildet
und dokumentiert der Sub-Agent nur den Gesamtdiff zum tatsächlichen Endstand. Eingebunden
wird es nur von `/k-task-run`, in 5f; es liegt deshalb im Modulverzeichnis
`commands/_task-run/` dieses Commands. Der Hauptkontext von `/k-task-run` liest das Modul
nicht; er gibt dem Sub-Agenten nur den Verweis `k-playbook:/commands/_task-run/diff-review.md`,
und der liest ihn mit `k_playbook_doc_read`.

Das Rezept liefert Maßstab, Einstufung und Prüfkriterien. Beim Nachreview hat der unten
festgelegte Fix-Umfang Vorrang vor abweichenden Grenzen des Rezepts.

Überschriftenzeilen und Rückgabeformat sind der Vertrag zwischen diesem Modul und
`/k-task-run`: Der Command zählt die Überschriftenzeilen, um zu prüfen, ob ein Lauf seinen
Abschnitt geschrieben hat, und wertet die Rückgabe aus. Die Überschriftenzeilen stehen auch
in der Kennzeilen-Tabelle von `k-playbook:/instructions/on-demand/tasks.md`. Wer eines davon
ändert, zieht `k-playbook:/commands/k-task-run.md` und diese Tabelle im selben Zug nach.

## Eingaben

Der Hauptkontext übergibt:

- den `keph:`-Verweis des Task-Dokuments und seine aktuelle Revision,
- `projectDir` für die k-playbook-Werkzeuge: `project.dir` des Hauptkontexts,
- die Ausführungswurzel — sie gilt nur für `git`. Liegt sie woanders als `projectDir`
  (`Target repo` im `## Ausführungskontext`), bleibt `projectDir` trotzdem das Projekt.
- den Auftragstyp `Erstreview`, `Nachreview` oder `Abschlussdiff` sowie Basis und Nachstand
  als Tree-Kennungen in der Ausführungswurzel; bei Erstreview und Abschlussdiff ist die
  Basis der Task-Snapshot,
- bei Erstreview und Abschlussdiff den Umfang `ab Task-Beginn` oder `nur seit Fortsetzung`,
  beim Nachreview `nur Fix und unmittelbare Folgen` und `FIX_BEFUNDE`,
- beim `Abschlussdiff` den geprüften Abschlussrahmen, keinen festen Nachstand, kein Rezept
  und ausschließlich Teil 1,
- die Zeilen „Validierung“ aus der letzten Rückgabe von Ausführung oder Behebung, oder den
  Vermerk, dass es keine gibt,
- entweder den Verweis des wirksamen Rezepts (etwa `k-playbook:/reviews/review-code.md`) —
  dann laufen Teil 1 und Teil 2 — oder die Anweisung „nur Teil 1“.

## Verbundmodus: read-only Rückgabe

Nur die ausdrückliche Eingabe `REVIEW_MODE=controller` aktiviert diesen Modus; ohne
sie gelten alle folgenden Schritte und Rückgaben unverändert für den Einzel-Task.
Der Controller übergibt zusätzlich die Verweise aller ursprünglichen und ersetzenden
subtasks. Maßstab sind deren Beschreibungen zusammen mit dem parent task, jeweils ohne
Lauf-Abschnitte. Dieser Modus unterstützt `Erstreview` mit Teil 1 und Teil 2; nach einer
Korrektur prüft der Controller erneut den Gesamtdiff, nicht einen Fix-Diff.

Die folgenden Abweichungen gelten **für das ganze Modul**, auch für Teil 1, Teil 2,
„Rückgabe“ und „Abbruch“, und ersetzen dort die Schreib- und Rückgabeschritte:

- Keine Dokumentoperation schreibt; insbesondere kein `k_playbook_doc_append`, kein Zählen
  vor dem Anhängen und keine Revisionsfortschreibung. Allein der Controller schreibt über
  `k_playbook_split_event` am parent task. Der Review-Sub-Agent ruft auch dieses Werkzeug
  nicht auf und ändert weder Code noch Dateien.
- Beide Teile wie beschrieben bilden und prüfen, ihre Abschnitte aber nur als Text für
  `report` vorbereiten, nicht anhängen. Überschriften, Metadaten, Kürzungsregel, Rezept,
  vollständiger Diff als Prüfgegenstand und Build-/Testbelege bleiben verbindlich.
- Statt sämtlicher sonstiger Rückgabeformate genau ein JSON-Objekt ohne Codezaun liefern:

```json
{"status":"valid","type":"Erstreview","scope":"ab Task-Beginn","base":"<Tree>","head":"<Tree>","report":"<Diff-Abschnitte und Review: Befunde als Markdown>","critical":[],"important":[],"hints":[],"reason":""}
```

`type`, `scope`, `base` und `head` wiederholen den Auftrag (auch `nur seit Fortsetzung`
ist als Umfang möglich). Jedes Element der drei Befundlisten ist ein Objekt mit genau
`location` und `finding` als nichtleeren Strings; Reihenfolge und Inhalt stimmen mit der
Befundtabelle in `report` überein. Leere Listen heißen keine Befunde. JSON-Zeichen im
Bericht korrekt escapen. Keine zusätzliche `Revision:`- oder `Foreign-Change:`-Zeile.

Bei jedem Abbruch stattdessen dasselbe Objekt mit `status: "aborted"`, nichtleerem
`reason`, leerem `report` und leeren Befundlisten zurückgeben; die Auftragsmetadaten
bleiben erhalten. Das gilt auch bei nicht unterstütztem Auftragstyp oder fehlendem Rezept.
Ein abgebrochener Lauf ist niemals ein gültiges Review ohne Befunde.

## Grundsätze

- **Keine Rückfragen.** Der Sub-Agent fragt den Nutzer nicht. Offenes kommt nur über die
  Rückgabe zurück: als Befund oder, lässt sich das Review nicht abschließen, als Abbruch
  (Abschnitt „Abbruch“).
- **Nur anhängen, mit Revision.** Der Sub-Agent hängt seine Abschnitte mit
  `k_playbook_doc_append` an das Task-Dokument an (`ref` = der Verweis, `content` = der
  Abschnitt, `since_revision` = die übergebene Revision bzw. die Revision seines letzten
  eigenen Anhängens; `projectDir` = das übergebene `projectDir`, nicht die
  Ausführungswurzel). Ersatzweise ohne MCP, im Verzeichnis `projectDir`:
  `k-playbook doc append <ref> --since <n> --json <<'EOF'` mit der Endmarke in
  Anführungszeichen; `--json` liefert `revision` und bei einem Fehler den Code
  (`foreign_change`, `outcome_unknown`). Er ändert keine bestehende Zeile — keine
  Fortschrittszeile, nicht den Kopf von `## Ausführung` und keinen Abschnitt eines früheren
  Laufs. Kennzeile, Snapshot-Zeile, `**Zusammenfassung:**` und `**Status nach Review:**`
  schreibt allein der Hauptkontext.
- **`foreign_change` hält an.** Antwortet `k_playbook_doc_append` mit `foreign_change`, hat
  seit der übergebenen Revision jemand anderes in den Task geschrieben. Der Sub-Agent schreibt
  nichts weiter und beendet den Lauf mit der Zeile `Foreign-Change: …` aus dem Abschnitt
  „Rückgabe“.
- **Vor jedem Anhängen zählen.** Vor dem Anhängen eines Abschnitts zählt der Sub-Agent mit
  `k_playbook_doc_grep` und `count_only` dessen Überschriftenzeile
  (die zum Typ passende Diff-Zeile bzw. `^### Review: Befunde$`) und merkt sich die Anzahl, nach
  `k-playbook:/instructions/on-demand/tasks.md`, „Zählen vor dem Anhängen“. Nach
  `outcome_unknown` hängt er nicht blind noch einmal an, sondern zählt erneut: Ist die Zahl
  gestiegen, ist der Abschnitt angekommen, und die Revision aus dieser Antwort gilt; sonst
  folgt er dem festen Weg aus „`outcome_unknown` je Operation“ dort. Eine ältere Revision
  direkt nach dem eigenen Anhängen ist der Replica-Nachlauf aus demselben Abschnitt, kein
  fremder Schreiber.
- **Nichts beheben.** Das Review ändert keinen Code und keine andere Datei; es schreibt nur
  in das Task-Dokument.
- **Feste Reihenfolge.** Teil 1 läuft immer, Teil 2 nur nach Teil 1 und nur, wenn ein
  Rezept übergeben wurde. Jeder Lauf hängt seine Abschnitte neu an; die eines früheren Laufs
  bleiben stehen.

## Überschriftenzeilen

Jede steht in einem Lauf genau einmal, am Zeilenanfang, und sonst nirgends in dem, was der
Sub-Agent schreibt:

| Zeile | Teil | Zählt `/k-task-run` |
|---|---|---|
| `### Diff: Geänderte Dateien` | 1 | ja — Diff-Abschnitte vorhanden |
| `### Diff: Code-Änderungen` | 1 | nein |
| `### Diff: Fix-Dateien` | 1 (Nachreview, statt Geänderte Dateien) | ja — Fix-Diff vorhanden |
| `### Diff: Fix-Änderungen` | 1 (Nachreview, statt Code-Änderungen) | nein |
| `### Review: Befunde` | 2 | ja — Review-Abschnitt vorhanden |

Sie unterscheiden sich bewusst von den Überschriften des `## Review-Log` aus
`/k-task-refine`, wo etwa `### Geänderte Dateien` steht.

## Teil 1 — Diff-Abschnitte

### Stand nach dem Task festhalten

Bei Erst- und Nachreview verwende die beiden übergebenen Tree-Kennungen; ermittle keinen
Stand selbst. Nur beim `Abschlussdiff` sichere den aktuellen Nachstand in der
Ausführungswurzel mit temporärem Index (echten Index kopieren, falls er existiert,
`git add -A` und `git write-tree` mit `GIT_INDEX_FILE`, temporären Index entfernen).
Prüfe beim `Abschlussdiff` unmittelbar vor und nach dieser Aufnahme den übergebenen
Abschlussrahmen wie in `abschluss.md`. Bei Abweichung oder Git-Fehler keinen Diff anhängen,
sondern `Diff: fehlgeschlagen — <Grund>` zurückgeben; kein Branchwechsel. Die Basis bleibt
der Task-Snapshot. Prüfe für beide Kennungen mit `git -C "<Ausführungswurzel>" cat-file -t`,
dass sie Trees sind. Scheitert ein Aufruf oder ist die Basis uneindeutig, schlägt Teil 1
mit konkretem Grund fehl.

### Diff bilden

Verglichen werden die beiden Trees. Das Task-Dokument liegt in der Collection, nicht im
Arbeitsbaum; es gibt nichts auszunehmen.

```bash
if command -v git >/dev/null 2>&1; then
  git -C "<Ausführungswurzel>" diff --stat "<Basis>" "<Nachstand>" -- &&
    git -C "<Ausführungswurzel>" diff --no-ext-diff "<Basis>" "<Nachstand>" --
fi
```

Nicht erfasst sind Dateien, die `.gitignore` ausschließt; das gilt für Snapshot und Stand
gleichermaßen.

### Abschnitte schreiben

Beim Nachreview die beiden Fix-Überschriften aus der Tabelle verwenden.

```text
### Diff: Geänderte Dateien

**Typ:** <Erstreview | Nachreview | Abschlussdiff>\
**Umfang:** <ab Task-Beginn | nur seit Fortsetzung | nur Fix und unmittelbare Folgen>\
**Basis:** `<Tree>`\
**Nachstand:** `<Tree>`

<Ausgabe von git diff --stat in einem Codeblock, oder „Keine Änderungen seit dem Snapshot.“>

### Diff: Code-Änderungen

<Ausschnitte nach der Kürzungsregel, oder „Keine Änderungen seit dem Snapshot.“>
```

Kürzungsregel für „Code-Änderungen“:

- Nur die wesentlichen Hunks; generierte Dateien, Lockfiles und Binärdateien entfallen.
- Ist der Diff länger als etwa 100 Zeilen, wird Nebensächliches in Prosa zusammengefasst,
  und nur die wichtigsten Hunks stehen wörtlich.
- Hunks stehen wörtlich im unified-diff-Format, in einem Codeblock mit der Sprachkennung
  `diff` und einem Zaun aus mindestens vier Backticks, länger als jede Backtick-Folge im
  Ausschnitt. So beginnt keine Diff-Zeile mit einer Zeile, die `/k-task-run` am
  Zeilenanfang sucht, und kein Codeblock aus dem Diff schließt den Zaun vorzeitig.
- Prosa ohne Überschriften.

Läuft nur Teil 1, ist hier Schluss. Die Rückgabe sind genau zwei Zeilen:

```text
Diff: geschrieben | fehlgeschlagen — <Grund>
Revision: <n>
```

Schlägt Teil 1 in einem Lauf mit Teil 2 fehl, läuft Teil 2 nicht; es gilt der Abschnitt
„Abbruch“.

## Teil 2 — Review

### Rezept anwenden

Lies das Rezept am übergebenen Verweis mit `k_playbook_doc_read`. Seinen Abschnitt für den
Diff eines Tasks erkennst du an genau dieser Überschriftenzeile:

```text
## Ergebnisform für den Diff eines Tasks
```

Wende diesen Abschnitt an: Gegenstand, Maßstab, Einstufung und den Beleg der
aufgabengebundenen Kriterien nimmst du von dort, die Prüfkriterien und Rule-IDs aus dem
übrigen Rezept, auf das der Abschnitt verweist.

Fehlt dem Rezept — etwa einem projekteigenen Overlay — dieser Abschnitt oder darin die
Einstufung, stufst du nicht selbst ein und greifst auf keinen anderen Review-Weg zurück: Es
gilt der Abschnitt „Abbruch“.

- **Gegenstand** ist der vollständige Diff aus Teil 1, nicht der gekürzte Ausschnitt im
  Task-Dokument.
- **Maßstab** ist die Task-Beschreibung, gelesen mit `k_playbook_doc_read` und geschnitten
  nach `k-playbook:/instructions/on-demand/tasks.md`, „Rumpf und Lauf-Abschnitte“. Was
  `/k-task-run` und dieses Modul in das Dokument geschrieben haben — Fortschrittszeilen,
  `## Ausführung` und alles darunter —, gehört nicht dazu.
- **Build und Tests.** Beleg sind die übergebenen Zeilen „Validierung“. Fehlen sie oder
  decken sie die Validierung nicht ab, die der Task vorschreibt, führst du die dort
  vorgeschriebenen Prüfbefehle in der Ausführungswurzel selbst aus. Lässt sich ein solcher
  Befehl nicht ausführen, steht das unter „Beleg für Build und Tests“; der Lauf bricht
  deshalb nicht ab.

### Sonderregeln für das Nachreview

- Prüfe jeden übergebenen Befund (`FIX_BEFUNDE`) auf Behebung. Lies dazu neben dem
  vollständigen Fix-Diff auch zugehörige Tests, Verträge und direkt betroffene Aufrufer,
  selbst wenn sie unverändert sind. Keine neue Prüfung des ganzen Tasks.
- Melde nur nachweisbare **unmittelbare Folgen des Fixes** als neue Regressionen, auch
  wenn die Fundstelle außerhalb des Fix-Diffs liegt. Belege die Zuordnung mit der
  Änderung und der betroffenen Stelle bzw. Prüfung. Die Einstufung folgt dem Rezept.
- Ordne Build- und Testfehler nur dann als Regression ein, wenn sie sich dem Fix zurechnen
  lassen. Bereits vorher rote oder nicht eindeutig zurechenbare Prüfungen stehen separat
  beim Testbeleg, ebenso fehlende Belege samt Grund. Führe einschlägige Prüfungen aus,
  soweit möglich; lies bei Bedarf den Vor-Fix-Tree. Ändere oder wechsle den Arbeitsbaum
  dafür nicht. Fehlender Beleg ist keine Bestätigung der Behebung.
- Dokumentiere für jede übergebene ID `behoben`, `weiter offen` oder `nicht prüfbar` mit
  einem Beleg bzw. Grund. `behoben` braucht einen ausdrücklichen Nachweis. Die Tabelle
  „Befund“ und die drei Befundblöcke der Rückgabe enthalten beim Nachreview **nur neue
  bestätigte Regressionen** (keine früheren Befunde); die Status der früheren Befunde
  stehen separat. Beide Abgrenzungen haben Vorrang vor dem Rezept.

### Abschnitt schreiben

```text
### Review: Befunde

**Typ:** <Erstreview | Nachreview>  
**Umfang:** <ab Task-Beginn | nur seit Fortsetzung | nur Fix und unmittelbare Folgen>  
**Basis:** `<Tree>`  
**Nachstand:** `<Tree>`  
**Rezept:** `<Verweis des Rezepts>`  
**Beleg für Build und Tests:** <übergeben | selbst ausgeführt: Befehl → Ergebnis | keiner — Grund>  
**Ergebnis:** <n> kritisch, <n> wichtig, <n> Hinweis

| Einstufung | Ort | Grundlage | Befund |
|---|---|---|---|
| <Einstufung aus dem Rezept> | `<datei:zeile>` oder `<Prüfbefehl>` | <Rule-ID oder aufgabengebundenes Kriterium> | <ein Satz, mit dem Beleg, den das Rezept verlangt> |
```

- Befunde in der Reihenfolge kritisch, wichtig, Hinweis; ohne Befunde statt der Tabelle
  „Keine Befunde.“
- Beim Nachreview nach der Befundtabelle zusätzlich je übergebener ID ihren Status und
  Beleg festhalten; nicht zurechenbare Prüffehler und fehlende Belege getrennt nennen.
- Ein Befund zu Build oder Tests trägt statt `datei:zeile` den Prüfbefehl als Ort.
- Die Zahlen unter „Ergebnis“ stimmen mit der Tabelle überein.

### Rückgabe

Nach dem Abschnitt gibt der Sub-Agent genau das zurück, ohne Diff, Dateiinhalte oder Logs:

```text
Review: <n> kritisch, <n> wichtig, <n> Hinweis
Typ: Erstreview | Nachreview
Umfang: ab Task-Beginn | nur seit Fortsetzung | nur Fix und unmittelbare Folgen
Basis: <Tree>
Nachstand: <Tree>
Kritisch:
  - <datei:zeile oder Prüfbefehl> — <ein Satz>
Wichtig:
  - <datei:zeile oder Prüfbefehl> — <ein Satz>
Hinweise:
  - <datei:zeile oder Prüfbefehl> — <ein Satz>
<nur Nachreview: Block Behoben:>
Revision: <n>
```

Je Befund der Einstufung kritisch, wichtig bzw. Hinweis steht eine Zeile im Block `Kritisch:`,
`Wichtig:` bzw. `Hinweise:`, in derselben Form und mit demselben Ort wie in der Tabelle. Ohne
Befund einer Einstufung lautet die Zeile `Kritisch: keine`, `Wichtig: keine` bzw.
`Hinweise: keine`; alle drei Blöcke stehen in jeder Rückgabe nach Teil 2, die Zahlen der ersten
Zeile stimmen mit den Zeilen überein. „Umfang“ wiederholt den übergebenen Umfang. Typ, Umfang und Trees wiederholen den Auftrag. Beim Nachreview steht vor `Revision:`
zusätzlich der Block `Behoben:` mit einer Zeile `  - <ID>` je ausdrücklich als behoben
bestätigtem Befund oder `Behoben: keine`. Beim Erstreview entfällt der Block. Der
Hauptkontext übernimmt nur diese IDs und neue Regressionen in die Fortschreibung des
Bestands; er liest den Abschnitt `### Review: Befunde` nicht.

**`Revision: <n>`** steht in jeder Rückgabe dieses Moduls — nach Teil 1 allein, nach Teil 2
und beim Abbruch — und nennt die Revision des letzten eigenen Anhängens; wurde nichts
angehängt, die übergebene. Damit setzt der Hauptkontext sein nächstes `since_revision`.
Hat ein `k_playbook_doc_append` mit `foreign_change` geantwortet, steht statt `Revision: <n>`
die Zeile

```text
Foreign-Change: <revision> <updatedBy> <updatedAt>
```

mit den Angaben aus der Antwort; der Sub-Agent hat dann nichts weiter geschrieben, und der
Hauptkontext fragt den Nutzer, wer weitermacht.

## Abbruch

Lässt sich das Review nicht abschließen — Teil 1 ist fehlgeschlagen, das Rezept ist am
Verweis nicht lesbar, ihm fehlt der Abschnitt oder darin die Einstufung —, schreibt der
Sub-Agent keinen Abschnitt `### Review: Befunde` und gibt statt der Rückgabe oben genau
diese Zeilen zurück:

```text
Abbruch: <Grund>
Revision: <n>
```

`/k-task-run` wertet eine ungültige Rückgabe oder einen fehlenden neuen Review-Abschnitt als eigenen
Stoppgrund (fail-closed), nicht als neuen Befund. Ein Ersatz wie
`Review: 0 kritisch, …` für ein nicht abgeschlossenes Review ist deshalb ausgeschlossen.
