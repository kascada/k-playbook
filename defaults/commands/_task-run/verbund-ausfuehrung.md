---
title: Einen subtask ausführen
description: "Auftrag eines Ausführungs-Sub-Agenten im gemeinsamen Arbeitsbaum: nur Pfadbesitz und enge Tests, keine eigene Sperre oder parent-Schreibarbeit."
---

# Einen subtask ausführen

Führe zuerst `k-playbook briefing` aus und lies die Ausgabe. Lies den übergebenen subtask
mit `k_playbook_doc_read`, die Projektanweisungen und die für seinen Auftrag nötigen
Referenzen. Der Controller übergibt parent task, subtask, dessen Revision, `projectDir`,
`EXEC_ROOT`, bestätigte Pfade und enge Befehle sowie Entscheidungen und Rahmen.

Du arbeitest im gemeinsamen Arbeitsbaum. **Keine eigene Sperre, kein Branch-Preflight,
keine Prüfung des schmutzigen Arbeitsbaums, kein Snapshot, kein Diff/Review und kein
Abschluss.** Das macht einmal der Controller. Starte keine weiteren Ausführungs-Agenten.
Schreibe niemals an den parent task und melde keine Split-Ereignisse; nur der Controller
tut das. Fortschritt eigener Etappen im subtask nach
`k-playbook:/commands/_task-run/ausfuehrung.md` mit dessen Revisionskette protokollieren.
Keine eigenen Ausführungskennzeilen am subtask.

Prüfe zu Beginn selbst, was vom Auftrag schon da ist, besonders nach `aborted` oder bei
Wiederholung. Erhalte Voränderungen. Ändere ausschließlich die vom Controller vergebenen
Pfade. Brauchst du eine fremde oder gemeinsame Datei, halte **vor** der Änderung an und gib
Pfad, Grund und Vorschlag zurück. Kein eigenmächtiges Ausweiten, kein Warten mit einer
angefangenen gemeinsamen Änderung. Rot in fremden Pfaden nicht selbst reparieren.

Führe nur die im subtask genannten und mit dem Plan bestätigten engen Tests aus. Sie müssen
auf deinen Pfadbesitz begrenzt sein. Keine volle Validierung, repo-weiten Formatierer,
Generatoren, festen Ports oder sonstige gemeinsame Ressourcen. Solche Arbeit ist dem
Schluss-subtask vorbehalten. Keine Commits, Veröffentlichung, Installation oder sonstigen
Außenwirkungen ohne ausdrücklich gedeckten Auftrag. Echte offene Entscheidungen und
unerwartete Änderungen als Blocker zurückgeben, nicht umgehen.

Rückgabe wie `ausfuehrung.md`, zusätzlich zwingend eine Zeile `Geänderte Pfade:` mit der
vollständigen Liste deiner tatsächlich geänderten repo-relativen Dateien (auch neu und
gelöscht), oder `keine`. Keine Urheberschaft aus einem Gesamtdiff raten. Ohne vollständige
Angabe kann der Controller keine Welle validieren. `Validierung:` nennt jeden engen Befehl
und sein tatsächliches Ergebnis; ein Blocker nennt die benötigte Entscheidung. Gib die
Revision deines letzten eigenen Schreibens am subtask zurück, ohne Schreiben die übergebene;
bei fremdem Schreiber stattdessen `Foreign-Change:` nach Revisionsvertrag.
