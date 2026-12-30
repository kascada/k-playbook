---
title: "Projektwissen suchen"
description: "Suchparameter, Treffervertiefung und Verzeichnisübersicht für die Projektdoku in Kephalaion; vor der Doku-Suche lesen."
---

## Projektwissen suchen

Die maßgebliche Doku ist `keph:/docs/`, im Briefing unter „Projektdoku“. Suche mit Kephalaion
`search`, `collection` = `kephalaion.address`, optional `path` wie `docs/manual`.
Schicke die Aufrufe parallel, je einen pro Formulierung. Lieber zwei, drei kurze Formulierungen
in einfachen Worten als eine lange Stichwortkette; keine Suchsyntax. Die Doku ist englisch;
Deutsch findet fast nichts. Als anderen Blickwinkel nimm etwa das Symptom statt der vermuteten
Ursache. Fehlt `search` in der Werkzeugliste, lade es über die Werkzeugsuche.

Jeder Treffer nennt Dokument (`name`), Titel und Abschnitt (`section.anchor`). Hat der Treffer
nicht den nötigen Text, vertiefe ihn mit Kephalaion `read`: `name` aus dem Treffer, `section`
gleich dem Anchor, ohne `section` das ganze Dokument. `also` nennt weitere Abschnitte.

Bei breiten Fragen („Was gibt es zu …?“) oder wenn auch ein zweiter Suchdurchgang mit anderen
Wörtern nichts findet, lies `keph:/docs/index.md`. Je Verzeichnis nennt die `index.md` Titel und
Beschreibung der Dokumente. Erzeugtes liegt unter `generated/` (etwa
`keph:/docs/generated/versions/inventory.md`), Handgeschriebenes unter `manual/`.
