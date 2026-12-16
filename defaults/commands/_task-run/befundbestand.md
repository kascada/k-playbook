---
title: Offener Befundbestand
description: Fortschreibung und Ablage der offenen Befunde nach jedem gültigen Erst- und Nachreview; nur bestätigte Behebungen schließen Befunde.
---

# Offener Befundbestand

Dieses Modul verwendet der Hauptkontext in `review-starten.md` **nach** Vertragsprüfung und
Revisionsabgleich, vor jeder weiteren Behebung, Stopp-Abfrage oder Abschlussentscheidung.
Die einzelnen Review-Berichte sind Belege, nicht der offene Befundbestand.

1. **Erstreview:** Übernimm alle kritischen und wichtigen Befunde. Vergib je Befund eine
   stabile ID `B1`, `B2`, … in Rückgabereihenfolge. Hinweise bleiben separat.
2. **Nachreview:** Starte mit dem letzten gültigen Bestand. Streiche nur die ausdrücklich
   bestätigten IDs aus `Behoben:`. Schweigen, ein leerer Fix-Diff, die Rückgabe des Behebenden
   und „nicht prüfbar“ schließen nichts. Übernimm nachgewiesene neue kritische bzw. wichtige
   Regressionen mit neuen IDs; keine ID des laufenden Ausführungsabschnitts wiederverwenden.
   Ist die Meldung bloß ein weiterer Beleg für einen noch offenen Befund, behalte dessen ID
   und Einstufung (kein doppelter Eintrag). Unberührte Befunde bleiben unverändert. Hinweise
   aus dem jüngsten gültigen Review sind reine Anzeige und keine offenen Pflichten.
3. **Ungültig oder nicht durchführbar:** Bestand und Hinweise bleiben unverändert. Gibt es
   noch keinen gültigen Bestand, ist er unbekannt, nicht leer. Ein Stoppgrund bleibt bis zur
   erfolgreichen Prüfung des konkreten Auftrags oder zur ausdrücklichen Nutzerentscheidung
   zum Abschluss bestehen; auch ein gültiges Nachreview eines anderen Fixes hebt ihn nicht auf.

Hänge nach **jedem** gültigen Review den vollständigen neuen Bestand an, auch wenn er leer
ist. Der Hauptkontext zählt zuerst `^### Review: Offener Befundbestand$` und schreibt mit
`since_revision: REVISION` (einschließlich Replica-Nachlauf und `outcome_unknown` nach
`k-playbook:/instructions/on-demand/tasks.md`). Erst nach bestätigtem Schreiben ist der
neue Bestand maßgeblich; bei unklarem Ausgang keine weitere Runde. Zeilen aus der
Reviewer-Rückgabe einzeilig übernehmen, keine bloßen Auszüge des Bestands anhängen.

```text
### Review: Offener Befundbestand

Review: <n> kritisch, <n> wichtig, <n> Hinweis
Typ: <Erstreview | Nachreview>
Umfang: <Umfang des gültigen Reviews>
Basis: <Tree>
Nachstand: <Tree>
Kritisch:
  - B1 — <Ort> — <Befund>
Wichtig: keine
Hinweise: keine
```

Je Block ohne Zeilen `Kritisch: keine`, `Wichtig: keine` bzw. `Hinweise: keine`. Hinweise
haben keine ID. Zahlen und Zeilen müssen übereinstimmen. `befund-leser.md` liest beim
späteren Abschluss ausschließlich den letzten solchen Bestand dieses Ausführungsabschnitts
(für Alt-Läufe siehe dort). Verschieben, Übernehmen als Todo und Stopp-Abfrage behalten ihre
Schweregradregeln. Für die Nutzeranzeige und Todos werden die internen IDs weggelassen.
