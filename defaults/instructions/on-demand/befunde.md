---
title: Befunde festhalten
description: Wie ein Befund aus Analyse und Fehlersuche geschrieben wird — nur Wissen für später, nie ein Fehler, der behoben werden soll (der wird behoben oder Task, Todo, Meldung); ein Dokument je Befund in queue/findings/, Kopf mit thema, sicherheit, sitzung, entstanden und ziel, Rumpf mit Befund, Beleg und Sackgassen; dazu Widerlegen, was nicht hineingehört und was /k-danke daran ändert.
---

## Befunde festhalten

Herauszufinden, wie fremder Code funktioniert, welche Absicht dahinterstand und was womit
zusammenhängt, kostet lange Suchen und echte Testläufe. Ein Befund hält das Ergebnis fest,
damit es in die Wissensablage übernommen werden kann, statt beim nächsten Mal neu erarbeitet
zu werden. Das gilt für Belegtes, für Widerlegtes und für ausgeschlossene Sackgassen.

Ein Befund ist **nur Wissen für die Zukunft**. Er wird gelesen, nicht abgearbeitet: Niemand
geht die Befunde durch, um etwas zu erledigen. Was jetzt gelöst werden muss, gehört deshalb
nie in einen Befund — dort verschwindet es.

### Fehler sind keine Befunde

Ein Fehler, der behoben werden soll, wird behoben, nicht festgehalten. Dasselbe gilt für
einen Verbesserungswunsch. Für jeden Fehler, den du findest, stellst du sicher, dass er
behoben wird:

| Lage | Was du tust |
|---|---|
| Der Fehler gehört zu deinem Auftrag. | Du behebst ihn in dieser Sitzung. |
| Er gehört nicht dazu, das Projekt muss ihn beheben. | Ein Task mit `/k-task-create`, wenn er mehr als ein Einzelschritt ist, sonst ein Todo mit `k_playbook_todo_add`. |
| Jemand anderes muss ihn beheben, etwa k-playbook, Kephalaion oder ein anderes Projekt. | Eine Meldung mit `/k-feedback`; Ziel-Collection ist die des Projekts, das den Fehler beheben soll. |

- **Das gilt auch während eines Tasks.** Findest du beim Ausführen eines Tasks einen Fehler
  außerhalb seines Auftrags, behebst du ihn nicht nebenbei und schreibst ihn nicht als Befund,
  sondern legst ein Todo an oder meldest ihn als Blocker, wenn er den Task aufhält.
- **Nenne dem Nutzer jeden Fehler** und wo er jetzt steht: behoben, Task, Todo oder Meldung.
  Ein Fehler, der nur in deiner Antwort steht, gilt als nicht gesichert.
- **Der Kern darf zusätzlich ein Befund sein.** Was du beim Eingrenzen oder Beheben über den
  Mechanismus lernst — warum der Fehler entsteht, welche Wege nicht tragen —, ist Wissen für
  später und darf ein Befund werden. Er ersetzt die Behebung nie.

Geschrieben wird **während** der Arbeit, nicht erst am Ende. Eine lange Sitzung wird
zwischendurch komprimiert; wer bis zum Schluss wartet, hat die Einzelheiten der frühen
Fehlersuche dann nicht mehr.

### Wann

| Stufe | Anlass | Umfang |
|---|---|---|
| 1 | Eine Erkenntnis ist belegt. | Knapp: Befund, Beleg, Sicherheit. |
| 2 | Ein Problem wurde erkannt **und gelöst**. | Zusätzlich: Frage, Hintergrund, ausgeschlossene Wege. |
| 3 | Die Sitzung ist zu Ende. | `/k-danke`: vorlegen, nachtragen, `ziel` erfragen. |

Schreib den Befund, sobald die jeweilige Stufe erreicht ist. Stufe 1 und 2 laufen ohne Rückfrage.
Jeder Befund nennt Befund, Beleg und Sicherheit; „Kopf“ und „Rumpf“ zeigen die Form. Gemeldet
wird in einer Zeile, welcher Befund angelegt wurde, nicht sein Inhalt.

### Wohin

- **Ein Dokument je Befund** in `keph:/queue/findings/`. Anlegen mit `k_playbook_doc_create`,
  Sorte `findings`, Kurzname: der Befund in wenigen Worten. Die Antwort nennt den Verweis.
  Den Inhalt schreibst du gleich danach mit Kephalaion `write`, `collection` gleich
  `kephalaion.address`.
- **Ein Befund wird nach dem Schreiben nicht mehr geändert.** Einzige Ausnahme ist `ziel`, das
  `/k-danke` nach Bestätigung durch den Nutzer setzt. Wer etwas ergänzen will, schreibt einen
  neuen Befund.
- **Auf einen Befund wird nicht verwiesen.** Er wartet darauf, in die Wissensablage übernommen
  zu werden, und verschwindet danach. Was ein laufendes Vorhaben als Beleg braucht, steht in
  seinem Workbench-Thema; was der Code braucht, steht im Kommentar am Code. Die Regel gilt für
  die ganze Queue und steht in `k-playbook:/instructions/always/010-verweise.md`.
- **Ist Kephalaion nicht erreichbar** (`kephalaion_unavailable`, `kephalaion.ok` nicht `true`),
  weichst du nicht auf die Platte aus. Sag es und gib den Befund vollständig in deiner Antwort
  wieder, damit er nicht verloren geht.

Nicht hierher gehören:

- **Fehler und Verbesserungswünsche**, die erledigt werden sollen. Sie werden behoben oder
  stehen als Task, Todo oder Meldung (Abschnitt „Fehler sind keine Befunde“).
- **Arbeitsstände** — wo ein laufendes Vorhaben steht, was offen ist, was als Nächstes kommt.
  Sie gehören in die Workbench (`keph:/user/~/workbench/`).
- **Betriebsfallen und prüfbare Regeln als fertiger Text.** Was eine Falle oder eine Regel
  werden soll, ist zuerst ein Befund. Was daraus wird, entscheidet der Nutzer in `/k-danke`
  über `ziel`.

### Kopf

Der Kopf trägt bewusst deutsche Schlüssel und weder `type:` noch `generated:`. Ein Befund darf
auf keinen Blick wie ein fertiges Dokument der Wissensablage aussehen.

```markdown
---
title: "<der Befund in einem Satz>"
thema: "<wenige Worte, unter denen verwandte Befunde zusammengehören>"
sicherheit: bestaetigt | unbestaetigt | widerlegt
sitzung: <session aus dem Briefing>
entstanden: arbeit | k-danke
ziel:
---
```

- `title` zeigen `k_playbook_doc_list` und das Briefing an; der Wert steht wie jeder Wert in
  freiem Text (auch `thema`) in doppelten Anführungszeichen, ein `"` im Wert wird `\"`, damit
  jeder YAML-Leser genau diesen Text liest, auch bei „: “ oder „ #“. `sicherheit`, `entstanden`
  und `ziel` bleiben, wie die Vorlage sie zeigt.
- `thema` gruppiert. Verwende dasselbe Thema wie ein vorhandener Befund, wenn es dieselbe
  Frage ist; die Übernahme bündelt danach.
- `sitzung` ist die Kennung deiner Sitzung, das Feld `session` des Briefings (im Klartext die
  Zeile `Sitzung:`). Daran findet `/k-danke` die Befunde dieser Sitzung. Hast du das Briefing
  neu geladen, nimm die neue Kennung.
- `entstanden` ist `arbeit` für alles, was während der Arbeit geschrieben wird, und `k-danke`
  für das, was `/k-danke` nachträgt. Ein vorhandener Befund kann `migration` tragen; neu
  vergeben wird der Wert nicht.
- `ziel` bleibt beim Schreiben leer. Nur `/k-danke` setzt es, und nur nach Bestätigung durch
  den Nutzer: `wissen` (Projektwissen für die Wissensablage), `falle` (was man vor dem Handeln
  wissen muss), `regel` (was jedes Mal zu geschehen hat) oder `verwerfen` (nicht übernehmen).

### Rumpf

```markdown
**Befund:** <die Antwort, in einem Satz>
**Beleg:** <pfad:zeile, Testlauf mit Kommando und Ausgabe, oder Log-Stelle>
**Frage:** <was wollten wir wissen>                    (ab Stufe 2)
**Warum es so ist:** <Absicht oder Historie>           (ab Stufe 2, nur wenn erkennbar)
**Sackgassen:** <was geprüft und ausgeschlossen wurde> (ab Stufe 2)
```

- **`Sackgassen:` ist das Wertvollste am ganzen Befund.** Was ausgeschlossen wurde, steht
  nirgends im Code und ist genau das, was die nächste Sitzung sonst noch einmal durchläuft.
  Mit Begründung, nicht als bloße Aufzählung.
- **`sicherheit`** hat genau drei Werte:
  - `bestaetigt`: am Code oder an einem Testlauf belegt. Der Beleg steht als `pfad:zeile`
    oder als Kommando mit Ausgabe unter `Beleg:`. **`bestaetigt` ohne Beleg ist unzulässig.**
  - `unbestaetigt`: plausibel, aber nicht geprüft. Das ist der Standard.
  - `widerlegt`: die These wurde geprüft und ist falsch. Ein widerlegter Befund ist ein
    vollwertiger Befund.
- Keine erfundenen Zusammenhänge. Was nicht belegt ist, bekommt `unbestaetigt` und keine
  Ausschmückung.

### Widerlegen

Stellt sich ein früherer Befund als falsch heraus, wird er nicht geändert. Ein neuer Befund
mit `sicherheit: widerlegt` und demselben `thema` nennt die These in Worten, nicht per Verweis,
und sagt, was stattdessen gilt und woran der Irrtum lag. Die Übernahme sieht beide.

### Was nicht festgehalten wird

- Zwischenschritte auf dem Weg zu einer Erkenntnis. Erst das Ergebnis zählt.
- Alles, was der Code selbst schon sagt.
- Was in der Projektdokumentation bereits richtig steht.
- Ablaufplauderei, Terminabsprachen, Werkzeugbedienung.
- **Momentaufnahmen.** Ein Befund muss noch stimmen und nützen, wenn sein Anlass erledigt
  ist. Prüffrage: Hilft er einer Sitzung, die in einigen Monaten an derselben Stelle
  arbeitet? Nicht hinein gehören der Zustand eines bestimmten Commits, Testlaufs oder
  Release („HEAD ist rot“), eine einmalige Störung der Umgebung, ein Übergang zwischen zwei
  Versionen und ein Fehler, der in derselben Sitzung behoben wurde, als bloße Feststellung.
- Steckt in der Momentaufnahme ein bleibender Kern, schreib den Kern und nicht den Moment.
  Ein Kern ist ein Mechanismus, eine Falle, die wiederkommt, ein Grund oder eine Sackgasse.
  Also nicht „make test ist auf HEAD rot“, sondern „der Schutztest X schlägt auch an, wenn
  das Handbuch Y nennt“. Wo ein laufendes Vorhaben gerade steht, gehört in die Workbench.

### Abgeschlossen

`/k-danke` legt die Befunde vor, trägt Fehlendes nach, fragt, was aus ihnen werden soll, und
prüft, ob die Doku nachzuziehen ist.

Eine Analyse gilt nur dann als abgeschlossen, wenn beides zutrifft:

1. Jeder gefundene Fehler ist behoben oder steht als Task, Todo oder Meldung, und die
   Antwort nennt ihn mit seinem Ort. Davon befreit nur die ausdrückliche Entscheidung des
   Nutzers, einen Fehler liegen zu lassen.
2. Für das Wissen trifft eines davon zu:
   - Der Befund steht in `keph:/queue/findings/`, und die Antwort nennt seinen Verweis.
   - Kephalaion war nicht erreichbar, und die Antwort gibt den Befund vollständig wieder.
   - Es wurde geprüft und gesagt, warum nichts festzuhalten war.
   - Der Nutzer hat entschieden, dass nichts geschrieben werden soll.
