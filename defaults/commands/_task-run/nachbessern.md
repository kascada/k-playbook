---
title: Eindeutige Review-Befunde nachbessern
description: Automatische Schleife aus Behebung und begrenztem Nachreview in 5f — höchstens drei Runden, Kreis-Erkennung und Stoppgründe.
---

# Eindeutige Review-Befunde nachbessern

Dieses Modul liest der Hauptkontext in 5f, Schritt 4a, nur nach einem gültigen Erstreview
mit mindestens einem kritischen oder wichtigen Befund im offenen Bestand, bei `MODUS`
ungleich `light` und `REVIEW_SCOPE` ungleich `nur seit Fortsetzung`.

Es gibt höchstens **drei Runden**.

1. Wähle die offenen kritischen und wichtigen Befunde, die noch nicht aus der Schleife
   ausgeschieden sind. Führe für sie eine Runde nach
   `k-playbook:/commands/_task-run/fix-runde.md` aus. Dort stehen `check` der Sperre vor und
   nach der Behebung sowie der Auftrag an den Behebenden (`ausfuehrung.md`). Der Reviewer
   prüft nur den Fix, nicht den ganzen Task.
2. Nach gültigem Nachreview gilt der aktualisierte offene Befundbestand. Ist ein Befund
   ausdrücklich nicht behoben worden oder nach dem Versuch weiter offen, scheidet er aus der
   **automatischen Schleife** aus, bleibt aber im Bestand. Stimmt eine bestätigte Regression
   in Datei (ohne Zeilennummer) und Kernaussage mit einem schon versuchten Befund überein,
   scheidet sie ebenfalls aus der Schleife aus; im Zweifel gilt „gleich“.
3. Beginne nur dann eine weitere Runde, wenn ein prüfbarer Fix gültig nachgeprüft wurde, die
   Behebung nicht technisch gescheitert ist, noch nicht ausgeschiedene kritische oder wichtige
   Befunde offen sind und die Rundengrenze nicht erreicht ist.

Fehlende oder uneindeutige Fix-Vergleichsbasis und ungültiges Nachreview beenden die Schleife
und führen auch ohne kritische Befunde zur Stopp-Abfrage. Technisches Scheitern der Behebung
(`teilweise`, `blockiert`) beendet die automatische Schleife; ohne eigenen Review-Stoppgrund
entscheidet danach der verbleibende kritische Bestand über die Stopp-Abfrage. Sperrverlust und
`foreign_change` führen unabhängig vom Bestand zur vorgesehenen Rückfrage. Hinweise lösen
weder Nachbessern noch Stopp oder Todos aus.

Merke für Schritt 7 Zahl der Runden, der bestätigt behobenen und der offenen Befunde. Die
Schleife läuft nur einmal je Task. Nach „(a) beheben lassen“ oder einer Review-Wiederholung
kehrt der Lauf nicht hierher zurück.
