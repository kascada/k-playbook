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

Beispiele:

- `project:/README.md`
- `k-playbook:/instructions/on-demand/<thema>.md`
- `k-playbook:/docs/handbook/<seite>.md` (das Handbuch von k-playbook)
- `keph:/docs/manual/<thema>.md`
- `keph:/docs/` (ein Verzeichnis)

Regeln:

- **`k-playbook:` liest du nur über k-playbook**, nie selbst von der Platte. k-playbook
  entscheidet, ob eine lokale Fassung die mitgelieferte ersetzt oder abschaltet. Wer selbst nachsieht, kann die falsche Fassung
  erwischen.
- **Ein Verweis, der auf `/` endet, meint ein Verzeichnis.** Zusammengebaut wird nur
  `k-playbook:/instructions/always/`: Du bekommst alle Dateien darin als einen Text, in der
  festgelegten Reihenfolge. Jedes andere `k-playbook:`-Verzeichnis, etwa `on-demand/`, liest
  du einzeln mit Dateinamen (`k-playbook:/instructions/on-demand/<thema>.md`); mit `/` am
  Ende fehlt der Dateiname, und k-playbook meldet einen Fehler. Ein `keph:`-Verzeichnis wie
  `keph:/docs/` listest du dagegen mit Kephalaion `list` (`recursive`, `frontmatter`) und
  liest die Dokumente darin einzeln.
- **Ein Verweis, den k-playbook nicht kennt, ist ein Fehler.** Melde ihn und such die Datei
  nicht auf eigene Faust.
- **Ein `keph:`-Verweis nennt weder Hub noch Collection.** Beide stehen im Block `kephalaion:`
  von `.k-playbook/K-PLAYBOOK.yaml` und gelten für alle Nutzer des Projekts; den Account dieses
  Rechners wählt Kephalaion. Steht `kephalaion.ok` nicht auf `true`, sind `keph:`-Verweise
  nicht erreichbar. Sag das, statt auszuweichen.
- **Die öffentliche Collection `<hub>:k-playbook` sprichst du nicht direkt an.** Ihr Inhalt
  ist das Mitgelieferte und kommt über `k-playbook:`.
- **`~` als Pfadteil steht für dich**, genauer für deinen Kephalaion-User. In
  `keph:/user/~/tasks/` ersetzt du `~` durch `kephalaion.user`, nicht durch den Namen des
  Kontos, den die Meldung `kephalaion.message` nennt: Das Konto gilt nur für diesen Rechner, der
  User ist die Person.
  Nur ein ganzer Pfadteil `~` ist der Platzhalter. Verweise, die k-playbook selbst ausgibt,
  enthalten schon den echten Namen.
- **Keine Verweise auf Einträge unter `keph:/queue/`.** Die Queue wird geleert: Befunde gehen
  in die Wissensablage über, Doku-Aufträge werden abgearbeitet. Verweise laufen dann ins Leere.
  Das Verbot gilt für jeden bleibenden Text: Tasks, Workbench-Themen, Doku, Codekommentare,
  Commit- und PR-Texte, auch Fortschrittszeilen und Laufzusammenfassungen. Gib Benötigtes in
  eigenen Worten wieder. Dass ein Befund geschrieben oder ein Auftrag eingereiht wurde, darf
  ohne Verweis stehen. Den Verweis nennst du nur in der Antwort an den Nutzer. Die Ortsangabe
  für neue Einträge (etwa „Befunde in `keph:/queue/findings/`“) ist kein solcher Verweis.
