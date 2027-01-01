---
title: Ausführungskontext und Branch-Preflight
description: Modul für /k-task-run zur Ausführungswurzel und zum Preflight mit oder ohne ausdrücklichen Ausführungskontext — die Werte (Target repo, Base branch, Work branch, PR required, Dirty worktree policy) und der Rahmen für den Sub-Agenten.
---

# Ausführungskontext und Branch-Preflight

Dieses Modul liest der Hauptkontext von `/k-task-run` in 5a.1.

Ohne `## Ausführungskontext` gilt die Projektwurzel als `EXEC_ROOT`. Nur mit `DIFF_ENABLED=true`
prüfe `git rev-parse --is-inside-work-tree` (sonst anhalten und fragen) und `git status --short`.
Ist der Arbeitsbaum nicht sauber, halte an und zeige die Dateien. Delegiere nur, wenn der
Nutzer diese Dateien ausdrücklich als erwartet bestätigt. Ohne Git-Diff entfällt dieser
implizite Git-Preflight; ein ausdrücklich verlangter Ausführungskontext bleibt verbindlich.

Trägt der Task einen Abschnitt `## Ausführungskontext`, nimm daraus, soweit vorhanden:

- `Target repo:`
- `Base branch:`
- `Work branch:`
- `PR required:`
- `Dirty worktree policy:`

Behalte die Werte für den Erfolgspfad. Ist `PR required` wahr, muss der Command nach dem
lokalen Commit einen PR eröffnen oder genau den fehlenden Schritt nennen, der das verhindert.

`Target repo` wird relativ zu `project.repoRoot` aufgelöst, wenn es nicht absolut
ist. Steht es als Verweis `project:/<pfad>` da — so schreibt es `/k-remediation` —, gilt
`<project.dir>/<pfad>`; `project:/` allein ist die Projektwurzel. Ohne
`Target repo` ist die Projektwurzel die Ausführungswurzel (`EXEC_ROOT`).

Vor der Delegation der Branch-Preflight in der Ausführungswurzel:

1. Prüfe, dass sie existiert und ein Git-Repository ist (`git rev-parse --is-inside-work-tree`).
   Wenn nicht: anhalten und den Nutzer fragen.
2. Prüfe den Dirty-State mit `git status --short`.
3. Ist er nicht leer: anhalten und die Dateien zeigen. Weiter nur, wenn der Nutzer ausdrücklich
   bestätigt, dass diese Dateien für den Task erwartet sind; sonst nicht delegieren.
4. Ist `Work branch` gesetzt (vor einem Wechsel `check` der Sperre):
   - schon darauf: weiter;
   - existiert er lokal: `git switch <Work branch>`;
   - sonst, wenn `Base branch` gesetzt und nicht `<manual>` ist: auf `Base branch` wechseln und
     `git switch -c <Work branch>`;
   - sonst anhalten und fragen, welcher Base-Branch gelten soll.
5. Sind `Base branch` und `Work branch` gesetzt und `Base branch` ist nicht `<manual>`: prüfe
   mit `git merge-base --is-ancestor <Base branch> HEAD`, dass der Work-Branch darauf aufsetzt.
   Schlägt das fehl: anhalten und fragen.
6. Halte das Ergebnis fest und gib es dem Sub-Agenten mit. Ausführungswurzel und Branch sind
   für ihn verbindlicher Rahmen.

## Entscheidungsrahmen eines Verbunds

Ein parent task muss `## Ausführungskontext` genau einmal außerhalb von Codezäunen
enthalten. Sein Inhalt ist ein YAML-Objekt direkt unter der Überschrift, ohne Codezaun
und ohne Markdown-Aufzählungszeichen vor den Schlüsseln. Die bisherigen Schlüssel bleiben
möglich. Für den Verbund sind diese vier Schlüssel Pflicht:

```yaml
Full validation commands: ["go test ./...", "go vet ./..."]
Subtask commands:
  - "go test ./internal/project -run TestSplit"
Budget: "Je gescheitertem subtask eine Wiederholung, danach ein Ersatz; insgesamt höchstens min(ursprüngliche Anzahl, 5) neue subtasks. Sitzungsabbruch verbraucht kein Budget."
Dirty worktree policy: "Vorhandene Änderungen nur nach ausdrücklicher Bestätigung als erwartet übernehmen."
```

Befehle sind YAML-Listen nichtleerer Zeichenketten: wahlweise Inline-Listen oder eingerückte
Listen wie im Beispiel. `Full validation commands` darf nicht leer sein; `Subtask commands: []`
ist erlaubt. `Dirty worktree policy` ist nichtleerer Text (z. B. `confirmed`), `Budget`
entweder nichtleerer Text oder eine nichtnegative Ganzzahl (z. B. `Budget: 2`). Freitext
mit YAML-Sonderzeichen wird quotiert. Das Budget wird hier mitgeführt, noch nicht als Zähler ausgewertet. Doppelte Schlüssel sind Fehler.
Der Abschnitt endet an der nächsten Überschrift der Ebene 1 oder 2. Kein weiterer Fließtext
oder Unterabschnitt steht im YAML-Block.

`SplitFrame` liefert den unveränderten Abschnitt einschließlich Überschrift und aller
Leerzeilen bis zur Abschnittsgrenze sowie dessen SHA-256 als Hex-Zeichenkette. Jede Änderung,
auch an Leerzeichen oder Zeilenenden, ändert die Prüfsumme und braucht vor Ausführung eine
neue Bestätigung. Diese Helfer führen nichts aus und schreiben keine Bestätigungszeile.

Beide Befehlslisten werden gegen die deny-Muster aus `githubperms.go` geprüft, auch einzelne
Befehle in `&&`-, `||`-, Pipe-, Semikolon- und Zeilenumbruchketten. Der Prüfer unterstützt
nur einfache Befehle mit quotierten Argumenten und solche Ketten. Dynamische Shell-Auswertung,
Wrapper wie `env`, `bash -c` und `sudo`, Zuweisungen, Umleitungen und andere nicht prüfbare
Shell-Syntax werden abgewiesen. Für Git sind vor dem Unterbefehl nur `-C <pfad>`-Optionen
erlaubt. Das ist keine allgemeine Shell-Sicherheitsprüfung; die Listen ersetzen weder
Erlaubnisse noch die Prüfung durch den Controller.

Für `paths` gelten literale, relative Repo-Pfade (Dateien oder Verzeichnisse, optional mit
abschließendem `/`), keine Globs, absoluten Pfade, `project:`-Verweise, Rücksprünge oder
Backslashes. Verzeichnisse besitzen ihre Unterpfade mit; die Prüfung ist lexikalisch und
löst keine Symlinks auf. Zwei subtasks dürfen überlappende Pfade nur besitzen, wenn sie
über `after` direkt oder transitiv geordnet sind. Verschiedene Wellen allein reichen nicht.
Dateinamen sind `<NNN>-<kurzname>.md`, für subtasks `<NNN>-subtask-<kurzname>.md`, ohne
Verzeichnisanteil und mit mindestens drei Ziffern. Wellen werden nach Dateinamen sortiert.
Der Aufrufer von `ValidateSplitGraph` gleicht die Map vorher exakt mit der Elternliste ab.
