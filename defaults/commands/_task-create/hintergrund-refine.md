---
title: Refine im Hintergrund nach Create
description: Prüft genau den neu angelegten Einzel-Task mit Lease und übergibt den Ausgang an Create.
---

# Refine im Hintergrund nach Create

Der Hauptkontext von `/k-task-create` hat den Auftrag aus der Entwurfsbestätigung oder aus
`LIGHT = ja`. Er übernimmt genau den neuen Task als `REVIEW_TARGETS`, liest
`k-playbook:/commands/_task-refine/lease.md` und nimmt die Lease **vor dem Start** des
Hintergrund-Sub-Agenten. Die übrigen offenen Tasks sind nicht Teil dieses Auftrags. Nach
dem Nehmen den neuen Stand gemäß Lease-Modul lesen, den Modus aus dem Kopf bestimmen und
bereits geprüfte Ziele nicht erneut prüfen. Ein inzwischen erledigtes Ziel beendet auch
Create ohne Übergabe an Run; keinen erledigten Task wieder öffnen.

Nach „Übergabe“ in `k-playbook:/commands/_task-refine/gruppen.md` das Review-Log zählen,
Revision und Zahl merken und einen Moderator für den einen Task delegieren; nicht den
Gruppenlauf oder einen Überschneidungs-Critic starten. In Claude Code `Agent` im Hintergrund
starten, in OpenCode `subagent` (kehrt direkt mit Kennung zurück). Der Auftrag folgt
`k-playbook:/commands/_task/sub-agenten.md` und nennt `projectDir`, `ref`, `REVISION`, `MODUS`
(`light` oder `voll`) und das Dialogmodul
`k-playbook:/commands/_task-refine/dialog.md` samt dessen Rückgabeformat. Der Moderator
nimmt keine eigene Lease und startet niemals Run. Der Hauptkontext bestätigt den Start,
sobald der Auftrag angenommen ist; eine Startbestätigung ist kein Abschluss.

Der Hauptkontext hält die Lease bis zur letzten Rückgabe und erledigt Rückfragen,
Fortsetzungen und `Foreign-Change:` nach „Auswerten“ in `gruppen.md`. Frage und Zwischenstand
nicht als Fehlschlag ohne offene Rückfragen behandeln. Nach einer Antwort vor der Fortsetzung
die Lease prüfen; bei Abbruch der Fortsetzung bleibt ein in Create angeforderter Lauf gestoppt.
Bei einem ungeklärten Schreibstand, fehlender Rückgabe oder unklarem Agentenstatus zuerst
Schreiber und Revisionskette klären (bei fehlender Revisionszeile wie in `tasks.md`,
„Sub-Agenten“); keine Ausführung, solange das nicht geklärt ist. Einen abschließend als
nicht gestartet oder beendet feststehenden Versuch nicht durch weiteres Hintergrund-Refine
ersetzen. Erst wenn kein Moderator mehr schreiben kann, die Lease nach dem Lease-Modul
freigeben, Ergebnis melden und gemäß Schritt 6 des Create-Commands fortfahren. Ohne sichere
Freigabe kein Run. Ein beendeter, erfolgloser Versuch ohne offene Rückfrage und mit geklärtem
Stand ist kein Prüfverzicht und keine Rückfallfrage in Create; Run prüft dann selbst.
