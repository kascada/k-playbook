---
title: "Ein Thema in der Workbench führen"
description: "Ablage, Werkzeuge, Revisionsschutz und Format der Workbench; vor dem Anlegen oder Nachführen eines Themas lesen."
---

## Ein Thema in der Workbench führen

Die Workbench übergibt den Stand eines laufenden Vorhabens an die nächste Sitzung, damit diese
nicht von vorn anfangen muss. Themen dürfen nach Abschluss verschwinden; sie werden nicht
indiziert und nicht in die Wissensablage übernommen. Das Briefing nennt die aktiven Themen unter
`work.workbench`, zuletzt geänderte zuerst. Lies ein passendes Thema vor Arbeitsbeginn.

- Lege es mit `k_playbook_doc_create` (Sorte `workbench`) unter `keph:/user/~/workbench/` an;
  die Antwort nennt seinen Verweis. Lies es mit `k_playbook_doc_read`, schreibe mit Kephalaion
  `write`. Überschreibe das ganze Dokument mit `base_revision` aus dem letzten `read`, um
  parallele Bearbeitungen nicht zu überschreiben.
- Halte den aktuellen Stand fest, nicht die Geschichte. Schreibe `title` in doppelten Anführungszeichen
  (`"` im Wert als `\"`), damit auch `: ` und ` #` lesbar bleiben.
  Das Briefing zeigt den Titel. Der erste Absatz beschreibt den Stand in zwei Sätzen; danach
  frei und kurz: Stand, offene Punkte, nächster Schritt.
- Aktualisiere das Thema sofort, wenn sich offene Punkte ändern. Nenne in der Antwort das
  angelegte oder nachgeführte Thema. Schließe es nach Abschluss mit `k_playbook_doc_done`;
  sichere vorher Bleibendes als Befund oder Task.
