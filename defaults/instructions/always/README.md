# instructions/always

Die Teile hier gelten in jeder Sitzung. k-playbook baut sie zu einem Text zusammen und
liefert ihn unter `k-playbook:/instructions/always/` aus; das Briefing trägt denselben Text
vorweg (`documents.always.content`), eine Sitzung muss ihn also nicht eigens lesen.

Für Sitzungen fasst `on-demand/k-playbook.md` den Mechanismus zusammen; ändert sich hier
etwas, ist sie nachzuziehen.

## Was hier steht

Pflichten, Verbote und Auslöser bleiben hier. Verfahren, Formate und Erläuterungen
stehen auf Abruf; der Always-Satz sagt, wann die Anweisung zu lesen ist.

## Zusammenbauen

- Aufgenommen werden nur Dateien dieses Verzeichnisses, deren Name mit einer Ziffer beginnt,
  nicht aber Unterverzeichnisse und nicht diese `README.md`. Eine Datei ohne Ziffer vorn wird
  nicht aufgenommen und als Problem gemeldet.
- Mitgelieferte und lokale Teile werden gemeinsam
  nach der Ziffer am Anfang des Namens sortiert, und zwar numerisch: `20-` kommt vor `100-`.
  Bei gleicher Ziffer entscheidet der Name. Die lokalen Teile liegen in der Collection des
  Projekts unter `keph:/k-playbook/instructions/always/`.
- Ein gleichnamiger lokaler Teil ersetzt den mitgelieferten vollständig. Ein leerer lokaler
  Teil schaltet ihn ab. Leer heißt: nur Leerzeilen und Zeilen, die mit `#` beginnen — auch
  eine Datei nur aus Überschriften schaltet also ab.
- Das Frontmatter eines Teils wird vor dem Zusammenfügen entfernt.

## Die Ziffer gehört zum Namen

Überlagert wird am vollständigen Dateinamen, Ziffer eingeschlossen. Ein lokaler
`100-projektwissen-zuerst.md` ersetzt genau diesen Teil, ein lokaler
`150-projektwissen-zuerst.md` wäre ein neuer daneben. Deshalb bleiben die Nummern der
mitgelieferten Teile stabil; einen mitgelieferten Teil umzubenennen ist eine
Vertragsänderung. Verwaiste lokale Teile werden nicht erkannt.

## Nummernbereiche

- Mitgelieferte Teile tragen Nummern unter 1000.
- Lokale Teile tragen Nummern ab 1000 und stehen damit hinter allem Mitgelieferten. Wer einen
  lokalen Teil gezielt davor setzen will, wählt eine kleinere Nummer.

## Offene Stellen markieren

Eine Stelle, die später angepasst werden muss, bekommt einen HTML-Kommentar mit dem Marker
`NACHZIEHEN:`:

```markdown
<!-- NACHZIEHEN: was später anzupassen ist und warum -->
```

Der Kommentar steht direkt unter dem betroffenen Absatz und nie in einer Tabelle, weil er sie
sonst zerteilt. Alle offenen Stellen findet `grep -rn "NACHZIEHEN:"`.

## Teile

- `010-verweise.md`: Präfixe, Lesewege und Verbote; Aufrufdetails und Beispiele unter „Verweise lesen“ in
  `k-playbook:/instructions/on-demand/verweise-nachziehen.md`. Steht als
  Erstes, weil alle weiteren Teile Verweise benutzen.
- `020-projektregeln-nicht-in-agents.md`: `CLAUDE.md` und `AGENTS.md` bekommen keine
  Projektregeln, Notizen oder Hinweise; `CLAUDE.md` ist nur der Include, Projektregeln gehören in
  die Instructions der Collection. Eigene Datei statt Teil von `030-briefing.md`, damit beide Regeln eigenständig bleiben.
- `030-briefing.md`: Die Regeln jeder Sitzung zum Briefing — einmal laden, Datum, Post, die Umgebungsprüfung `health` in der ersten Antwort nennen und nichts still beheben,
  nichts selbst lesen, Ablegen nur als `keph:`-Verweis oder unter `.k-playbook/`, dazu der
  Satz, der auf `on-demand/k-playbook.md` zeigt: zu lesen, bevor eine Sitzung über k-playbook
  Auskunft gibt oder eine Projektregel anlegt, ändert, verschiebt oder abschaltet. Steht gleich
  nach den Verweisen, weil das Briefing das Erste ist, was eine Sitzung liest; Nachschlagbares
  dazu liegt in `on-demand/briefing-felder.md`.
- `100-projektwissen-zuerst.md`: Projektdoku vor Code; Suchpflichten hier, Details in
  `k-playbook:/instructions/on-demand/projektwissen.md`.
- `200-befunde-festhalten.md`: Erkenntnisse aus Analyse und Fehlersuche festhalten.
- `210-workbench.md`: Den Stand eines laufenden Vorhabens in der Workbench führen. Steht
  hinter den Befunden; Werkzeuge und Format stehen in
  `k-playbook:/instructions/on-demand/workbench.md`. Beide stehen hier, weil beide sagen, was eine Sitzung während der Arbeit festhält.
- `220-regeln-anwenden.md`: Doku nachziehen — nach einer Änderung am Code Handdoku,
  `README.md` und die projekteigenen Regeln (Instructions und Ähnliches wie Skills) im selben
  Arbeitsgang nachziehen; für die erzeugte Doku einen
  Auftrag nach `on-demand/doku-auftraege.md` einreihen. Dort steht auch der Status
  des derzeit inaktiven `/k-enforcement`. Steht hinter Befunden und Workbench, weil auch er sagt, was eine Sitzung
  während der Arbeit festhält, und vor den Tasks, weil er für jede Änderung gilt, ob mit Task
  oder ohne.
- `300-arbeiten-in-tasks.md`: Was über einen trivialen Einzelschritt hinausgeht, wird ein
  Task in `keph:/user/~/tasks/` — `/k-task-create`, `/k-task-refine`, `/k-task-run`. Steht
  hinter Befunden und Workbench, weil es sagt, wie Arbeit ihren Weg nimmt, nachdem klar ist,
  was festgehalten wird; die Form eines Tasks liegt in `on-demand/tasks.md`.
- `400-github-ueber-run.md`: Netzbefehle von git und `gh` gegen das Repo eines Dienstes
  laufen über `k-playbook github run <dienst>`; ohne Dienst gilt das Bisherige. Steht als
  hinter den Arbeitsabläufen, weil es nicht sagt, wie Arbeit festgehalten oder geführt wird, sondern einen
  einzelnen Zugriffsweg regelt, den die Sitzung erst beim Ausführen braucht; Ausnahmen,
  Fehlerbild und Verbote liegen in `on-demand/github.md`.
- `410-session-kommunikation.md`: Macht die Kommunikation unabhängiger Sessions bekannt, in
  OpenCode über die Session-API, in Claude Code über `SendMessage`. Die Anweisung auf Abruf beschreibt die Kontaktkarte
  (`/k-session-contact`) und die Werkzeugwege. Steht nach dem
  GitHub-Zugriffsweg als weiterer gezielter Zugriff; die Wege beider Clients bleiben getrennt.
- `420-git-surgeon.md`: Nimmt ein Commit nur einen Teil des Arbeitsbaums auf, wird
  `git-surgeon` über den Skill `git-surgeon` benutzt; dazu, welche Subkommandos ohne Freigabe
  gehen, welche das ausdrückliche Wort des Nutzers brauchen und welche nie. Die Regeln betreffen
  nur den Gebrauch von git-surgeon. Steht nach den gezielten Zugriffswegen, weil auch er ein
  einzelnes Werkzeug regelt; Die Sperrpflicht für Rebase steht hier; Sperrverfahren und fremde Installation stehen in `on-demand/git-surgeon.md`. Bewusst kurz: Der Klartext des
  Briefings ist gedeckelt (`TestBriefingKlartextBleibtUnterDerGrenze`).
