---
description: Listet, ergänzt, ändert, hakt ab und löscht die Todos des Projekts. Ohne Argument listen; done/delete/edit/reopen steuern einen Eintrag, alles andere ist ein neuer Eintrag.
argument-hint: "[text | done <id|stichwort> | delete <id|stichwort> | edit <id> <text> | reopen <id>]"
# model: github-copilot/gpt-5.5
allowed-tools: [Bash, mcp__k-playbook__k_playbook_todo_list, mcp__k-playbook__k_playbook_todo_add, mcp__k-playbook__k_playbook_todo_update, mcp__k-playbook__k_playbook_todo_delete, mcp__k-playbook__k_playbook_briefing]
---

# k-todo

## Erster Schritt

Liegt das Briefing in dieser Sitzung vor, nimm es. Sonst rufe `k_playbook_briefing` mit
`projectDir` = Arbeitsverzeichnis, ersatzweise in der Shell `k-playbook briefing`. Ist k-playbook
nicht installiert, brich ab und melde es. Die Regeln zum Briefing stehen in seinem Text der
immer geltenden Anweisungen (`documents.always.content`).

Die Todos liegen als Dokumente unter `todos/` in der Projekt-Collection, die
erledigten unter `todos/done/`. Ihr Format gehört Go. **Sie werden in diesem
Command nie direkt gelesen und nie direkt geschrieben** — weder über Kephalaion
noch mit Read, Write oder Edit. Jede Auskunft und jede Änderung läuft über den
Zugriffsweg aus Schritt 1.

## Schritt 1 — Zugriffsweg wählen

In dieser Reihenfolge, der erste verfügbare gewinnt:

1. **MCP-Werkzeuge.** Bietet der Client `k_playbook_todo_list`,
   `k_playbook_todo_add`, `k_playbook_todo_update` und `k_playbook_todo_delete`
   an, werden sie benutzt. `projectDir` ist `project.dir` aus dem Briefing.
2. **Subkommando.** Bietet er sie nicht an, wird `k-playbook todo …` über Bash
   aufgerufen. Das ist der Normalfall und keine Notlösung: der MCP-Server wird
   pro Projekt registriert und kann fehlen, das Binary ist mit der Installation
   da. Die Ausgabe ist JSON auf stdout.

Beide Wege rufen dieselbe Fachlogik auf und geben dieselben Felder zurück:
kurz `id`, `title`, `summary`; ganz zusätzlich `text`, `created`, `done`
(fehlend heißt offen), `doneMigrated`, `origin`. Alte Todos tragen `problem`, wenn ihr Titel fehlt.

## Schritt 2 — Argumente deuten

| Eingabe | Aktion |
|---|---|
| kein Argument | listen |
| `<id>` | dieses Todo ganz lesen |
| `done <id\|stichwort>` | abhaken |
| `delete <id\|stichwort>` | löschen |
| `edit <id> <text>` | Titel, Zusammenfassung und Text passend ändern |
| `reopen <id>` | wieder öffnen |
| alles andere | neuer Eintrag mit genau diesem Text |

**Listen.** `k_playbook_todo_list` bzw. `k-playbook todo list` liefert die kurze Liste:
Kennung, Titel und Zusammenfassung, ohne volle Texte oder Datum. Ein einzelnes Todo liest du
über `ids: [<id>]` bzw. `todo list --ids <id>` ganz; mehrere Kennungen in einem Aufruf über
`ids: [85, 90]` bzw. `--ids 85,90`. `full: true` bzw. `--full` verlangt ausdrücklich alle
Inhalte. Alle Formen sind seitenweise: Bei `truncated` mit `next.after` als `after` bzw.
`--after` und denselben Filtern weiterholen. Erledigte kommen über `includeDone` bzw. `--all`
dazu, `--done` liefert nur erledigte.

**Anlegen.** `k_playbook_todo_add` mit `title` (Pflicht, einzeilig, bis 100 Zeichen),
`summary` (freiwillig, einzeilig, bis 300 Zeichen) und `text` (freiwillig). Ein Titel kann
das ganze Todo sein. Kurzer Inhalt über den Titel hinaus steht nur in `summary`; langer
Inhalt bleibt unverändert in `text` und bekommt eine knappe Zusammenfassung in `summary`.
Text ohne Zusammenfassung lehnt das Werkzeug ab. CLI: `k-playbook todo add "<title>"
--summary "<kurz>" --text "<lang>"`; optionale Felder nur bei Bedarf.

**Abhaken, ändern, wieder öffnen.** `k_playbook_todo_update` mit `id`, optional `title`,
`summary`, `text`, `done`, `origin`; entsprechend `k-playbook todo update <id> --title
"<titel>" --summary "<kurz>" --text "<lang>"` / `--done` / `--reopen`. Vor inhaltlichem
Ändern über `ids` ganz lesen. Die Regel kurz/lang gilt auch beim Ändern: Zusammenfassung
und Text bei Bedarf gemeinsam ändern. Ein leerer Wert entfernt `summary` oder `text`;
`text` darf nicht ohne `summary` zurückbleiben. Nicht angegebene Felder bleiben.

**Löschen.** `k_playbook_todo_delete` bzw. `k-playbook todo delete <id>`.
Löschen ist der Fall für Fehleingaben, nicht für Erledigtes — was getan ist,
wird abgehakt und bleibt stehen.

**Stichwort statt Kennung.** Steht kein `<id>`, sondern ein Stichwort: erst die
Liste holen, dann die Treffer zeigen und bestätigen lassen, danach aufrufen.
Bei mehreren Treffern zur Auswahl stellen. Ohne Bestätigung wird nichts
geschrieben — die unscharfe Zuordnung ist Sache des Modells, aber nicht ohne
Rückfrage.

Folge-Command: keiner. Mit der Ausgabe des Aufrufs ist die Todo-Verwaltung
abgeschlossen.

## Fehlerfälle

- `k-playbook todo` meldet `unbekanntes Kommando` → die Installation ist älter
  als dieser Command. Melden, Update oder `/k-gui` nennen, und die Verwaltung
  **nicht** von Hand nachbauen. Derselbe Fall wie bei `k-playbook inventory`.
- Kein Projekt gefunden → `/k-gui` nennen, nichts anlegen.
- Unbekannte Kennung → melden und die Liste zeigen, damit der Nutzer wählen kann.

## Anti-Muster (nicht tun)

- **Die Dokumente unter `todos/` von Hand lesen oder schreiben.** Auch nicht
  „nur kurz nachsehen": es gäbe dann zwei Auslegungen des Formats, und die zweite
  ginge in keine Prüfung ein.
- **Eine `TODO.md` oder eine andere Datei für Todos anlegen.** Todos liegen
  allein in der Projekt-Collection; eine Datei daneben liest kein Werkzeug.
- **Erledigtes löschen.** Abhaken behält den Eintrag, Löschen wirft ihn weg.
- **Bei einem Stichwort ungefragt schreiben.** Erst Treffer zeigen, dann handeln.
