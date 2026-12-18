## Verweise

Ein Verweis ist ein Pfad mit Präfix. Das Präfix bestimmt Ort und Leseweg.

| Präfix | Wo der Inhalt liegt | So liest du ihn |
|---|---|---|
| `project:/<pfad>` | Datei im Projekt, Pfad ab Projektwurzel | direkt von der Platte |
| `k-playbook:/<pfad>` | von k-playbook geliefert | MCP `k_playbook_doc_read` mit dem Verweis als `ref`; ersatzweise `k-playbook read <verweis>` |
| `keph:/<pfad>` | Collection des Projekts in Kephalaion | Kephalaion `read` mit `collection` = `kephalaion.address` und `name` = Pfad ohne führenden `/` |
| `keph:/<pfad>/` | ein Verzeichnis in der Collection des Projekts | Kephalaion `list` mit `collection` = `kephalaion.address`, `path` = Pfad ohne führenden `/`, `recursive` und `frontmatter`; dann `read` je Dokument |

Die Felder `kephalaion.address`, `kephalaion.ok` und `kephalaion.user` stehen im Briefing,
im Klartext in der Zeile `kephalaion:` gleich nach `Sitzung:`.

Beispiele: `project:/README.md`, `k-playbook:/instructions/on-demand/<thema>.md`,
`k-playbook:/docs/handbook/<seite>.md` (Handbuch), `keph:/docs/manual/<thema>.md`, `keph:/docs/`.

- **`k-playbook:` liest du nur über k-playbook**, nie von der Platte: Eine lokale Fassung
  kann die mitgelieferte ersetzen oder abschalten.
- **Ein abschließender `/` meint ein Verzeichnis.** Nur `k-playbook:/instructions/always/`
  liefert alle Dateien als einen Text in festgelegter Reihenfolge. Sonst braucht ein
  `k-playbook:`-Verweis einen Dateinamen; ohne ihn meldet k-playbook einen Fehler.
  `keph:`-Verzeichnisse listest du mit Kephalaion `list` (`recursive`, `frontmatter`)
  und liest die Dokumente einzeln.
- **Unbekannte Verweise meldest du als Fehler.** Such die Datei nicht selbst.
- **`keph:` nennt weder Hub noch Collection.** Beide gelten projektweit und stehen im Block
  `kephalaion:` von `.k-playbook/K-PLAYBOOK.yaml`; Kephalaion wählt den Rechner-Account.
  Ist `kephalaion.ok` nicht `true`, melde, dass `keph:` nicht erreichbar ist, statt auszuweichen.
- **Die öffentliche Collection `<hub>:k-playbook` sprichst du nur über `k-playbook:` an.**
- **Ein ganzer Pfadteil `~` steht für `kephalaion.user`**, etwa in `keph:/user/~/tasks/`.
  `kephalaion.message` nennt dagegen den Account dieses Rechners, nicht die Person.
  Ausgegebene Verweise enthalten schon den echten Namen.
- **Keine Verweise auf `keph:/queue/` oder auf Verzeichnisse und Einträge darunter.**
  Die Queue wird geleert: Befunde gehen in die Wissensablage über,
  Doku-Aufträge werden abgearbeitet. Verweise laufen dann ins Leere.

  Das Verbot gilt für jeden bleibenden Text: Tasks, Workbench-Themen, Doku,
  Codekommentare, Commit- und PR-Texte, auch Fortschrittszeilen und
  Laufzusammenfassungen. Gib Benötigtes in eigenen Worten wieder.

  Dass ein Befund geschrieben oder ein Auftrag eingereiht wurde,
  darf ohne Verweis stehen. Den Verweis nennst du nur in der Antwort
  an den Nutzer.

  Die Ortsangabe für neue Einträge (etwa „Befunde in `keph:/queue/findings/`“)
  ist kein solcher Verweis.
