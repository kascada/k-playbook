---
title: Verbund gemeinsam prüfen
description: Gemeinsame Prüfung von parent task und subtasks mit Lease, Gesamtdeckung und gebündeltem Block 2; keine Ausführung vor geklärten Fragen.
---

# Verbund gemeinsam prüfen

Dieses Modul liest der Hauptkontext für ein Ziel mit `subtasks` im Frontmatter, auch beim
Hintergrund-Refine nach Split. Ein `subtask-of`-Ziel verweist stattdessen auf die gemeinsame
Prüfung seines parent task. Ohne beide Felder bleibt der gewöhnliche Refine-Weg unverändert.

1. `k_playbook_task_split` mit `mode: "check"`, `ref`, `dryRun: true` und `projectDir`
   abfragen; bei Widerspruch nichts starten. `k_playbook_split_status` für den parent task
   liefert die Mitglieder; die Zugehörigkeit nicht selbst rekonstruieren. Parent task und
   alle subtasks bilden gemeinsam `REVIEW_TARGETS`, Modus voll, nie light.
2. Die Lease nach `k-playbook:/commands/_task-refine/lease.md` für den ganzen Verbund nehmen.
   Auf einen Run warten, ohne eigene Arbeitsbaumsperre zu halten. Nach dem Warten Stand und
   Revisionen neu lesen. Die Lease bleibt bis nach allen Rückgaben, Rückfragen und
   Fortsetzungen gehalten; erst wenn kein delegierter Schreiber mehr arbeitet, freigeben.
   Bei verwaister Lease sicher nach Programmantwort übernehmen, nicht nach Kennzeilen.
3. Nach `k-playbook:/commands/_task-refine/gruppen.md` prüfen: Der Verbund ist eine
   zusammenhängende volle Gruppe, nicht je subtask eine Gruppe. Der Gruppen-Moderator erhält
   neben den Zielrevisionen diesen Prüfauftrag: Rahmen und bestätigte Befehle, unveränderten
   Intent des parent task, Abhängigkeiten, Pfadbesitz und Gesamtdeckung gemeinsam prüfen.
   Jede Welle muss die volle bestätigte Validierung ohne spätere Schlussarbeit bestehen
   können. Gemeinsame Dateien und Ressourcen bleiben beim Schluss-subtask mit allen anderen
   als Vorgängern. Wenn das nicht gelingt, einen anderen Zuschnitt oder eine andere
   Reihenfolge zur Bestätigung vorschlagen: keine Prüfung abschwächen, keine Schlussarbeit
   vorziehen und bis zur Entscheidung nichts ausführen. Nur Review-Logs nach dem letzten
   eigenen Split-Marker zählen. Höchstens zwei Agentenebenen: Hauptkontext → Moderator →
   Critic/Editor; der Moderator delegiert keine weiteren Moderatoren.
4. Sind mehrere Verbünde oder gewöhnliche Gruppen beteiligt, erst **alle** Rückgaben sammeln.
   Die sonst einzelnen Rückfragen aus `gruppen.md` werden hier als **Block 2** in genau einer
   Nachricht vorgelegt: je nummerierter Entscheidung Gruppe, Problem, Vorschlag und Folgen
   für Plan/Rahmen; eine Antwort mit Nummern genügt. `Foreign-Change:` hält die betroffene
   Schreibkette an und nennt Revision, Schreiber und Zeitpunkt; nicht still nachziehen.
   Ohne Rückfragen nur melden, was die Prüfung geändert hat. Keine zweite Bestätigung
   unveränderter Entwürfe. Fortsetzungen bekommen die jeweilige Antwort und Revisionskette.
5. Änderungen am Rahmen gelten erst nach erneuter ausdrücklicher Nutzerbestätigung. Refine
   bestätigt ihn nicht selbst. Run protokolliert die Bestätigung über `frame-confirmed`,
   bevor Befehle laufen. Nach erfolgreicher gemeinsamer Prüfung muss auch der parent task
   ein Review-Log nach seinem Split-Marker tragen; ein altes Einzel-Review genügt nicht.
6. Ohne ausdrücklich angehängtes `run` keine Ausführung. Mit `run` wartet der Hauptkontext
   auf alle Antworten, Fortsetzungen und das Ende der Lease und startet erst dann
   `/k-task-run <parent-ref>`. Bei fehlgeschlagener oder unvollständiger Verbundprüfung nicht
   den Einzel-Task-Rückfall „Ohne Task-Refine“ nehmen: anhalten und die offene Prüfung melden.
