---
title: Verbund steuern
description: "Hauptkontext von k-task-run als Controller: Programmstand, Wiederaufnahme, Wellen, Reparaturbudget und gemeinsamer Abschluss; keine eigene Bauarbeit."
---

# Verbund steuern

Nur `subtasks` im Frontmatter aktiviert diesen Ablauf. Er ersetzt für diesen parent task
Schritt 3 bis 6 des Einzel-Task-Laufs; Schritt 7 (Doku und Bericht) bleibt. Kein `/k-review`,
kein Review je subtask. Der Controller ist der Hauptkontext und baut **ausnahmslos nicht**.
Er liest keinen Diff oder Review-Bericht; Rückgaben liefern Befunde. Gewöhnliche Tasks gehen
unverändert durch den Einzel-Task-Lauf. Ein direktes `subtask-of`-Ziel abweisen und
`/k-task-split <subtask-ref> detach` nennen; weder sperren noch einzeln ausführen.

## Start und Wiederaufnahme

- `k_playbook_split_status` mit `projectDir`, `ref: TASK_REF` und, soweit gehalten,
  `token: LOCK_TOKEN` abfragen: beim Einstieg, **nach jeder Rückgabe**, nach Abbruch und
  **nach jeder Kontextzusammenfassung vor weiteren Entscheidungen**. Nur seine Antwort
  bestimmt Mitglieder, Zustände, Welle, Budget und fehlende Abschlussbelege. Nicht selbst
  Kennzeilen zählen, greppen oder daraus den Verbundstand rekonstruieren.
- Bei Widersprüchen stoppen. Rahmen `## Ausführungskontext`, Intent, gemeinsame Tools und
  Ziel lesen. Prüfung nach `k-playbook:/commands/_task-refine/verbund.md` vollständig
  abschließen, auch mit `norefine`: keine Umgehung der gemeinsamen Split-Prüfung. Nur ein
  Review-Log nach dem letzten Split-Marker zählt. Auf lebende Refine-Lease warten, ohne
  Run-Sperre; nach ihrem Ende Status und Zielrevision neu holen. Rahmenänderungen verlangen
  neue ausdrückliche Bestätigung, nicht bloß ein grünes Refine.
- Einmal die Arbeitsbaumsperre nach `k-playbook:/commands/_task-run/sperre.md` nehmen,
  `targets` enthält den ganzen Verbund. Bei Verlust Nutzer fragen, nicht still neu nehmen.
  Nach jedem Nehmen Status neu holen. Eine neue Sperre beweist **nicht**, dass alte delegierte
  Schreiber beendet sind. Bei `unclear` genau einmal je Wiederaufnahme gemeinsam fragen:
  „Arbeitet noch eine Sitzung an diesem Verbund?“ Die konkrete Antwort je betroffenem
  subtask als `user-answer` mit `answer: "ended"` oder `"running"` und wörtlichem `message`
  melden. Eine unklare Antwort löst nichts auf. Keine Übernahme fremder laufender Aufträge.
  Bis zur Auflösung keine Starts und keine volle Validierung. Belegt das Programm das
  Prozessende, gilt `aborted`; Neustart ohne Budgetverbrauch prüft zuerst den vorhandenen Code.
- Ausführungskontext und Branch-Preflight nach
  `k-playbook:/commands/_task-run/ausfuehrungskontext.md` einmal für alle auswerten. Umgang mit
  Voränderungen und Befehle kommen aus dem bestätigten Rahmen, nicht aus eigenen Vorgaben.
  Snapshot nach `k-playbook:/commands/_task-run/snapshot.md` einmal für den ganzen Verbund,
  einschließlich der früheren Snapshot-Zeile bei Wiederaufnahme; kein Snapshot je Delegation.
  Vor schreibenden Schritten Sperre prüfen. Ohne gemeinsamen Snapshot/Diff keinen geprüften
  Verbundabschluss behaupten.

## Programm schreiben lassen

Alle Einträge am parent task schreibt allein der Controller **über das Programm**, nicht
mit `doc_append`, auch nicht Snapshot-, Entscheidungs-, Ausführungs- oder Review-Zeilen.
Dafür `k_playbook_split_event` mit `projectDir`, `ref`, `token: LOCK_TOKEN`,
`since_revision: REVISION` und `event` verwenden. `REVISION` kommt aus der letzten eigenen
Programmantwort, anfangs aus Status; eine fremde höhere Revision nicht still übernehmen.
`foreign_change`: anhalten, Revision/Schreiber/Zeit nennen und Nutzer fragen.
`outcome_unknown`: Status und Ereignisstand lesen, nicht blind erneut melden. Widersprüche
oder unklare Ankunft anhalten. Das Programm erzeugt alle festen englischen Split-Zeilen.
Snapshot-Kennung als `decision.message` mit `snapshot <TASK_FILE> <TREE>` festhalten;
Status liefert diese Einträge in `decisions` auch nach Kontextverlust wieder. Eine dort
vorhandene Snapshot-Kennung wiederverwenden (Git-Tree prüfen), nie durch eine neuere ersetzen.
Bei einer Umwandlung eine ältere eigene Snapshot-Zeile aus dem normalen Lauf zuerst nach
dem Snapshot-Modul übernehmen und ebenso als Entscheidung sichern. Fehlt jede Basis, erstellt
das Snapshot-Modul den Git-Snapshot, schreibt hier aber nicht selbst an den parent task.
Abschlusszusammenfassung ebenfalls in `decision.message` festhalten.
Reviews werden ebenfalls nicht durch Review-Sub-Agenten am parent task angehängt: sie geben
Befunde und Gültigkeit an den Controller zurück, der sie als Programmereignis protokolliert.

`event.type` und Eingaben:
- `started`, `done`, `failed`, `retry`: `subtask` ist der Dateiname aus Status;
  bei `done`/`failed` zusätzlich die vollständigen `changedPaths` aus der Rückgabe.
- `path-assigned`: `subtask`, `paths` und Begründung; nur innerhalb des bestätigten Verbunds.
- `decision`: `message` mit Entscheidung, Grund und gegebenenfalls Blocker oder Snapshot.
- `frame-confirmed`: `message` mit ausdrücklicher Nutzerbestätigung des neuen Rahmens.
- `new-subtask`: `replaces`, `draft` (`key`, `name`, `title`, `body`, `paths`; `after` bleibt leer,
  weil das Programm die Vorgänger übernimmt), `message` mit eigener Analyse und dem
  Beleg der Critic-Runde.
- `review`: `critical` als Zahl und `message` mit gültigem Gesamtreview und offenem Bestand.
- `intent`: `intent` als Wahrheitswert und `message` mit Ergebnis des Intent-Critic.
- `accept-critical`: ausschließlich nach ausdrücklicher Nutzerentscheidung mit `message`.

Keine Halter, Prüfsummen, Generationen, Bäume oder grünen Prüfbelege selbst setzen.
Pfadprüfung und volle Validierung kommen ausschließlich aus `k_playbook_split_validate`.

## Wellen delegieren

Nur die vom frischen Status freigegebenen `ready`-Teile starten. Vorher Sperre prüfen und
je Teil `started` melden; dann parallele General-Purpose-Sub-Agenten nach
`k-playbook:/commands/_task-run/verbund-ausfuehrung.md` starten. Jede Übergabe nennt
parent task, subtask, Revision des subtask, `projectDir`, `EXEC_ROOT`, bestätigte Pfade und
enge Befehle, Rahmen und bisherige Entscheidungen. Kein Schreiber am parent task außer dem
Controller. Höchstens zwei Agentenebenen, keine weiteren Ausführungs-Moderatoren.

Nach jeder Rückgabe Status neu holen, das Ergebnis als `done` oder `failed` samt vollständigen
Änderungsangaben melden und erneut Status holen. Fehlende/formwidrige Rückgabe ist kein
Erfolg. Solange andere noch schreiben, keinen Test über das ganze Repo starten. Pfadkonflikt:
Auftrag hält an; nicht parallel in dieselbe Datei schreiben. Controller entscheidet und
protokolliert Pfadvergabe erst bei freiem Pfad; unsichere Zustände fragen. Gemeinsame Dateien,
Generatoren, Formatierer über das Repo und feste Ressourcen bleiben beim Schluss-subtask
mit allen anderen als Vorgängern, nie beim Controller.

Wenn alle delegierten Schreiber nachweislich ruhen und der Status `validationRequired: true`
meldet, zuerst `k_playbook_split_validate` mit `projectDir`, `ref`, `token`, `since_revision`
aufrufen. Das gilt bei Wiederaufnahme ebenso wie nach direktem `failed`, auch wenn die Bytes
unverändert sind. **Nach jeder ruhenden Welle prüfen**, auch nach der letzten Reparaturwelle
und vor der Budgetfrage, nicht erst am Ende der Reparaturkette. Teilleistung bleibt `failed`;
kein künstliches `done`, um die Prüfung auszulösen. Solange dieselbe Welle noch läuft, dürfen
weitere vom Status freigegebene Parallelteile starten; keine Folgearbeit ohne Grün.

Das Programm prüft Pfade gegen die Wellenbasis, gleicht Änderungsangaben ab und führt die
volle bestätigte Validierung aus. Exit-Code, Dauer, Stand und lokales Protokoll auswerten;
kein frei behauptetes `wave-validated`. Eine nicht ausgeführte oder abgebrochene Validierung
ist kein Reparaturbeleg. Bei fehlendem Beleg erst die Ursache klären und prüfen, nicht
`retry` oder `new-subtask` melden. Rot aus der tatsächlich ausgeführten Validierung erlaubt
nur gezielte Reparatur. Grün macht einen `failed`-Teil weder fertig noch seine Nachfolger
bereit. Rahmen geändert oder Befehl gesperrt: Nutzer fragen, nichts am Programm vorbei
ausführen und keine Prüfung abschwächen.

## Fehler und Entscheidungen

Bei Rot einen read-only Analyse-Sub-Agenten delegieren (kein weiterer Moderator), Ursache
und Zuordnung über Pfade/Änderungsangaben ermitteln, nicht Urheberschaft aus dem Diff raten.
Innerhalb Intent, bestätigten Pfaden und Budget selbst entscheiden und jede Entscheidung als
`decision` melden. Gezielte Wiederholung eines gescheiterten Teils mit `retry`, danach
`started`; neue Anweisung enthält Analyse. Falls ein schon als `done` gemeldeter Teil erst
in voller Validierung scheitert, ihn nach der Analyse als `failed` mit seinen vollständigen
`changedPaths` melden: Das Programm erlaubt dies nur für Teilnehmer der roten Welle bei
ruhendem Arbeitsbaum. Eine reine Umstufung mit denselben Pfadangaben macht den eben
geprüften Stand nicht ungeschehen. Danach Status prüfen und erst mit gültigem Beleg `retry`
melden; lehnt das Programm den Übergang ab, anhalten statt Zeilen
manuell umzuschreiben oder Budget zurückzusetzen.

Nach ausgeschöpfter Wiederholung einen Ersatz entwerfen: **die gesamte noch fehlende
Leistung** des Originals, nicht nur den sichtbaren Fehler. Der Ersatz erhält Pfade, Vorgänger
und Nachfolger; Original wird `superseded` und braucht keine eigene Abnahme. Vor Anwenden
maschinelle Split-Prüfung und eine read-only Critic-Runde delegieren; erst mit deren gültigem
Ergebnis `new-subtask` melden. Das Programm prüft Graph und Budget erneut. Kein neuer
ungeprüfter Teil direkt per Dokumentwerkzeug. Budget: eine Wiederholung je gescheitertem
Teil, insgesamt höchstens so viele Ersatzteile wie ursprüngliche, maximal fünf. Unterbrochene
Versuche verbrauchen keines. Bei Budgetende Nutzer fragen; keine neuen Starts.

Nutzer fragen bei Unsicherheit, Intent-/Pfadüberschreitung, Budgetende, fremdem Schreiber,
Sperrverlust, `unclear`, geändertem Rahmen, gesperrtem Befehl, kritischer Hinnahme sowie vor
nicht gedecktem Verwerfen oder Außenwirkungen. Antwort und Entscheidung programmatisch
protokollieren. Während der Rückfrage Sperre halten, sofern sie nicht verloren ist; vor
Fortsetzung prüfen und Status neu holen. Abbruch meldet den Grund, holt Status und stellt
die delegierten Schreiber fest; niemals durch bloßes Freigeben ihr Ende behaupten.

## Gemeinsames Review und Abschluss

Nach letzter grüner Welle genau **einen Gesamtdiff** gegen den gemeinsamen Snapshot und das
bestehende Review nach `k-playbook:/commands/_task-run/diff-review.md` delegieren, mit
`REVIEW_MODE=controller`, Typ `Erstreview`, gemeinsamer Snapshot-Basis, gesichertem Nachstand,
Umfang, Rezept und Validierungsbelegen sowie den Verweisen des parent task und aller
ursprünglichen/ersetzenden subtasks. Maßstab ist der ganze Verbund. Der dortige Abschnitt
„Verbundmodus: read-only Rückgabe“ ersetzt ausdrücklich alle Append- und Rückgabeschritte:
keine Append-Operation am parent task, ausschließlich sein JSON-Vertrag. Kein `/k-review`.

Vor einem `review`-Ereignis die Rückgabe prüfen: genau ein JSON-Objekt, `status: "valid"`,
passende Auftragsmetadaten, nichtleerer `report` mit beiden Diff-Abschnitten und
`### Review: Befunde` einschließlich Rezept und Build-/Testbeleg, drei wohlgeformte
Befundlisten, deren Inhalte und Anzahlen mit dem Bericht übereinstimmen, und leerer `reason`.
Ein `aborted`-Objekt oder jede fehlende/widersprüchliche Angabe ist ungültig: wiederholen,
nicht als grünes Review zählen und kein `review`-Ereignis melden. Der Controller liest
keinen Diff inhaltlich; er übernimmt den Bericht unverändert in `review.message`, gefolgt
von den Befundlisten als offenem Bestand, und setzt `review.critical` auf die Länge von
`critical`. Damit bleiben Diff, Rezept, Prüfbelege und Befunde über das Programm erhalten. Wichtige und kritische
Befunde und Intent-Lücken an Ausführungs-Sub-Agenten delegieren; Budget und Pfade gelten
weiter. Betroffene fertige Teile nach aktuellem `review` mit `failed` und einer nichtleeren
Begründung zur Korrektur zurückmelden, dann den budgetgeprüften `retry`-Weg benutzen.
Auch ein Review ohne kritische Befunde protokolliert wichtige Befunde und Intent-Lücken
in `message`; kein verfrühter Abschluss. Danach volle Programmvalidierung und neues Gesamtreview, bevor fortgefahren wird.

Intent-Critic nach `k-playbook:/commands/_task-run/intent-alignment.md` **vor Abschluss**
read-only auf den ganzen Verbund anwenden (ebenfalls keine Dokumentoperationen). Ergebnis mit
`intent` melden; Teilweise/Nein ist eine offene Leistung, nicht bloß eine Warnung nach done.
Status neu holen und Abschlussbedingungen auswerten. Erst `finished: true`, aktuelle grüne
volle Validierung, gültiges Review ohne offene kritische Befunde (außer protokollierter
Nutzerhinnahme) und erreichter Intent erlauben `k_playbook_doc_done` am parent task.
Keine unfertige Leistung als Todo auslagern. Sperre erst nach Ende aller Schreiber und des
Laufs freigeben. Abschluss nennt erledigte/ersetzte Teile, Entscheidungen, Budget, volle
Validierungen und Protokolle, Review, Intent und alles Offene. Doku-Nachzug bleibt Schritt 7.
