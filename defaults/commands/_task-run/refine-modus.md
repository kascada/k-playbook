---
title: Modus refine
description: Modul für /k-task-run, vom Hauptkontext gelesen in Schritt 3 mit dem Wort refine oder bei ungeprüften Tasks mit rigor light — ungeprüfte Tasks vor dem Nehmen der Sperre durch die Gruppenprüfung von /k-task-refine schicken (ohne und mit Argument, ohne das Wort nur die leichten, im leichten Modus), die Ausgabe „Refine:“, Hinweise zur Reihenfolge und das erneute Lesen von Intent und Tools.
---

# Modus refine

Dieses Modul liest der Hauptkontext von `/k-task-run` in Schritt 3, wenn `REFINE = ja` ist
oder, mit `REFINE = nein`, mindestens ein ungeprüfter Task `MODUS = light` hat.

Mit `REFINE = ja` fragt Schritt 3 nicht, sondern lässt genau die ungeprüften Tasks nach
`k-playbook:/commands/_task-refine/gruppen.md` prüfen — vor dem Nehmen der Sperre, damit sie
während des Prüfens nicht gehalten wird. Der Hauptkontext liest dieses Modul, Aufrufer
`/k-task-run`; es sagt, was für `/k-task-run` gilt (in OpenCode Root-Session statt zweiter
Sub-Agenten-Ebene, sicherer Rückfall, Rückgaben, Weiterlaufen nur nach `Ergebnis: geprüft`).
Er moderiert nicht selbst; von Critic und Editor liest er keine direkten Ausgaben, sondern
nur die Rückgabe des Moderators.

- **Ohne Argument** (`/k-task-run refine`): die ungeprüften Tasks der Liste sind
  `REVIEW_TARGETS`, die geprüften `UEBRIGE_TASKS`; Gruppen und Überschneidungs-Critic wie dort.
  Keine Startübersicht, keine Schluss-Fertig-Meldung, kein Folge-Command des Refine-Commands.
- **Mit Argument** (`/k-task-run <ref-or-number> refine`): Ist das Ziel ungeprüft, prüft es
  ein Sub-Agent (in OpenCode die Root-Session) als Gruppe mit einem Task, ohne
  Überschneidungs-Critic und ohne Hinweise zur Reihenfolge. Ein schon geprüftes Ziel geht nicht in den Refine; die Rückfrage „schon
  geprüft“ kommt nicht vor.
- **Ohne das Wort, leichte Tasks** (`REFINE = nein`): Nur die ungeprüften Tasks mit
  `MODUS = light` sind `REVIEW_TARGETS`, alle übrigen Tasks der Liste `UEBRIGE_TASKS` — auch
  die ungeprüften vollen; sie kommen danach in die Rückfrage „Ohne Task-Refine“. Ohne
  Argument wie im Fall „Ohne Argument“ (Gruppen und Überschneidungs-Critic), mit Argument wie
  im Fall „Mit Argument“ (eine Gruppe mit einem Task). Gefragt wird nicht, ob refined wird; die
  Rückfrage zur Reihenfolge unten kann trotzdem kommen.
- **Modus der Gruppe** nach `gruppen.md`, „Modus der Gruppe“: `light` nur, wenn alle Tasks der
  Gruppe `MODUS = light` haben, sonst `voll`; er geht als `MODUS` in den Auftrag an den
  Moderator. Mit `REFINE = ja` laufen leichte Tasks so im leichten Modus, gemischte Gruppen
  voll.
- **Danach** in der Ausgabe kurz je Ziel `Refine: <TASK_FILE> — <Ergebnis>, Modus <voll|light>,
  Runden <n>, gefixt <n>, offen <n>`, ohne das Wort mit dem Zusatz `automatisch`, in OpenCode
  zusätzlich `Session <id>`, dieselben Zeilen später in Schritt 7. Hinweise zur Reihenfolge aus
  dem Überschneidungs-Critic werden angezeigt; die Reihenfolge bleibt die nach Nummer.
  Empfiehlt ein Hinweis eine andere Reihenfolge, ist das eine Rückfrage an den Nutzer
  (Fertig-Meldung vorher, `Rückfrage: Reihenfolge`): nach Nummer weiter oder abbrechen.
- Dann „Intent und Tools lesen“ (Schritt 2) erneut. Weiter mit der Rückfrage
  „Ohne Task-Refine“ im Command für zurückgefallene Tasks — jeder, dessen `Ergebnis` nicht
  `geprüft` ist (etwa `keine-subagenten`, `abgebrochen`, `foreign_change` oder eine abgelehnte
  Rückfrage) — und, ohne das Wort, für die ungeprüften vollen Tasks, alle in einer Rückfrage;
  sonst mit Schritt 4, ohne erneute Rückfrage.
