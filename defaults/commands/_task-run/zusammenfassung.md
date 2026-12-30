---
title: Abschließende Zusammenfassung
description: Modul für /k-task-run, vom Hauptkontext gelesen am Ende von Schritt 7 — das Format der Zusammenfassung (Ausgeführt, Erfolgreich, Abgeschlossen, Angehalten, Abgebrochen, Refine, Modus, Sperre, Intent, Todos, Doku) und wie die Zeilen „Review“, „Modus“, „Sperre“ und „Refine“ gefüllt werden.
---

# Abschließende Zusammenfassung

Dieses Modul liest der Hauptkontext von `/k-task-run` am Ende von Schritt 7, nach der
Fertig-Meldung `fertig` oder `abgebrochen`. Er hat die Ergebnisse aller Tasks, die gesammelten
Befunde und die Zeilen „Todos“ und „Doku“ aus Schritt 7. Die knappe Zusammenfassung:

```
Ausgeführt:    <n> Tasks
Erfolgreich:   <Verweise unter done/>
  <TASK_FILE>  Review: <n> kritisch, <n> wichtig, <n> Hinweis
    - kritisch: <datei:zeile oder Prüfbefehl> — <ein Satz>
    - <datei:zeile oder Prüfbefehl> — <ein Satz>
    - Hinweis: <datei:zeile oder Prüfbefehl> — <ein Satz>
Abgeschlossen: <Tasks, die der Nutzer in 5a, Option (a), abgeschlossen hat>
  <TASK_FILE>  Review: <n> kritisch, <n> wichtig, <n> Hinweis — letzter Lauf
    - kritisch: <datei:zeile oder Prüfbefehl> — <ein Satz>
    - Hinweis: <datei:zeile oder Prüfbefehl> — <ein Satz>
Angehalten:    <TASK_FILE> - <Grund>
Abgebrochen:   <TASK_FILE, falls vorhanden> - <Grund>
Übersprungen:  <TASK_FILEs, falls vorhanden>
Refine:        <je Ziel: TASK_FILE — Ergebnis, Modus, Runden, gefixt, offen> | – (kein ungeprüfter Task)
               | <je ungeprüftem Task: TASK_FILE — ohne Refine (norefine)>
Modus:         <je leichtem Task: TASK_FILE — Modus: light [, refined]> | – (kein leichter Task)
               [; <TASK_FILE> — rigor: <wert> unbekannt, voll]
Nachbessern:   <n> Runden, behoben <n>, offen <n> | – (keine Schleife)
Sperre:        sofort genommen | nach <dauer> Warten auf <holder> | übernommen von <holder>
               [; verloren — <reason>] [; Freigabe meldete lost]
Intent:        Ja / Teilweise / Nein / - (kein Intent) / - (alle Tasks light)
Todos:         angelegt <kennung> [, <kennung>] | keine übernommen | – (keine Befunde)
Doku:          eingereiht <verweis> [, <verweis>] | schon eingereiht <verweis> | kein Code geändert
               | keine erzeugte Doku | offen — <Grund>, /k-enforcement  [; Inventar: /k-doc-inventory]
```

Die Zeile „Review“ steht je erfolgreichem Task und gibt das letzte gültige Review wieder, wie
die letzte Spalte der Tabelle „Ausgänge des Reviews“ (5f) sie nennt; die Zahlen beziehen
sich auf den offenen Befundbestand. Ein nicht gültiges Nachreview mit seinem Grund wird
zusätzlich genannt, auch wenn ein gültiger Bestand vorliegt. Unter ihr stehen die für
diesen Task gesammelten Befundzeilen, kritische mit dem Vorsatz `kritisch:`, danach die Hinweiszeilen mit dem Vorsatz `Hinweis:`;
ohne gesammelte Zeilen keine. Fehlt der Block `Hinweise:` oder ist er formwidrig, oder stimmt
die Zahl in der Zeile nicht mit den Hinweiszeilen überein, steht hinter der Zeile „Review“ der
Zusatz „— Hinweise nicht übermittelt“.

Je Task unter „Abgeschlossen“ steht die Zeile `Review:` aus der Rückgabe des Befund-Lesers mit
dem Zusatz „— offener Bestand des letzten Laufs“, darunter die gesammelten Zeilen und Hinweise wie oben. Bei
`Review: kein Abschnitt` lautet sie `Review: kein Abschnitt im letzten Lauf`, bei einer
Rückgabe in anderer Form `Review: Befunde nicht gelesen`. Beim Alt-Abschluss ohne Rahmen
steht ausdrücklich dabei: „nur dokumentierter Review-/Diff-Stand, kein geprüfter Endstand“.

Die Zeile „Nachbessern“ steht je Task, für den die Schleife aus `nachbessern.md` lief, mit den
Zahlen, die der Hauptkontext dort gemerkt hat.

Die Zeile „Sperre“ nennt die Wartezeit aus „Sperre nehmen“, einen übernommenen Halter und
einen Verlust samt Grund; „Refine“ die Zeilen aus dem Refine in Schritt 3, auch für Tasks, die
auf die Rückfrage „Ohne Task-Refine“ zurückfielen. Lief der Aufruf mit `norefine`, nennt sie je
ungeprüftem Task eine Zeile `<TASK_FILE> — ohne Refine (norefine)`. War kein gesammelter Task
ungeprüft, steht `– (kein ungeprüfter Task)`.

Die Zeile „Modus“ nennt jeden Task mit `rigor: light` mit „Modus: light“ und, wenn das
leichte Refine in Schritt 3 für ihn lief, „refined“. Trug ein Task in `rigor` einen
unbekannten Wert, lief er voll; die Zeile nennt den Wert. Gibt es beides nicht, steht `–`.
Entfiel Schritt 6, weil alle ausgeführten Tasks leicht waren, heißt die Zeile „Intent“
`- (alle Tasks light)`.

Bei „Abgeschlossen“ steht ein offener PR-Schritt dabei, wenn der Task `PR required: true`
trägt. Ein nach `foreign_change` liegen gebliebener Task steht unter „Angehalten“ mit dem
Grund „fremder Schreiber“.
