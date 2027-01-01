---
title: Task ausgeführt, nicht abgeschlossen
description: Modul für /k-task-run, vom Hauptkontext gelesen, wenn in 5a die Kennzeile „ausgeführt“ eines Tasks trifft — die Rückfrage mit den Optionen abschließen oder anhalten, und was „abschließen“ tut (Befund-Leser, Status nach Review, Abschluss ohne erneute Ausführung).
---

# Task ausgeführt, nicht abgeschlossen

Dieses Modul liest der Hauptkontext von `/k-task-run`, wenn in 5a die Kennzeile „ausgeführt“
eines Tasks **trifft**: Der Task ist ausgeführt, aber nicht abgeschlossen — nach der
Stopp-Abfrage in 5f angehalten, oder eine Sitzung endete zwischen Kopf und `done/`. Er hat
`TASK_REF`, `TASK_FILE`, `REVISION` und die Zeilennummer `ZEILE` der letzten Kennzeile
„ausgeführt“, die trifft. Der Task wird nicht erneut ausgeführt; lies nur die nötigen Belege
für den Abschluss, nicht den Task-Auftrag.

Fertig-Meldung (`Rückfrage: nicht abgeschlossen`), dann:

```
<TASK_FILE>: bereits ausgeführt, nicht abgeschlossen — Review, sein Ergebnis oder
kritische Befunde offen (siehe ## Ausführung).

Wie weiter?
  (a) abschließen  - offene Punkte erledigt oder akzeptiert, Task wandert nach done/
  (b) anhalten     - der Lauf endet hier, keine weiteren Tasks
```

- (a): Ermittle Abschnitt und Rahmen mit der Prüfung unten. Nur bei nachgewiesener Abwesenheit
  eines Rahmens gilt der Alt-Abschluss. Bei vorhandenem gültigem Rahmen löse `EXEC_ROOT`
  lesend nach `ausfuehrungskontext.md` aus `Target repo` in
  `## Ausführungskontext` auf (`section`, erster Treffer, Revisionsabgleich), sonst gilt
  die Projektwurzel. Führe dabei keinen Branch-Preflight mit Wechsel oder Anlage aus.
  Übernimm `SNAPSHOT` und `REVIEW_SCOPE` ausschließlich aus dem gespeicherten Rahmen;
  das aktuelle `DIFF_ENABLED` darf einen gespeicherten Pflichtdiff nicht abschalten.
  Weiter mit `abschluss.md` wie in 5f, Schritt 6: Rahmen prüfen, ggf. Pflichtdiff schreiben,
  letzten gültigen offenen Befundbestand mit dem Befund-Leser im geprüften Abschnitt lesen
  und den Abschluss vollziehen. Bestätigt behobene Befunde kommen nicht erneut in die Todo-Abfrage.
  Die Abschlussmeldung schreibt allein `abschluss.md` nach seinen Prüfungen. 5f.1 läuft
  nicht; steht dort `PR required: true`, nennt der Command den PR als offenen Schritt.
  Erst nach erfolgreichem Abschluss weiter mit dem nächsten Task.
- (b): Der Lauf endet, keine weiteren Tasks.

Kein automatisches Beheben, kein erneutes Review, keine erneute Ausführung.

## Abschnitt und Rahmen nachweisen

Diese Prüfung ist auch für den Befund-Leser in 5f maßgeblich; führe nur diesen Abschnitt
als Leseprüfung aus, nicht die Alt-Abschlussfrage.

1. Ermittle zuerst nur die Abschnittsgrenzen und Codezäune mit `k_playbook_doc_grep`
   für `TASK_REF` (mit Zeilennummern, ohne `count_only`). Suche nicht dokumentweit nach
   Kommentaren oder Rahmenmarkern. Suchmuster für Grenzen (Go-Regex, `<TASK_FILE>` als
   Literal einsetzen):

   ```text
   (?i:^[\s\p{Zs}]*#{1,6}[\s\p{Zs}]*Ausführung\b)|^<!-- k-task-run: (?:(?:executed|ausgeführt|aborted|abgebrochen) <TASK_FILE>|(?:reopened|wieder geöffnet) <TASK_FILE> [0-9-]+) -->$|^ {0,3}(?:\x60{3,}|~{3,})
   ```
   Nur die exakt geschriebenen eigenen Laufkennzeilen können Grenzen bestätigen; das
   breitere Überschriftenmuster findet auch Grenzverdacht. Die Markerprüfung folgt
   getrennt und nur im ermittelten Abschnitt.
2. Werte nur eine vollständige Trefferliste aus: kein Fehler, `truncated` nicht `true`,
   `count` entspricht der Zahl gelieferter Treffer und die Revision entspricht `REVISION`
   aus 5a (Replica-Nachlauf nach `k-playbook:/instructions/on-demand/tasks.md`, „Lesen und
   schreiben“). Ein abgeschnittenes Grep ist kein Beleg. Meldet es explizit `truncated: true`
   bei `count` größer als der gelieferten Trefferzahl, ersetze die Liste durch eine neue,
   vollständige Suche: Lies das Dokument dazu lückenlos ab Zeile 1 in begrenzten
   Zeilenfenstern und wende dasselbe Muster lokal an (Rohlesen unten). So können selbst
   viele exakte Kennzeilen in Codezitaten die Prüfung nicht abschneiden. Bei fehlenden,
   widersprüchlichen oder nicht lesbaren Daten anhalten: weder regulär noch als Alt-Task
   abschließen. `count_only` ersetzt keine vollständige Liste mit Zeilennummern.

   **Rohlesen:** `k_playbook_doc_read` mit `includes: false` und `lines: "von-bis"`;
   Fenster von höchstens 100 Zeilen, bei abgeschnittener Anzeige kleinere Fenster.
   Prüfe je Antwort Fehlerfreiheit, `REVISION`, gleiches `totalLines` für alle Rohlesungen
   und exakt die erwartete Zahl Zeilen (nur bis `totalLines`; ein abschließender Umbruch
   ist keine zusätzliche Zeile). Bestätige lückenlose Abdeckung des angeforderten
   Bereichs ohne abgeschnittene Zeilen, sonst anhalten.
3. Paare Codezäune ab Dokumentanfang in Zeilenreihenfolge: gleicher Zeichentyp, Schlusszaun
   mindestens so lang wie der Anfangszaun und ohne Zusatz außer Leerraum. Ein unklarer
   Zaunverlauf blockiert den Abschluss. Zitate im Codeblock sind weder Marker noch Grenzen.
   Bestätige bei `ZEILE` die eigene exakte Kennzeile „ausgeführt“ und zwei Zeilen davor
   `## Ausführung`, beide außerhalb eines Codeblocks. In 5f ohne übergebene `ZEILE` gilt
   die letzte eigene exakte Kennzeile außerhalb von Codeblöcken, sofern sie zum soeben in
   5f, Schritt 2 bestätigten Kopf gehört und kein „wieder geöffnet“ folgt; bei Zweifel
   anhalten. Der Abschnitt reicht nach `ZEILE` bis ausschließlich zur nächsten bestätigten
   Grenze außerhalb von Codeblöcken (weiterer Kopf `## Ausführung` mit eigener exakter
   Kennzeile „ausgeführt“ oder „abgebrochen“ zwei Zeilen darunter, oder eigene exakte
   Kennzeile „wieder geöffnet“), sonst bis zum Dokumentende. Ein Ausführungskopf muss von
   seiner Kennzeile durch eine Leerzeile getrennt sein; prüfe diese Zeile mit
   `k_playbook_doc_read` (`lines`, `includes: false`, gleicher Revisionsabgleich). Aus
   diesem Lesen kommt auch `totalLines`. Ein Grenzverdacht im geprüften Bereich außerhalb
   von Codeblöcken ohne bestätigte Form, eine verwaiste Laufkennzeile oder ein Widerspruch
   zur Auswahl der letzten gültigen Kennzeile in 5a blockiert den Abschluss. Eine unklare
   Grenze darf den Suchbereich nicht verkürzen.
4. Lies nur `ZEILE + 1` bis `ENDE - 1` per Rohlesen; bei leerem Bereich gibt es keinen
   Erfolgskopf. Gleiche `totalLines` mit Schritt 3 ab. Wende auf jede Zeile außerhalb der
   festgehaltenen Codeblöcke das Suchmuster für Marker-Kandidaten (Go-Regex) an:

   ```text
   (?i)^[\s\p{Zs}<>!\x60-]*(?:k-[\pL\pN_-]+-run(?:[^\pL\pN_-]|$)|(?:closing[\s\p{Zs}_-]*frame|abschluss[\s\p{Zs}_-]*rahmen)(?:[\s\p{Zs}:]|-->|$)|k-[\pL\pN_-]+[\s\p{Zs}]*:[\s\p{Zs}]*(?:(?:closing[\s\p{Zs}_-]*frame|abschluss[\s\p{Zs}_-]*rahmen)\b|[\pL\pN_-]+[\s\p{Zs}]+(?:\{|[0-9]{3}-[^\s\p{Zs}]+\.md(?:[\s\p{Zs}]|-->|$)))|[\pL\pN_-]*[\s\p{Zs}]*:[\s\p{Zs}]*(?:closing[\s\p{Zs}_-]*frame|abschluss[\s\p{Zs}_-]*rahmen)[\s\p{Zs}]+[0-9]{3,}-[^/\s\p{Zs}]+\.md[\s\p{Zs}]+\{|#{1,6}[\s\p{Zs}]*Ausführung\b)
   ```
   Reserviert sind führende Namensräume der Form `k-…-run` (auch ohne Doppelpunkt
   oder mit unbekanntem Markernamen), die führenden Rahmenwörter `closing-frame` und `abschlussrahmen`
   (auch getrennt geschrieben) und `k-…:` mit Rahmenwort oder einem Markernamen
   direkt vor `{` oder einem Task-Dateinamen. Auch ohne intakten Namensraum ist
   die Folge aus Doppelpunkt, Rahmenwort, Task-Dateiname und `{` am Zeilenanfang
   eine Rahmensignatur; das JSON muss für die Kandidatenerkennung nicht gültig sein.
   Das Muster erfasst auch verbliebene Zeilen mit Ausführungsüberschrift als Grenzverdacht.
   Freie HTML-Kommentare ohne diese Signaturen sind erlaubt; der Kommentaröffner allein
   ist kein Laufmarker. Nur exakt gültige Fortschritts- oder Snapshot-Kennzeilen nach `tasks.md`
   sind neben dem Rahmen erlaubt (beim Snapshot muss der Dateiname stimmen). Jeden anderen
   Marker-Kandidaten als unbekannt oder beschädigt behandeln und den Abschluss blockieren.
   Der einzige erlaubte Rahmen steht unmittelbar nach `ZEILE`, exakt
   `^<!-- k-task-run: (?:closing-frame|abschlussrahmen) <TASK_FILE> (.+) -->$` (Dateinamen als Literal maskieren)
   mit gültigen Feldern gemäß 5f, Schritt 2. Ein beschädigter, doppelter oder versetzter
   Rahmeneintrag blockiert den Abschluss. Gültig ist auch der ältere Rahmen mit Branch oder
   Commit und `snapshot: null`. Nicht den gerade ausgecheckten Branch oder eine ältere
   Kennzeile übernehmen.
5. Nur wenn im bestätigten Abschnitt **kein Rahmeneintrag** und kein unbekannter oder
   beschädigter Kandidat vorkommt und unmittelbar nach `ZEILE` der alte Erfolgskopf
   `**Status:** Erfolgreich ausgeführt` steht (Leerraum am Zeilenende erlaubt), gilt der
   Alt-Abschluss. Bei abweichendem oder fehlendem Kopf ist die Abwesenheit nicht belegt:
   anhalten, keine Alt-Abschlussfrage. In 5f muss der geprüfte Rahmen mit dem gerade
   gespeicherten übereinstimmen; dort gibt es keinen Alt-Abschluss.
6. Halte den geprüften `ABSCHNITT` fest: `ZEILE` (Kennzeile, exklusiver Anfang), `ENDE`
   (Zeile der nächsten bestätigten Grenze, exklusiv, oder `totalLines + 1` am Dokumentende),
   die Zeilenbereiche der Codeblöcke darin (einschließlich Zäunen) und die geprüfte `REVISION`.
   Diese Angaben gelten zusammen und nur für diese Revision. Weder der Hauptkontext noch
   der Befund-Leser zieht innerhalb dieses Bereichs eine neue Ausführungsgrenze.

## Alt-Abschluss ohne Rahmen

Lies nur den dokumentierten Stand des bestätigten aktuellen Ausführungsabschnitts:
Ermittle mit `k_playbook_doc_grep` die Diff-Überschriften samt Zeilennummern (und den
dokumentierten Umfang, soweit zuordenbar) nur innerhalb `ZEILE < Zeile < ENDE` und
außerhalb der festgehaltenen Codeblöcke. Starte den Befund-Leser mit `ABSCHNITT` nach
`abschluss.md`. Meldet er `Review: Abschnitt nicht verifiziert`, halte an. Lies aus
`## Ausführungskontext` allenfalls noch `PR required` für den offenen PR-Schritt. Gleiche die
Revision nach der Revisionskette ab; bei abweichender Revision oder unvollständiger
Diff-Trefferliste anhalten. Nenne den vorhandenen Diff- und Review-Stand, einschließlich
fehlender oder nicht lesbarer Angaben. Ein vorhandener Diff bleibt historisch; er belegt
keinen aktuellen Endstand. Verweise auf den Ausführungsabschnitt, ohne einen Fix-Diff als
Gesamtdiff auszugeben oder unbekannte Befunde als leer zu melden.

Sende die Fertig-Meldung und frage **gesondert**: „Alt-Task ohne gespeicherten Rahmen: nur
mit dem dokumentierten Review-/Diff-Stand abschließen, ohne Endstandprüfung und ohne neuen
Gesamtdiff?“ Die Wahl (a) allein genügt nicht. Bei fehlender eindeutiger Zustimmung bleibt
der Task offen. Keine Prüfung des aktuellen HEAD als Ersatz, kein Branchwechsel und kein
nachträglicher Rahmen oder Snapshot.

Nach ausdrücklicher Zustimmung und erneuter Sperr- und Revisionsprüfung sammle die Befunde
wie beim regulären späteren Abschluss und folge `abschluss.md`, „Verschieben, Pfade, Snapshot“.
Kennzeichne den Alt-Abschluss in der Abschlussmeldung und in der Zusammenfassung: nur
vorhandener Stand, kein geprüfter Endstand. Kein Diff-Auftrag, keine Git-Operationen an einem
ungeprüften Repository; Pfade und Ref-Cleanup entfallen.
