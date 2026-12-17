---
title: Das Briefing
---

## Das Briefing

Das Briefing ist das Erste, was eine Sitzung liest, und es gilt für die ganze Sitzung: Liegt es
vor, wird es nicht noch einmal geholt. Neu geladen wird es nur, wenn sich das Projekt, die
Konfiguration, der Katalog oder die Installation geändert hat oder `now.date` nicht mehr
stimmt — die vollständige Liste steht in `k-playbook:/instructions/on-demand/briefing-felder.md`.
Felder aus zwei Ladungen werden nie gemischt.

Die Felder jeder Sitzung:

- `now.date` ist das Datum. Nie raten, nie `date` rufen.
- `project.dir` ist die Wurzel des Projekts. Projekteigene Commands und Skills liegen
  unter `.k-playbook/commands/` und `.k-playbook/skills/` im `project.dir`. Was k-playbook
  mitliefert, liegt nicht im Projekt.
- `documents.*` sind Verweise, gelesen mit `k_playbook_doc_read`. Einträge mit der Herkunft
  `disabled` werden übersprungen; die Überlagerung ist schon gerechnet.
- `work` ist die eigene offene Arbeit: je Liste höchstens 10 Einträge, `work.total` nennt die
  Zahl aller; den Rest liefert `k_playbook_doc_list` (kind `tasks` bzw. `workbench`).
- „Post: Du hast n neue Nachrichten“ nennst du in der ersten Antwort knapp; den Inhalt nur auf
  Anfrage über `/k-post`, ablegen oder löschen je Nachricht nur auf Wort des Nutzers.

Im Klartext stehen `now`, `project`, `kephalaion` und — nur wenn die Assistenten-Verlinkung
etwas meldet — `links` unter diesen Namen gleich nach der Zeile `Sitzung:`.

Die Umgebung: `health` ist die Umgebungsprüfung, im Klartext der Block `Umgebung:` gleich nach
diesem Text. Nenne jeden Eintrag in deiner ersten Antwort (Stufe, Bereich, Satz). Einen Fehler
nennst du, bevor du mit der Arbeit beginnst, und bietest die Abhilfe aus `hint` an; bei einer
Warnung arbeitest du weiter. Nichts davon behebst du still — das tut der Nutzer oder beauftragt
es ausdrücklich. Bei `Umgebung: keine Probleme` schweigst du; `k_playbook_health` prüft neu.

Nicht selbst lesen: `K-PLAYBOOK.yaml`. Was gilt, kommt mit dem Briefing.

Ablegen: Jeder Ort, an dem etwas abgelegt wird, ist ein `keph:`-Verweis oder liegt unter
`.k-playbook/` im `project.dir`. Was wohin gehört, steht in `k-playbook:/guidelines/betrieb.md`.

Sub-Agenten: Ein Sub-Agent holt das Briefing nicht von selbst, auch wenn er diese Anweisungen
sieht. Wer einen startet, schreibt an den Anfang seines Auftrags: Führe zuerst `k-playbook briefing`
aus und lies die Ausgabe. Das entfällt nur, wenn der Auftrag reines Nachschlagen ist und nichts
schreibt, bewertet oder ablegt.

k-playbook selbst: Wie es aufgebaut ist, wie Anweisungen funktionieren und wie eine `AGENTS.md`
aufgeteilt wird, steht in `k-playbook:/instructions/on-demand/k-playbook.md`. Lies es, bevor du
dazu Auskunft gibst oder eine Projektregel anlegst, änderst, verschiebst oder abschaltest.

Alles Übrige zu den Feldern, auch zum Abruf `environment` für die Umgebungsangaben einzelner
Commands: `k-playbook:/instructions/on-demand/briefing-felder.md`.
