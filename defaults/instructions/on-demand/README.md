# instructions/on-demand

Anweisungen für bestimmte Aufgaben. Sie werden nicht in jeder Sitzung geliefert, sondern nur,
wenn ein Verweis auf sie zeigt, etwa `k-playbook:/instructions/on-demand/<thema>.md`.

Für Sitzungen fasst `k-playbook.md` in diesem Verzeichnis den Mechanismus zusammen; ändert
sich hier etwas, ist sie nachzuziehen.

- Die Dateien sind nicht nummeriert. Der Dateiname ist der Name, über den sie erreichbar sind.
- Zuerst gilt die lokale Fassung, sonst die mitgelieferte. Die lokale Fassung liegt in der
  Collection des Projekts unter `keph:/k-playbook/instructions/on-demand/`, mit demselben
  Namen. Ein leerer lokaler Eintrag schaltet den mitgelieferten ab.
- Mit `instructions/always/` haben sie nichts zu tun: eigener Namensraum, keine Reihenfolge.
- Das Verzeichnis wird nicht zusammengebaut. Jede Datei liest du einzeln mit ihrem Namen;
  `k-playbook:/instructions/on-demand/` mit `/` am Ende ist ein Fehler, weil der Dateiname
  fehlt.
- Jede Datei trägt im Frontmatter `title` und `description`, damit sie in einer Übersicht
  ohne ihren Inhalt beschrieben werden kann.

In `always/` bleiben Pflichten, Verbote und Auslöser. Lege hier die jeweils benötigten
Verfahren, Formate und Erläuterungen ab; ein Satz in `always/` sagt, wann zu lesen ist.
Beispiele: `k-playbook:/instructions/on-demand/projektwissen.md` für die Doku-Suche und
`k-playbook:/instructions/on-demand/workbench.md` für Arbeit am Workbench-Thema.
