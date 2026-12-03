# k-instructions

Zeigt und pflegt deine eigenen Anweisungen in diesem Projekt: Regeln, die nur für dich gelten,
neben denen, die k-playbook mitliefert, und denen des Projekts. Ohne Argument listet er sie;
mit einem Text legt er eine neue eigene Regel an, mit `edit <name>` oder `delete <name>`
ändert oder löscht er eine. Er erklärt dabei, wofür `always/` und `on-demand/` da sind, und
schreibt erst nach Bestätigung.

Produces:

- `keph:/user/<user>/instructions/always/<NNNN>-<name>.md` — ein eigener Teil der immer
  geltenden Anweisungen, nur nach Bestätigung.
- `keph:/user/<user>/instructions/on-demand/<thema>.md` — eine eigene Anweisung auf Abruf,
  nur nach Bestätigung; bei einem neuen Thema dazu ihr Auslöse-Satz in einem eigenen
  `always/`-Teil.
- Die geänderte oder gelöschte eigene Datei bei `edit` und `delete`.

Nichts sonst: keine Projektregel, keine Datei eines anderen Users, nichts auf der Platte.

## Schritt 1 — Briefing und Ort

include: _shared/erster-schritt.md

Steht `kephalaion.ok` nicht auf `true`, endet der Command hier mit `kephalaion.message`:
Eigene Anweisungen liegen in der Collection des Projekts, ohne Kephalaion gibt es sie nicht,
und es gibt keinen Rückfall auf die Platte.

`<user>` ist `kephalaion.user` aus dem Briefing, nicht der Name des Kontos dieses Rechners.
Die eigenen Anweisungen liegen in der Collection `kephalaion.address` unter
`user/<user>/instructions/always/` und `user/<user>/instructions/on-demand/`. Gelesen und
geschrieben wird dort mit Kephalaion `list`, `read`, `create`, `write` und `delete`; der
Pfad beginnt immer mit `user/<user>/instructions/`. **Unter einem anderen User schreibt
dieser Command nie**, auch nicht auf Bitte.

Wie die Ebenen zusammengehen, steht in `k-playbook:/instructions/on-demand/k-playbook.md`,
Abschnitt „Wie Anweisungen funktionieren“; lies ihn mit `k_playbook_doc_read`, bevor du etwas
vorschlägst.

## Schritt 2 — Argument deuten

| Eingabe | Aktion |
|---|---|
| kein Argument | eigene Anweisungen zeigen (Schritt 3) |
| `edit <name>` | eine eigene Datei ändern (Schritt 6) |
| `delete <name>` | eine eigene Datei löschen (Schritt 7) |
| sonst ein Text | neue eigene Regel (Schritte 4 und 5) |

`<name>` ist `always/<datei>`, `on-demand/<datei>` oder nur `<datei>`. Passt der bloße
Dateiname auf beide Verzeichnisse, zeige beide und lass wählen.

## Schritt 3 — Zeigen

Liste `user/<user>/instructions/` mit Kephalaion `list` (`recursive`, `frontmatter`). Gibt es
nichts, sag in einem Satz, dass du noch keine eigenen Anweisungen hast, und wie du eine
anlegst (`/k-instructions <Regel in eigenen Worten>`).

Sonst lies je Datei, wie sie wirkt: `k_playbook_doc_read` mit dem Verweis
`k-playbook:/instructions/<verzeichnis>/<datei>` — für `always/` mit dem Verzeichnis
`k-playbook:/instructions/always/`, dessen Teile alle Teile samt Herkunft nennen. Die Herkunft
deiner Datei steht in `parts` mit deinem `keph:`-Ort als `location`:

- `user` — die Datei steht für sich.
- `user+` — sie ergänzt eine gleichnamige Anweisung darunter; der Teil davor in `parts` ist
  diese Anweisung, mit ihrer Herkunft (`dist` mitgeliefert, `local` oder `override`
  projekteigen).

Je Datei eine Zeile: Verzeichnis, Dateiname, Herkunft, Titel und bei `user+`, was sie ergänzt,
etwa `on-demand/release.md · user+ — ergänzt die mitgelieferte k-playbook:/instructions/on-demand/release.md`.
Was unter `problems` steht — eine leere oder nicht lesbare eigene Datei, ein `always/`-Teil
ohne Ziffer vorn —, nennst du darunter mit dem Hinweis, wie es zu beheben ist.

## Schritt 4 — Erklären und Ort vorschlagen

Bevor du etwas entwirfst, erkläre in wenigen Sätzen:

- **Drei Ebenen.** Was k-playbook mitliefert, gilt in jedem Projekt; die Projektregeln unter
  `keph:/k-playbook/instructions/` gelten für alle im Projekt und können Mitgeliefertes
  ersetzen oder abschalten; deine eigenen Anweisungen gelten nur für dich in diesem Projekt
  und ergänzen nur — sie ersetzen nichts und schalten nichts ab.
- **Lesbar für alle.** Deine eigenen Anweisungen gelten nur für dich, liegen aber in der
  Collection des Projekts und sind für alle mit Leserecht darauf lesbar. Schreib nichts
  Vertrauliches hinein.
- **Was dem Team nützt,** gehört als Projektregel nach `keph:/k-playbook/instructions/`; dafür
  gilt `k-playbook:/instructions/on-demand/k-playbook.md`, nicht dieser Command.

Dann schlage einen Ort vor und begründe ihn:

- **`always/`** kommt in jedes Briefing und kostet in jeder Sitzung Platz. Richtig für eine
  kurze Regel, die immer gilt. Der Dateiname beginnt mit einer Ziffer; Konvention sind Nummern
  ab 2000, damit deine Teile hinter denen des Projekts (ab 1000) stehen, etwa
  `2000-<name>.md`. Ist die Regel länger als ein paar Zeilen, rate zu `on-demand/`.
- **`on-demand/`** wird nur gelesen, wenn ein Verweis darauf zeigt. Richtig für alles, was nur
  bei einer bestimmten Arbeit gilt. Die Datei trägt im Frontmatter `title` und `description`
  in doppelten Anführungszeichen (Muster: `k-playbook:/instructions/on-demand/muster.md`).
  Ohne einen Satz in einem eigenen `always/`-Teil, der sagt, wann sie zu lesen ist, liest sie
  keine Sitzung; diesen Auslöse-Satz legst du mit an (Schritt 5).

Lass den Nutzer wählen, bevor du weitermachst.

## Schritt 5 — Prüfen, entwerfen, schreiben

**Prüfen.** Lies, was schon gilt: den Text von `k-playbook:/instructions/always/` aus dem
Briefing, die Liste „Auf Abruf“ und die Anweisungen darunter, die das Thema berühren, je mit
`k_playbook_doc_read`. Nenne Überschneidungen und Widersprüche zu deiner Regel, mit Verweis.
Widerspricht sie einer Regel darunter, sag das deutlich: Beide gelten dann, deine ersetzt die
andere nicht.

**Gleicher Name.** Gibt es unter `k-playbook:/instructions/<verzeichnis>/` schon eine Datei mit
dem vorgeschlagenen Namen, frage, ob eine Ergänzung dieser Anweisung gemeint ist — dann behält
deine Datei den Namen und steht hinter ihr (`user+`) — oder eine eigene Datei mit neuem Namen.
Eine Kopie zum Überschreiben bietest du nicht an: Die Nutzer-Ebene ersetzt nichts.

**Entwurf.** Zeige den Entwurf vollständig, mit Pfad:

- `always/`: `user/<user>/instructions/always/<NNNN>-<name>.md` — Text ohne Frontmatter oder
  mit `title`, kurz, im Ton der übrigen Anweisungen.
- `on-demand/`: `user/<user>/instructions/on-demand/<thema>.md` mit Frontmatter `title` und
  `description` (worum es geht und wann sie zu lesen ist), dazu bei einem neuen Thema der
  Auslöse-Satz in `user/<user>/instructions/always/2999-eigene-auf-abruf.md`, etwa
  ``Lies `k-playbook:/instructions/on-demand/<thema>.md`, bevor du <Anlass>.`` Gibt es die
  Datei schon, kommt die Zeile dazu; sonst legst du sie mit einer Überschrift
  `## Eigene Anweisungen auf Abruf` an. Bei einer Ergänzung (`user+`) gibt es den Auslöse-Satz
  schon — die Anweisung darunter hat ihn —, du legst keinen an.

Dateinamen nur aus Kleinbuchstaben, Ziffern, `.`, `_` und `-`, mit `.md` am Ende. Eine Datei,
die nur Überschriften trägt oder leer ist, schreibst du nie: Sie schaltet nichts ab, sondern
wird übergangen und als Problem gemeldet.

Frage: „Passt das so, oder soll ich etwas anpassen?“ Erst nach der Bestätigung schreiben: eine
neue Datei mit Kephalaion `create`, eine bestehende (die Datei mit den Auslöse-Sätzen) mit
`read` und danach `write` mit `base_revision` aus diesem `read`.

**Prüfen, dass sie wirkt.** Lies danach `k-playbook:/instructions/<verzeichnis>/<datei>` bzw.
`k-playbook:/instructions/always/` mit `k_playbook_doc_read` (ersatzweise `k-playbook read
<verweis>`) und zeige, dass deine Datei in `parts` mit Herkunft `user` oder `user+` und ihrem
Ort steht und `problems` nichts zu ihr meldet. Sag dazu: Das Briefing dieser Sitzung zeigt die
Änderung noch nicht; es zeigt sie in einer neuen Sitzung oder nach dem Neuladen des Briefings.

## Schritt 6 — Ändern

Lies die Datei mit Kephalaion `read` unter `user/<user>/instructions/<name>`. Gibt es sie
nicht, nenne die eigenen Dateien (Schritt 3) und lass wählen. Entwirf die Änderung, prüfe sie
wie in Schritt 5 auf Überschneidungen, zeige sie und schreibe erst nach Bestätigung mit
`write` und `base_revision` aus dem `read`. Danach wie in Schritt 5 prüfen, dass sie wirkt.

## Schritt 7 — Löschen

Lies die Datei mit Kephalaion `read`, zeige Pfad und Titel und frage, ob sie gelöscht werden
soll. Erst nach Bestätigung Kephalaion `delete`.

Ist es eine Anweisung auf Abruf mit eigenem Auslöse-Satz, nimm den Satz im selben Zug aus
`user/<user>/instructions/always/2999-eigene-auf-abruf.md` heraus (`read`, dann `write` mit
`base_revision`). Bliebe die Datei danach ohne Satz, lösche sie ganz, statt sie leer stehen zu
lassen. Leeren statt Löschen ist kein Ausweg: Eine leere eigene Datei schaltet nichts ab, sie
wird als Problem gemeldet.

## Fehlerfälle

- `stale_revision` beim `write`: Die Datei hat sich seit dem Lesen geändert, nichts wurde
  geschrieben. Neu lesen, die Änderung neu zeigen, erst nach Bestätigung erneut schreiben.
- `name_taken` beim `create`: Die Datei gibt es schon. Lesen und fragen, ob sie geändert
  werden soll (Schritt 6).
- `outcome_unknown`: nicht blind wiederholen; mit `read` nachsehen, ob die Datei angekommen
  ist, und nur dann erneut schreiben, wenn sicher nichts angekommen ist.
- `kephalaion_unavailable`: wie in Schritt 1 — Meldung mit `kephalaion.message`, nichts auf die
  Platte.
- `k_playbook_doc_read` zeigt deine Datei nicht unter `parts`: Die Installation ist älter als
  die Nutzer-Ebene. Melden und `/k-upgrade` nennen; die Datei bleibt liegen und wirkt nach dem
  Upgrade.

Folge-Command: keiner.

## Anti-Muster (nicht tun)

- **Unter einem fremden User schreiben** oder eine fremde eigene Anweisung ändern.
- **Eine Projektregel als eigene Anweisung anlegen**, wenn sie dem Team nützt — oder
  umgekehrt eine persönliche Vorliebe als Projektregel.
- **Eine Kopie einer Anweisung zum Überschreiben anlegen.** Die Nutzer-Ebene ergänzt nur.
- **Eine leere Datei schreiben, um etwas abzuschalten.** Das wirkt nicht und erzeugt ein
  Problem im Briefing.
- **Eine Anweisung auf Abruf ohne Auslöse-Satz anlegen.** Keine Sitzung liest sie dann.
- **Vertrauliches hineinschreiben.** Alle mit Leserecht auf die Collection können es lesen.
- **Ohne Bestätigung schreiben.**
