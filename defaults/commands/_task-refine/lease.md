---
title: Refine-Lease
description: Vom Hauptkontext vor jedem Task-Refine gelesen — alle Ziele atomar reservieren, auf Run oder Refine warten, Ziele neu lesen, Halter prüfen und zuletzt freigeben.
---

# Refine-Lease

Jedes Task-Refine braucht diese Lease: eigenständiges Refine, das von einem Run gestartete
Refine und ein ausdrücklich beauftragtes Refine im Hintergrund. Das ist kein Auftrag,
Hintergrundarbeit oder einen Run von selbst zu starten. Instruction-Dateien auf der Platte
brauchen keine Lease.

## Nehmen und warten

Allein der **Hauptkontext**, der das Refine startet, ruft `k_playbook_refine_lease` mit
`projectDir: project.dir`, `action: "acquire"`, `targets` = alle Task-Verweise aus
`REVIEW_TARGETS`, `session` = Kennung aus `Sitzung:` und `purpose` = Anlass des Refine auf.
Das geschieht vor dem ersten Schreiben und vor dem Start irgendeiner Gruppe. Er hält noch
keine Arbeitsbaumsperre für diesen Lauf. Das Programm kanonisiert subtasks auf ihren parent
task und nimmt mehrere Ziele atomar als Satz; nicht selbst je Ziel Leases nehmen oder
Verbundzugehörigkeiten rekonstruieren.

- `state: acquired`: `token` als `REFINE_TOKEN` merken. Eine Übernahme unter `takenOver`
  nennt der Hauptkontext knapp; sicher verwaiste Halter übernimmt nur das Programm.
- `state: busy`: `reason` (`refine_running` oder `run_running`), `target` und `holder`
  nennen: „Refine läuft“ bzw. „Run läuft — warte auf Freigabe“. Dann `action: "wait"`
  mit denselben `targets`, `session` und `purpose`, je Aufruf ohne `seconds`, bis
  `acquired` oder der Nutzer abbricht. Kein zweites Refine starten, kein Schreiben und
  keine Teilmenge vorziehen. Ein unsicherer Halter ist nicht sicher verwaist: vor dem
  Warten einmal je `holder.number` fragen (Fertig-Meldung vorher), ob gewartet oder
  abgebrochen werden soll. Nie selbst Leases oder die Arbeitsbaumsperre entfernen.

Ohne MCP gilt derselbe Ablauf mit `k-playbook refine-lease <action> --dir <project.dir>
--json`, für jedes Ziel einem `--target <keph:-Verweis>`, dazu `--session`, `--purpose`
bzw. `--token`. `--seconds` begrenzt einen einzelnen Warteaufruf, nicht den gesamten
Wartevorgang. Ein Shell-Halter ist nicht sicher als verwaist erkennbar.

## Ziele neu lesen

Unmittelbar nach dem Nehmen, **auch ohne Warten**, Zielauflösung und Verbundabgleich erneut
über das Programm ausführen; Review-Log, Split-Marker, Erledigt-Status und Frontmatter neu
lesen. Erst dieser Stand liefert die Revisionen für Gruppen und Schreiben. Bis hier wurde
nichts selbst geschrieben: Änderungen durch den vorherigen Halter sind erwarteter neuer
Stand, kein Anlass, mit alten Revisionen fortzufahren. Nach dem eigenen ersten Schreiben
gilt unverändert die Revisionskette samt `foreign_change`. Hat der aufrufende Run bereits
wieder geöffnet, ist seine übergebene `REVISION` eine solche eigene Schreibkette: nach dem
Lease-Nehmen abgleichen, nicht still ersetzen, und mit ihr an den Moderator übergeben.
Dessen eigene Schreibrevisionen führt der aufrufende Run aus der Rückgabe weiter.

Inzwischen erledigte oder geprüfte Ziele ohne Rückfrage überspringen und das melden.
Eine ausdrücklich bestätigte erneute Prüfung (`nochmal` eingeschlossen) oder Prüfung eines
bereits erledigten Tasks gilt nur für den vor dem Nehmen gesehenen Stand: Ein inzwischen
neu hinzugekommenes gültiges Review-Log oder ein inzwischen erfolgter Abschluss wird nicht
noch einmal bearbeitet. Noch ungeprüfte Ziele bleiben im Satz reserviert; Modus und Gruppen
werden erst aus dem neuen Stand bestimmt. Keine weiteren Ziele automatisch hinzunehmen.
Sind alle Ziele entfallen, Lease freigeben und ohne Gruppen oder Schreibzugriffe enden.

## Halten, prüfen und freigeben

Der Hauptkontext hält `REFINE_TOKEN` bis alle Gruppen, Rückfragen, Fortsetzungen und der
Überschneidungs-Critic zurück sind; auch ein Rückfall auf Prüfung im Hauptkontext bleibt
unter derselben Lease. Gruppen nehmen und lösen keine eigene Lease. Vor jeder Delegation,
nach jeder Nutzerantwort und vor eigenen Schreibzugriffen prüft der Hauptkontext
`action: "check"` mit `token: REFINE_TOKEN`; nur `state: held` erlaubt das Fortsetzen.

Bei `lost`, unbekanntem Token oder unklarer Werkzeugantwort keine neuen Schreiber starten
und nichts weiter schreiben. Laufende Gruppen anhalten lassen und ihre Rückkehr abwarten;
der Verlust unterbricht sie nicht automatisch. Fertig-Meldung und Rückfrage an den Nutzer,
kein stilles Nehmen einer neuen Lease. `status` darf den Halter klären, ersetzt aber kein Token.

Zuletzt `action: "release"` mit `token: REFINE_TOKEN`, vor der Schlussmeldung und bevor ein
Run seine Arbeitsbaumsperre nimmt. Das gilt auch bei Abbruch, fehlenden Sub-Agenten,
`foreign_change`, abgelehnter Fortsetzung und Fehlern; niemals freigeben, solange noch eine
Gruppe schreiben kann. Ein verlorenes Token gibt keine fremde Lease frei; einen gemeldeten
Verlust oder eine fehlgeschlagene Freigabe im Abschluss nennen.
