---
title: Stopp-Abfrage nach dem Review
description: Stoppgründe und getrennte Optionen für Behebung, reine Review-Wiederholung, Fortsetzen und Anhalten.
---

# Stopp-Abfrage nach dem Review

Dieses Modul liest der Hauptkontext in 5f, Schritt 5. Die Fertig-Meldung
(`Rückfrage: <Grund>`, mit Zahlen des offenen Bestands) ist schon gesendet. Nenne in **einer**
Abfrage alle zutreffenden Gründe:

- Kritische offene Befunde: Anzahl und Zeilen aus dem offenen Bestand, auch wenn das letzte
  Nachreview ungültig war. Lief 4a, nenne Runden, bestätigte Behebungen und offene Befunde.
- Ungültiges Erstreview oder Nachreview: Typ und konkrete Ursache (`Abbruch:` oder verletzte
  Vertragsbedingung). Fehlendes Rezept gesondert nennen; Wiederholung hilft dort nicht.
- Fehlende oder uneindeutige Fix-Vergleichsbasis: konkreten Grund und ob überhaupt eine
  Behebung gestartet wurde. Der Stopp gilt auch ohne kritische offene Befunde.
- `REVIEW_SCOPE = nur seit Fortsetzung`: „Review nur seit Fortsetzung — ein Fehler aus dem
  früheren Versuch bleibt ungeprüft“.

```
Wie weiter?
  (a) beheben lassen      - offene kritische Befunde beheben, nur den Fix nachprüfen
  (r) Review wiederholen  - keine Behebung; gleicher Review-Typ und gleicher Prüfumfang
  (b) trotzdem weiter    - Task gilt als erledigt, offene Befunde bleiben dokumentiert
  (c) anhalten           - Task bleibt liegen, keine weiteren Tasks
```

Zeige (a) nur mit kritischen offenen Befunden, wirksamem Rezept und `REVIEW_SCOPE` ungleich
`nur seit Fortsetzung`. Zeige (r) nur für ein ungültiges Review, dessen unveränderte Eingaben
verfügbar sind, und nicht, wenn der einzige Grund der verkürzte Umfang ist. Sind beide
Aktionen verfügbar, zeige beide getrennt. Lässt sich ein Fix-Auftrag nicht rekonstruieren,
nenn den Grund; (r) bleibt dafür gesperrt.

- **(a):** Nach Sperrprüfung genau eine neue Runde nach
  `k-playbook:/commands/_task-run/fix-runde.md` mit den offenen kritischen Befunden; nie
  zurück in 4a. Verbleibt ein Stoppgrund, frage erneut. Bei einer blockierten Behebung
  frage wie in 5d; „erneut“ startet eine neue Behebung über dasselbe Modul mit frischer
  Vor-Fix-Basis, nie zurück nach 5a. Ohne neuen Versuch bzw. bei `teilweise` gilt (c) mit
  dem konkreten Grund. Die Vorlage aus 5e kommt dabei nicht vor.
- **(r):** Wiederhole nur den betroffenen Auftrag über `review-starten.md`. Beim Nachreview
  gelten die unveränderlichen Eingaben und Prüfungen aus `fix-runde.md`, beim Erstreview
  dieselben Trees, Umfang, Rezept und Validierung wie beim ersten Versuch. Kein Behebender,
  kein 4a und kein Wechsel des Review-Typs. Ist die Eingabe nicht mehr eindeutig, bleibt
  der Stopp bestehen. Nach der Wiederholung die Stoppgründe neu auswerten.
- **(b):** Weiter mit 5f, Schritt 6. Fehlt der Gesamtdiff, bei verfügbarem Task-Snapshot einen
  Sub-Agenten nur mit Teil 1 von `DIFF_REVIEW_MODULE` gegen den Task-Snapshot starten.
  Ein dokumentierter Fix-Diff ersetzt den Gesamtdiff nicht. Kein weiteres Vollreview.
- **(c):** Mit `k_playbook_doc_append` und `since_revision: REVISION` anhängen, mit allen
  zutreffenden Gründen (vorher zählen nach Revisionskette):

  ```text
  **Status nach Review:** angehalten — <Grund>
  ```

  Der Task bleibt liegen; kein PR und keine weiteren Tasks. Der nächste Lauf folgt 5a.
