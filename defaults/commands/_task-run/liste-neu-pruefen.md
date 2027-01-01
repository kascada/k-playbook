---
title: Liste neu prüfen
description: Modul für /k-task-run, vom Hauptkontext gelesen direkt nach dem Nehmen der Sperre — die Task-Liste aus Schritt 2 gegen inzwischen geänderten Stand prüfen (erledigte oder inzwischen ausgeführte Tasks fallen heraus, Revisionsabgleich, leere Liste beendet den Lauf).
---

# Liste neu prüfen

Dieses Modul liest der Hauptkontext von `/k-task-run` in Schritt 5, direkt nach dem Nehmen der
Sperre (auch nach dem Warten). Er hat die Liste aus Schritt 2 mit `SCHON_AUSGEFUEHRT` je Task
und `LOCK_TOKEN`.

**Vorgemerktes Wiederöffnen zuerst.** Für `WIEDER_OEFFNEN = ja` liest der Hauptkontext
Ort, Revision, Kennzeilen, Verbundabgleich und Prüfstatus unter der gehaltenen Sperre neu.
Ist das Ziel nicht mehr unter `done/`, entfällt die Vormerkung; der Task wird nach den
normalen Regeln unten neu bewertet, nicht blind wieder geöffnet. Liegt es noch unter `done/`,
ist das allein kein Grund zum Entfernen aus der Liste. Weicht die Revision von
`WIEDER_OEFFNEN_REVISION` ab, neuen Stand nennen und die Zustimmung zum Wiederöffnen erneut
einholen; nach der Antwort `check` und neu lesen, vor Zustimmung nichts schreiben.
Dann `k-playbook:/commands/_task-run/wieder-oeffnen.md` lesen und ausführen. Die Vormerkung
löschen und `SCHON_AUSGEFUEHRT` anhand der neuen Wiederöffnungszeile neu bestimmen. Das gilt
auch mit `norefine`. Erst danach den Refine-Bedarf unten bewerten.

Nach dem Nehmen, auch nach dem Warten, prüft der Hauptkontext die
Liste aus Schritt 2 neu. Heraus fällt nur, was sich seit Schritt 2 geändert hat (ausgenommen
das soeben bestätigt wieder geöffnete Ziel): ein Task, der
inzwischen unter `done/` liegt oder nicht mehr gefunden wird (ein `not_found` direkt nach dem
Wieder-Öffnen ist Replica-Nachlauf, kein Grund), und ein Task mit `SCHON_AUSGEFUEHRT = nein`,
an dem die Kennzeile „ausgeführt“ jetzt trifft (Suche und Regel aus 5a). Ein solcher Task fällt
ohne Rückfrage heraus und wird in der Ausgabe genannt; alles andere bleibt und läuft durch 5a,
auch ein schon vor Schritt 2 ausgeführter, nicht abgeschlossener Task. Hält der Hauptkontext
für einen Task schon eine eigene `REVISION` (nach dem Wieder-Öffnen), vergleicht er sie mit der
Revision dieser Prüfung; weicht sie nach dem Replica-Nachlauf ab, gilt `foreign_change`
(Schritt 1), kein stilles Neuholen. Für die übrigen Tasks setzt 5a `REVISION`.

Außerdem je verbliebenem Ziel den Verbundabgleich und den aktuellen Prüfstatus aus Schritt 3
(Review-Log nach letztem Split-Marker) samt Frontmatter neu lesen, gerade nach
`reason: refine_running`. Die Revisionen eines fremden Refine vor dem eigenen ersten
Schreiben sind neuer Ausgangsstand; nie eine vor dem Warten gelesene Task-Fassung ausführen.
Eine bereits begonnene eigene Schreibkette bleibt dagegen geschützt: dort gilt weiterhin
`foreign_change`, nicht still eine neue Revision übernehmen.

**Refine-Bedarf statt Schleife.** Eine Nutzerfreigabe `OHNE_REFINE_REVISION` aus
`ohne-refine.md` gilt nur je betroffenem Task und genau für dessen dort bestätigte Revision.
Stimmt sie mit dem neu gelesenen Stand überein, bleibt der fehlende Review-Log erlaubt:
nicht erneut Refine starten oder dieselbe Rückfrage stellen. Bei anderer Revision die
Freigabe verwerfen und den Bedarf neu bewerten; `REFINE` selbst bleibt unverändert.
Braucht ein verbliebener Task mit `REFINE = ja` jetzt noch Refine (kein gültiger Review-Log
und keine passende Freigabe), Sperre freigeben und `LOCK_TOKEN` löschen, zu Schritt 3
zurückgehen und danach mit denselben verbliebenen Zielen neu nehmen;
niemals Refine unter der Run-Sperre starten. Das gilt auch nach dem Wiederöffnen. Die eigene Revisionskette beim
Refine an den Moderator übergeben und aus seiner Rückgabe fortführen, nicht wegen des
eigenen Refine als fremde Änderung behandeln. Freigegebene Tasks nicht erneut mitprüfen.
Mit `norefine` bleibt es ohne Refine, nicht ohne Warten und Neulesen.

Hat sich die Liste geändert, folgt „Intent und Tools lesen“ (Schritt 2) erneut. Ist sie leer,
gibt er die Sperre frei, meldet das und endet mit der Fertig-Meldung `fertig` — Schritt 6 und 7
entfallen.
