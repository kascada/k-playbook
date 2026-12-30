## Verweise

Ein Verweis ist ein Pfad mit Präfix. Lies `project:/` ab Projektwurzel direkt von der Platte;
`k-playbook:/` nur mit `k_playbook_doc_read` oder `k-playbook read`, nie von der Platte;
`keph:/` mit Kephalaion `read` in der Projekt-Collection. Sprich `<hub>:k-playbook` nie direkt
an. Melde unbekannte Verweise als Fehler, such sie nicht selbst. Ohne `kephalaion.ok: true`
melde `keph:` als nicht erreichbar; weiche nicht aus.

Ein `/` am Ende meint ein Verzeichnis. Nur `k-playbook:/instructions/always/` liefert
zusammengebauten Text; andere `k-playbook:`-Verweise brauchen einen Dateinamen.
`keph:`-Verzeichnisse listest du mit Kephalaion `list` (`recursive`, `frontmatter`) und liest die Dokumente einzeln.
Lies vor dem Öffnen von Verzeichnisverweisen „Verweise lesen“ in
`k-playbook:/instructions/on-demand/verweise-nachziehen.md`.

`keph:` nennt weder Hub noch Collection. Ein ganzer Pfadteil `~` steht für `kephalaion.user`
aus dem Briefing, nicht den Rechner-Account.

Keine Verweise auf oder unter `keph:/queue/` in bleibenden Texten, auch nicht in
Fortschrittszeilen oder Laufzusammenfassungen. Gib Benötigtes in eigenen Worten wieder;
nenne den Verweis nur in der Nutzerantwort. Der Ablageort neuer Einträge ist kein Verweis.
