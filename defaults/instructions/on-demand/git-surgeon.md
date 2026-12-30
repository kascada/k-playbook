---
title: "git-surgeon"
description: "Einzelheiten zum Gebrauch von git-surgeon — was ohne Freigabe geht und was das ausdrückliche Wort des Nutzers braucht, die Sperre des Arbeitsbaums für Befehle mit Rebase, die Grenzen des Werkzeugs (Binärdateien, neue Dateien, leerer Index, Konflikt) und was bei einer fehlenden oder fremden Installation gilt; zu lesen, bevor du mit git-surgeon verwirfst oder Historie umschreibst und wenn ein Aufruf scheitert."
---

## git-surgeon

git-surgeon ist ein nicht-interaktiver Ersatz für `git add -p`: Es wählt einzelne Hunks oder
Zeilen aus dem Diff und staged, committet oder verwirft genau sie. k-playbook richtet es für den
Benutzer ein — das Binary `~/.local/bin/git-surgeon` in einer festen Version und den Skill
`git-surgeon` in der Benutzerkonfiguration des Assistenten. Die Bedienung steht im Skill; diese
Anweisung sagt, was k-playbook für den Gebrauch festlegt.

Die Regeln hier betreffen nur den Gebrauch von git-surgeon. Für dieselben Eingriffe mit git
(Änderungen verwerfen, Historie umschreiben) gilt, was sonst gilt; diese Anweisung legt dafür
nichts Neues fest.

### Wofür

Soll ein Commit nur einen Teil der Änderungen im Arbeitsbaum aufnehmen — Änderungen anderer
Sitzungen stehen daneben, oder die eigenen gehören zu mehreren Themen —, nimmst du git-surgeon
über den Skill `git-surgeon` statt `git add -A` oder `git add -p`. Die Regel sagt, womit du
committest, nicht ob: Ob und wann committet wird, bleibt, wie es sonst gilt. Fehlt git-surgeon, arbeitest du mit git weiter.

### Was ohne Freigabe geht und was nicht

- **Ohne eigene Freigabe für das Subkommando:** `hunks`, `show`, `stage`, `unstage`, `commit`.
- **Nur auf ausdrückliches Wort des Nutzers:** `discard`, `undo`, `undo-file`, `commit-to` und
  alles, was Historie umschreibt (`fold`, `amend`, `reword`, `squash`, `split`, `move`).
  Ausdrückliches Wort heißt: Der Nutzer verlangt im Gespräch genau diese Art von Eingriff —
  Änderungen verwerfen, Historie umschreiben, auf einen anderen Branch committen. Ein allgemeiner
  Auftrag wie „räum auf“ oder „bring das in Ordnung“ reicht nicht; dann fragst du oder wählst
  einen Weg ohne Verwerfen und Umschreiben, etwa einen weiteren Commit.
- **Auch mit diesem Wort nie auf Commits, die schon gepusht sind.**
- **Befehle mit Rebase nur, während deine Sitzung die Sperre des Arbeitsbaums hält** (nächster
  Abschnitt).
- **Nie:** `git-surgeon update` und `git-surgeon install-skill`. Version und Skill pflegt
  k-playbook (`k-playbook git-surgeon`, auch als Schritt von `k-playbook upgrade`).

### Die Sperre des Arbeitsbaums für Befehle mit Rebase

Die Befehle, die Historie umschreiben, laufen je nach Ziel-Commit über einen Rebase; der Skill
nennt es je Befehl. Bei schmutzigem Arbeitsbaum nimmt der Rebase die offenen Änderungen mit
Autostash kurz weg und legt sie danach zurück — auch die Änderungen anderer Sitzungen, die im
selben Arbeitsbaum arbeiten. Deshalb nimmst du vorher die Sperre, mit dem Werkzeug
`k_playbook_lock` (MCP-Server `k-playbook`, `projectDir` = Projektverzeichnis). Bist du nicht
sicher, ob ein Befehl einen Rebase fährt, behandle ihn wie einen mit Rebase.

1. `action: acquire` mit `purpose` (wozu, im Klartext) und `session` (die Kennung aus der Zeile
   `Sitzung:` des Briefings).
2. Bei `state: acquired` merkst du dir die Marke `token`, führst den Befehl aus und gibst gleich
   danach mit `action: release` und dieser Marke frei — auch wenn der Befehl scheiterte.
3. Meldet `acquire` `state: busy`, schreibst du nicht um. Du sagst dem Nutzer, wer die Sperre
   hält (`holder`), und wartest auf sein Wort.

Ein Sub-Agent eines `/k-task-run`-Laufs nimmt die Sperre nicht selbst: Der Lauf hält sie, und
nur sein Hauptkontext nimmt und prüft sie (`k-playbook:/commands/k-task-run.md`, „Sperre des
Arbeitsbaums“).

Die Sperre ist eine Absprache zwischen denen, die sie nehmen: Es gilt, was das Werkzeug sagt,
und nicht mehr. Sie hält keine Sitzung ab, die sie nicht nimmt, und sie schützt kein Repo
außerhalb des Projekts.

### Grenzen des Werkzeugs

- **Binärdateien** gehen nur über git. Eine geänderte Binärdatei erscheint in `hunks` als
  Text-Hunk, `commit` scheitert daran mit `git apply failed`, ohne etwas zu ändern.
- **Neue Dateien** erscheinen in `hunks` erst nach `git add -N <datei>`.
- **`commit` verlangt einen leeren Index.** Ist schon etwas gestaged, verweigert es, ohne etwas
  zu ändern. Räum den Index nicht still ab: Was dort liegt, kann einer anderen Sitzung gehören.
- **Nach einem Konflikt steht das Repo im Rebase.** Sag es dem Nutzer, bevor du weitermachst,
  und gib die Sperre erst frei, wenn der Rebase beendet oder abgebrochen ist.
- **Hunk-IDs gelten für den Diff, aus dem sie stammen.** Nach jeder Änderung am Diff — eigener
  Edit, `stage`, `commit`, Änderung einer anderen Sitzung — liest du `hunks` neu.

### Fehlt git-surgeon oder ist es fremd installiert

- **Fehlt es** (Befehl oder Skill nicht da), arbeitest du mit git weiter und nennst dem Nutzer
  `k-playbook git-surgeon` zum Einrichten. Du installierst es nicht selbst.
- **Fremde Installation.** Liegt `git-surgeon` an einem anderen Ort als `~/.local/bin` (etwa über
  Homebrew oder cargo), fasst k-playbook es nicht an: Es installiert nichts, ersetzt nichts und
  richtet den Skill nicht ein. `k-playbook git-surgeon` nennt dann den Pfad, die gefundene und
  die erwartete Version und die beiden Wege — dort selbst aktualisieren, oder die Installation
  entfernen, damit k-playbook übernimmt. Version und Skill können dort vom Erwarteten abweichen;
  die Regeln oben gelten unverändert. `k-playbook git-surgeon --check` zeigt den Stand, ohne
  etwas zu schreiben.
