# k-remediation

Geht genau ein abgelegtes Review-Ergebnis unter `keph:/results/review/` Bündel für Bündel durch.
Prüft die Funde am Code, zeigt einen Plan und legt erst nach Freigabe Tasks an. Der Command
ändert keinen Code und legt weder Branches noch PRs an; umgesetzt wird mit `/k-task-run`.

Produces:

- Tasks in `keph:/user/~/tasks/`, in der Regel einen je bestätigtem Bündel.
- Dieselbe Ergebnisdatei mit abgehakten Bündeln und je einer Notiz zur freigegebenen Handlung.

## Schritt 1 — Briefing und Policy

include: _shared/erster-schritt.md

Lies `k-playbook:/instructions/on-demand/tasks.md` mit `k_playbook_doc_read`. Steht
`kephalaion.ok` nicht auf `true`, brich mit `kephalaion.message` ab: Ergebnis und Tasks liegen
in der Projekt-Collection, nicht auf der Platte.

Hole `k_playbook_briefing` mit `projectDir` = `project.dir` und `part: "environment"`. Verwende
aus `remediation` nur `target`, `prRequired` und `branchPrefix`. Steht `configured` nicht auf
`true`, gilt die Projektwurzel als Ziel; frag einmal für die Sitzung, ob ein PR nötig ist.
Ein leeres Ziel bedeutet ebenfalls die Projektwurzel, ein leeres Präfix `remediation/`.

## Schritt 2 — Ergebnis bestimmen und prüfen

Mit Argument: `$ARGUMENTS` ist ein `keph:`-Verweis auf eine Datei direkt unter
`keph:/results/review/` oder nur deren Dateiname mit oder ohne `.md`, zum Beispiel
`2026-11-27-tech`. Verwende für alle weiteren Schritte den vollständigen `keph:`-Verweis
mit `.md`. Weise Plattenpfade, andere Orte, Unterverzeichnisse und mehrere Argumente zurück;
nenn den gültigen Ort `keph:/results/review/`.

Ohne Argument: Liste mit Kephalaion `list` (`collection` = `kephalaion.address`,
`path: results/review`, `sort: created`, `order: desc`; bei `more` mit `cursor` weiterlesen).
Lies die Markdown-Ergebnisse und biete nur solche im Format unten mit mindestens einem offenen
Bündel an. Behalte die Reihenfolge nach Anlagezeit beim Filtern bei; weder Dateiname noch
letzte Bearbeitung bestimmen sie. Warte auf die Wahl. Gibt es keines, sag das und beende den Lauf.

Lies das gewählte Ergebnis vollständig mit Kephalaion `read` (`collection` = `kephalaion.address`,
`name` = Pfad nach `keph:/`, `frontmatter: true`). Merke Inhalt und Revision. Prüfe:

- Frontmatter mit nicht leerem `title`.
- `## Bündel` mit genau den Spalten `erledigt | ID | Priorität | Kategorie | Titel | Funde`.
- `## Details` mit genau einem passenden Abschnitt `### <ID> — <Titel>` je Bündelzeile
  (`B1`, `B2`, …); keine doppelten IDs. Eine Tabelle ohne Bündel ist gültig.

Fehlt etwas oder ist die Zuordnung mehrdeutig, brich ab, nenn die Abweichung, ändere nichts
und rate nichts aus Bruchstücken. Offen ist ein Bündel genau dann, wenn seine Zelle „erledigt“
`[ ]` enthält. Die optionale Restzeile `R` ist kein Bündel. Zeig sie und ihren Detailabschnitt
nur auf Wunsch; lass sie für erneute Triage offen. Bündle nicht selbst und wende keine der
folgenden Handlungen auf `R` an.

## Schritt 3 — Bestehende Tasks abgleichen

Suche pro offenem Bündel mit `k_playbook_doc_grep`, `kind: tasks`, `user: "*"`, `done: true`,
nach genau dieser Zeile, am Anfang und Ende verankert, mit maskierten Regex-Sonderzeichen:

```text
^Remediation-Anker: keph:/results/review/2026-11-27-tech\.md B1$
```

- **Offener Treffer:** Keinen Task anlegen. Zeig den vorhandenen Verweis im Plan und
  übernimm ihn nach Freigabe in die Zelle „erledigt“. Bei mehreren offenen Treffern nenn
  sie alle und lass den Nutzer den zu verlinkenden Task wählen.
- **Nur Treffer unter `/tasks/done/`:** Das Bündel bleibt offen. Wird ein neuer Task
  freigegeben, nenn den erledigten Vorgänger mit Verweis im Kontext.
- **Kein Treffer:** Das Bündel ist nicht durch einen vorhandenen Task abgedeckt.
- **Suche fehlgeschlagen oder unvollständig:** Sag, dass der Abgleich nicht lief. Betroffene
  Bündel offen lassen und dafür weder einzeln noch im Sammeltask einen Task anlegen, bis
  ein vollständiger Abgleich gelingt.

## Schritt 4 — Am Code prüfen und Plan freigeben lassen

Lies für jedes offene Bündel die Orte aus der Fundtabelle im Detailabschnitt. Prüfe am
aktuellen Code und vor der betreffenden Handlung, ob der Befund besteht, behoben ist oder vom
Bericht abweicht. Prüfe Sicherheitsbefunde ausschließlich defensiv; keine Exploits oder
Angriffsabläufe erstellen oder ausführen. Zeig eine Tabelle mit ID, Priorität, Kategorie,
Befund am Code (`besteht` / `behoben` / `weicht ab`, mit kurzem Beleg) und vorgeschlagener
Handlung. Ist ein Befund nicht prüfbar, sag warum und lass ihn offen, statt zu raten.

- **Task:** neuen Task vorschlagen oder auf den offenen Treffer aus Schritt 3 verweisen.
- **Akzeptieren:** Befund bewusst stehen lassen; den Grund nennen.
- **Verwerfen:** Befund ist nicht nachvollziehbar oder schon behoben; den Grund nennen.
- **Offen lassen:** nichts schreiben; den Grund nennen.

Die Kategorie beschreibt das Problem, nicht die Handlung. Bei `K` zeig die Frage und die
Optionen. Die Entscheidung gehört in den Task oder führt zu Akzeptieren oder Verwerfen.

Grundsatz: ein Task je Bündel. Einen Sammeltask nur für mehrere kleine `P3`-Bündel im selben
Paket oder Verzeichnis vorschlagen, wenn derselbe Test- oder Build-Lauf alle prüft. Nie
`P1` oder Bündel mit offenen Entscheidungen aufnehmen. Zeig die enthaltenen IDs. Lass den
Nutzer den gesamten Plan bestätigen oder einzelne Zeilen ändern und Sammeltasks trennen.
Vor der Freigabe entsteht nichts. Wenn sich seit der Freigabe ein Befund oder die geplante
Handlung ändert, zeig die geänderte Zeile erneut und warte auf Freigabe.

## Schritt 5 — Tasks anlegen

Schreibe den Rumpf nach `tasks.md`. Den Intent leitest du aus Begründung und nächstem
Schritt ab. Unter `## Referenzen` stehen die Ergebnisdatei als `keph:`-Verweis und die
betroffenen Dateien als `project:/…`. Direkt nach `## Intent` steht:

```markdown
## Ausführungskontext

- Target repo: <project:/ziel/ oder project:/ für die Projektwurzel>
- Base branch: <git branch --show-current im Ziel, leer → <manual>>
- Work branch: <branchPrefix><kurzname>
- PR required: <true oder false>
- Dirty worktree policy: Bei Änderungen anhalten und nur nach ausdrücklicher Bestätigung weiterarbeiten.
```

Der Aufruf für den Base-Branch liest nur. Scheitert er, kläre das Ziel; ein Fehler ist
kein leerer Branchname. Lass die Tasknummer im Branch weg: Sie wird erst beim Anlegen
vergeben. Der Git-Preflight und die Umsetzung gehören zu `/k-task-run`.

Unter `## Kontext` stehen Kategorie, Begründung, Fundtabelle und gegebenenfalls der erledigte
Vorgänger. Für jedes Bündel steht dort genau eine eigene Zeile am Zeilenanfang, ohne
Aufzählungszeichen, auch im Sammeltask:

```text
Remediation-Anker: <ergebnis-ref> <ID>
```

Formuliere einen Verifikationsplan; für Sicherheitsbefunde ausschließlich defensive
Behebung und Prüfung. Rufe `k_playbook_task_create` mit `projectDir`, `title`, `name`
(Kurzname) und `body` erst mit `dryRun: true` auf. Arbeite gemeldete Verstöße ein; bei
inhaltlichen Änderungen erneut freigeben lassen. Vor der ersten Anlage gilt zwingend die
Reservierung unten; ein weiterer Ankerabgleich allein ist keine Parallelitätsabsicherung.

### Ergebnis am Hub reservieren

Reserviere das **ganze Ergebnis**, auch bei Sammeltasks, bevor irgendein Task ohne `dryRun`
angelegt wird. Die Reservierung steht als eigene Zeile am Dokumentende:

```text
<!-- k-remediation: reserved <lauf-id> -->
```

Erzeuge für diesen Anlageversuch eine neue zufällige UUID als `lauf-id` (nicht nur User,
Datum oder Briefing-Sitzung). Merke sie ausschließlich für diesen laufenden Versuch.

1. Lies das Ergebnis erneut vollständig. Prüfe Format, unveränderte Bündelinhalte und
   Freigaben sowie die noch offenen Zellen aller geplanten Tasks. Bereits abgehakte Bündel
   erzeugen keinen Task. Änderungen brauchen den erneuten Plan aus Schritt 4.
2. Erkenne Reservierungen mit `^<!-- k-remediation: (reserved|reserviert) .+ -->$`:
   neue englische und alte deutsche Zeilen sperren gleichermaßen; bestehende Dokumente
   werden nicht umgeschrieben. Steht irgendeine Reservierungszeile im Ergebnis, lege **keinen** Task an, auch nicht bei
   gleichem User oder vermeintlich eigenem Lauf. Melde die Reservierung und beende den Lauf
   ohne Ergebnisänderung. Eine Reservierung läuft niemals automatisch ab; ein abgebrochener
   Lauf bleibt gesperrt. Nicht löschen, übernehmen oder mit einer neuen Kennung umgehen.
3. Füge nur die Reservierungszeile hinzu und schreibe mit Kephalaion `write`, `base_revision`
   exakt aus diesem `read`. Erst die bestätigte erfolgreiche Antwort des Hubs berechtigt
   diesen laufenden Versuch zur Anlage. Merke ihre Revision. **Bei `stale_revision` keine
   Anlage:** ab Schritt 1 neu lesen und prüfen, niemals nur die Basisrevision austauschen.
   Eine nachlaufende Replica kann erneut scheitern, aber keine Berechtigung erteilen.
4. Bei `outcome_unknown` der Reservierung ebenfalls **keine Anlage**, auch wenn die eigene
   Kennung später sichtbar ist: beende den Lauf als gesperrt. Bei sonstigen Fehlern abbrechen.
   Es gibt weder eine lokale Ersatzsperre noch eine Freigabe durch bloßes Nachlesen.
5. Nach bestätigter Reservierung gleiche alle Anker nochmals nach Schritt 3 ab. Scheitert
   der Abgleich, lege nichts an und behalte die Reservierung. Gibt es neue Treffer oder
   Änderungen am Plan, lege für diese Bündel nichts an; vor weiteren Anlagen erneut freigeben
   lassen. Die Reservierung bleibt währenddessen bestehen.

Der Hub entscheidet über `base_revision` atomar: Von zwei Versuchen auf derselben Revision
kann nur einer reservieren. Der andere muss den neuen Inhalt samt Reservierung oder bereits
abgehakten Zellen beachten. Das gilt sitzungs- und rechnerübergreifend für Läufe dieses
Protokolls in derselben Collection und Ergebnisdatei; manuelle Taskanlagen oder das manuelle
Entfernen der Reservierung umgehen es. Kein Ablaufdatum, kein automatischer Wiederanlauf
nach Abbruch: Sicherheit geht hier vor selbsttätiger Wiederaufnahme. Eine hängen gebliebene
Reservierung erfordert eine gesonderte Klärung; dieser Command entsperrt sie nicht.

Lege unter der bestätigten Reservierung jeden freigegebenen Task **höchstens einmal** ohne
`dryRun` an. Nimm `ref` und `number` aus der
Antwort. Bei `outcome_unknown` mit `k_playbook_doc_list` (`kind: tasks`, `name` = Kurzname)
nachsehen und die Anker des gefundenen Tasks prüfen, nicht neu anlegen. Ist das Ergebnis
nicht eindeutig, sag das und lass die betroffenen Bündel offen. Nach `outcome_unknown`
keine weiteren Anlagen und die Reservierung auch bei gefundenem Task nicht entfernen;
der Lauf endet gesperrt. Bei `invalid_input` die Verstöße einarbeiten und den Entwurf erneut
zeigen; bei `kephalaion_unavailable` nicht auf die Platte ausweichen und die Reservierung
behalten. Ein unterbrochener Anlageversuch wird nie automatisch wiederholt.

## Schritt 6 — Ergebnis abhaken

Nach allen Handlungen einmal mit Kephalaion `write` speichern: `collection` und `name` wie
beim Lesen, ganzer Inhalt und `base_revision` aus dem letzten `read`. Ändere ausschließlich
für erfolgreich erledigte, freigegebene Handlungen:

- In der Spalte „erledigt“ steht `[Task <NNN>](<keph:-Verweis des Tasks>)`, bei einer
  Akzeptanz `[x] akzeptiert`, bei einer Verwerfung `[x] verworfen`.
- Am Ende des Detailabschnitts des Bündels steht eine eigene Zeile
  `Remediation: <now.date> — <Handlung>, <Verweis oder Grund>`.

Offene Bündel behalten `[ ]`. `R` und alles andere bleiben unverändert. Ohne Änderungen
nicht schreiben. Wurde reserviert, entferne die eigene Reservierungszeile **nur zusammen
mit dem erfolgreichen Abhaken aller unter ihr angelegten Tasks** im selben Schreibvorgang.
Jeder angelegte Task muss dabei im Ergebnis verlinkt sein. Gibt es einen unklaren Ausgang,
einen Anlagefehler oder einen noch nicht nachgetragenen Task, bleibt die Reservierung stehen.
Verwende als Basis die bestätigte Reservierungsrevision; bei erneutem Lesen muss die eigene
Reservierung weiterhin unverändert vorhanden sein, sonst anhalten und keine Tasks mehr anlegen.

Bei `stale_revision` lies das Ergebnis neu. Übernimm nur Einträge, deren Bündelzeile,
Detailinhalt und Entscheidungsstand unverändert sind. Schon identisch nachgetragene Einträge
nicht doppeln. Abweichende Inhalte oder Entscheidungen nicht überschreiben: zeig sie und hol
für diese Bündel erneut die Nutzerfreigabe ein. Bewahre angelegte Tasks und gleiche vor
weiteren Task-Anlagen die Anker erneut ab. Bei `outcome_unknown` prüfe zuerst durch erneutes
Lesen, ob die Änderungen angekommen sind; wiederhole den Schreibvorgang nicht blind.
Wenn Lesen oder Schreiben scheitert, nenn den Fehler und die bereits angelegten Tasks,
damit der Lauf später über die Anker fortgesetzt werden kann.

## Schritt 7 — Abschluss

Nenn die Zahl der Bündel je Handlung, neue Tasks mit Verweis, bereits vorhandene Tasks
getrennt davon und die offen gebliebenen Bündel mit Grund. Sag, ob die Ergebnisdatei
aktualisiert wurde. Folge-Command bei neuen Tasks: `/k-task-refine`, danach `/k-task-run`
für diese Tasks. Ohne neue Tasks steht kein Folge-Command an.
