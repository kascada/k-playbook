# k-maintenance

Fasst die regelmäßige Wartung eines Projekts in einem Aufruf zusammen: zuerst der Wartungslauf
ohne KI (`k-playbook maintain`, über das MCP-Werkzeug `k_playbook_maintain`), dann alle
Befunde in `keph:/queue/findings/` einordnen, zuletzt die offenen Doku-Aufträge für den
Erzeuger `code` abarbeiten. Was das Programm ohne KI kann, macht `k-playbook maintain`; dieser
Command übernimmt nur die Schritte, die KI brauchen.

Die beiden KI-Schritte sind die Texte von `/k-befunde-einordnen` und `/k-docs-code`. Dieser
Command liest sie zur Laufzeit und befolgt sie; ihre Regeln gelten unverändert. Er legt nur
fest, mit welchem Argument sie laufen, dass das Briefing einmal geholt wird und wie ihre
Abschlüsse in seinen eigenen eingehen.

Produces:

- Was der Wartungslauf schreibt: heute nur die Doku-Sicherung `docs-backup`, wenn sie im
  Block `maintenance:` von `K-PLAYBOOK.yaml` eingeschaltet ist; kein Commit, den fordert
  dieser Command nicht an.
- Was `/k-befunde-einordnen` je Lauf schreibt: ein Protokoll in `keph:/queue/einordnung/` und
  je Befund sein Ziel (Handdoku, Todo, Nachtrag, Doku-Auftrag, Datei im Arbeitsbaum,
  `keph:/queue/unclear/`) oder seine Löschung.
- Was `/k-docs-code` schreibt: `keph:/docs/generated/code/` über `publish`, zerlegte und
  abgeschlossene Doku-Aufträge in `keph:/queue/docs/`.

Nichts sonst. Kein Commit, kein Push, keine Änderung an `k-playbook.md`, `AGENTS.md` oder
`CLAUDE.md`.

## Schritt 1 — Briefing, kein Argument

include: _shared/erster-schritt.md

Aus dem Briefing brauchst du `kephalaion` (`ok`, `address`, `message`, `user`), `project.dir`,
`now` und die Sitzung. Steht `kephalaion.ok` nicht auf `true`, endet der Command hier mit
`kephalaion.message`: Ohne Kephalaion gibt es weder Befunde noch Doku-Aufträge.

**Kein Argument.** `/k-maintenance` nimmt kein Argument. Ist `$ARGUMENTS` nicht leer, endet der
Command hier, vor dem Wartungslauf, mit dieser Meldung:

```text
/k-maintenance nimmt kein Argument: „<$ARGUMENTS>“ wird nicht ausgewertet, nichts ist gelaufen.
```

Du führst für den ganzen Command drei Teile mit je einem Ausgang: `WARTUNG`, `BEFUNDE` und
`CODE_DOKU`. Ein Teil, der vorzeitig endet, hält die übrigen nicht an; sein Grund kommt in
die Abschlussmeldung (Schritt 5).

## Schritt 2 — Wartungslauf

Rufe `k_playbook_maintain` mit `projectDir` = `project.dir` und sonst nichts: ohne `only`,
`dryRun` und `commit`. So läuft das Tagesprogramm aus `maintenance.daily`.

- **Antwort mit `ok: true`.** Melde je Eintrag aus `steps` eine Zeile
  `<step>: <status> — <reason>`, darunter die `notes`, dann das Gesamtergebnis: `Fehler`,
  wenn `failed` gesetzt ist, sonst `erfolgreich`, mit `selection`. Das Feld `log` gibst du nicht
  wieder; nur wenn ein Schritt `Fehler` meldet, nennst du dessen letzte Zeilen, soweit sie den
  Grund erklären.
- **Antwort mit `ok: false`.** Melde `error.code` und `error.message`. Nichts ist gelaufen.
- **Das Werkzeug `k_playbook_maintain` ist unbekannt.** Dann sind die Installation oder der
  laufende MCP-Server älter als dieser Command. Melde das und nenne `/k-upgrade` und einen
  Neustart des MCP-Servers (eine neue Sitzung). Einen Ausweg über die Shell gibt es nicht:
  Rufe `k-playbook maintain` nicht selbst auf.

Kein Ausgang dieses Schritts hält den Command an. Ein gescheiterter Schritt, eine
Fehlerantwort oder ein fehlendes Werkzeug ist der Ausgang von `WARTUNG` und steht in der
Abschlussmeldung noch einmal. Weiter mit Schritt 3.

## Schritt 3 — Befunde

Der Text von `/k-befunde-einordnen` arbeitet höchstens `LIMIT` Befunde je Lauf ab, ältester
zuerst. Was er in seinem Schritt 4 überspringt, bleibt vorn in der Queue und zählt im
nächsten Lauf wieder gegen die Obergrenze. Damit trotzdem alle Befunde drankommen, lässt
dieser Command den Text in mehreren Läufen laufen und hebt die Obergrenze um die
übersprungenen an.

Du führst über alle Läufe:

- `UEBERSPRUNGEN` — die Menge der vollen Namen, die ein Lauf in **seinem Schritt 4**
  übersprungen hat, mit ihrem Grund: jede Protokollzeile `- <voller Name> | übersprungen (…)`
  aus Schritt 4, etwa `Rückfrage`, `geändert`, `Fehler: <code>`, `Ausgang unklar`,
  `anderer Lauf`, `leer`, `jünger als 6 h`. Die Zeilen, die sein Schritt 3 für
  `check.skipped` der Vorprüfung schreibt, gehören **nicht** dazu: Diese Befunde stehen nicht
  in `check.findings` und zählen nicht gegen die Obergrenze.
- `LAEUFE`, `EINGEORDNET` (weggeräumte Befunde, über alle Läufe) und je Lauf den Verweis auf
  sein Protokoll und seinen Abschluss.

**Ein Lauf.** Lies `k-playbook:/commands/k-befunde-einordnen.md` mit `k_playbook_doc_read`
(`projectDir` = `project.dir`) — für jeden Lauf neu, nicht aus dem Gedächtnis — und befolge
ihn ganz, mit diesen Festlegungen:

- **Briefing.** Sein Schritt 1 nimmt das Briefing aus Schritt 1 dieses Commands; es wird
  nicht neu geholt.
- **`$ARGUMENTS`** ist im ersten Lauf leer, also gilt die Obergrenze 25. Jeder weitere Lauf
  bekommt `LIMIT` = 25 + die Zahl der Namen aus `UEBERSPRUNGEN`, die noch in
  `check.findings` stehen (aus der Prüfung nach dem vorigen Lauf, unten).
- **Abschluss.** Sein Schritt 6 geht nicht als eigene Antwort an den Nutzer, sondern in die
  Abschlussmeldung dieses Commands (Schritt 5): die Zahlen je Ziel und je Grund, die Zahl der
  offenen Befunde, der Verweis auf das Protokoll, geänderte Dateien, eingereihte
  Doku-Aufträge und die gesammelten Rückfragen. Kein Folge-Command.
- **„Melden und enden“.** Endet der Text vorzeitig — die Vorprüfung meldet nicht `ready`, der
  Hauptbranch bleibt unbekannt, der Fetch scheitert, die Installation ist zu alt,
  `foreign_change` am eigenen Protokoll —, endet nur dieser Teil, samt allen weiteren Läufen.
  Der Grund ist der Ausgang von `BEFUNDE`; weiter mit Schritt 4.
- Alle übrigen Regeln des Texts bleiben, wie sie dort stehen.

Vor dem Lauf merkst du dir die Namen aus `check.findings` seiner eigenen Vorprüfung (sein
Schritt 2) als `VORHER`.

**Nach jedem Lauf** rufst du `k_playbook_findings_check` mit `projectDir` = `project.dir`
erneut und merkst dir die Namen aus `check.findings` als `NACHHER`.

- **Weggeräumt** ist ein Befund, dessen Name in `VORHER` stand und in `NACHHER` nicht mehr.
  Ihre Zahl zählt zu `EINGEORDNET`.
- Nimm die Namen, die dieser Lauf in seinem Schritt 4 übersprungen hat, in
  `UEBERSPRUNGEN` auf. Ein Name, der schon darin steht, ist nicht neu.

**Schluss** ist, sobald eins davon zutrifft — sonst folgt der nächste Lauf:

- `NACHHER` ist leer.
- `NACHHER` enthält nur noch Namen aus `UEBERSPRUNGEN`.
- Die Prüfung nach dem Lauf meldet nicht `ready` (`check.problems` nennen).
- Der Lauf hat weder einen Befund weggeräumt noch einen neuen Namen in `UEBERSPRUNGEN`
  aufgenommen.

Ein übersprungener Befund wird in späteren Läufen erneut gelesen und steht erneut in deren
Protokollen; das ist so gewollt. Jeder Lauf schreibt sein eigenes Protokoll, wie der Text es
verlangt.

## Schritt 4 — Code-Doku

Lies `k-playbook:/commands/k-docs-code.md` mit `k_playbook_doc_read` und befolge ihn ganz,
mit diesen Festlegungen:

- **Briefing.** Sein Schritt 1 nimmt das vorliegende Briefing.
- **`$ARGUMENTS`** ist leer.
- **Abschluss.** Sein Schritt 7 geht in die Abschlussmeldung dieses Commands (Schritt 5),
  ohne den Folge-Command: weder `/k-docs-code` noch `/k-docs code` nennen.
- **„Melden und enden“.** Endet der Text vorzeitig — ohne offene Aufträge oder nur mit
  wartenden („Nichts zu tun“), mit einer zu alten Installation, mit `kephalaion_unavailable`
  oder weil der Nutzer im Preflight „nein“ sagt —, ist das der Ausgang von `CODE_DOKU`.
- Alle übrigen Regeln bleiben: Preflight mit Bestätigung, die Rückfragen an den Nutzer,
  Sub-Agenten, `publish` und das Schließen der Aufträge.

Doku-Aufträge, die das Einordnen in Schritt 3 angelegt hat, warten ihre Wartezeit ab (Regel
in `k-playbook:/instructions/on-demand/doku-auftraege.md`) und kommen in diesem Lauf nicht
dran. Danach — auch wenn der Text vorzeitig geendet hat, nur nicht bei
`kephalaion_unavailable` — rufst du `k_playbook_docs_orders` mit `erzeuger: code` noch einmal
und merkst dir `waiting` (Verweis, `pfade`, `remainingMinutes`) für die Abschlussmeldung.

## Schritt 5 — Abschlussmeldung

Je Teil ein bis zwei Zeilen, danach die gesammelten Einzelheiten:

```text
/k-maintenance — Abschluss
─────────────────────────────────────
Wartungslauf  <Gesamtergebnis> (<selection>) — <step>: <status>[; …] | Fehler: <code> | Werkzeug fehlt → /k-upgrade, MCP-Server neu starten
Befunde       <LAEUFE> Läufe, <EINGEORDNET> eingeordnet, <n> übersprungen, <n> verbleibend[ — beendet: <Grund>]
Code-Doku     <Zusammenfassung aus Schritt 7 von /k-docs-code | Grund, aus dem der Teil endete>
  wartend     <Auftrag> (<pfade>) — noch <remainingMinutes> min; kommt in einem späteren Lauf dran
```

- **Befunde.** `übersprungen` zählt jeden Namen aus `UEBERSPRUNGEN` einmal, gleich wie oft er
  übersprungen wurde; nenne je Name den letzten Grund. `verbleibend` ist die Zahl aus der
  letzten Prüfung (`check.total`). Dazu je Lauf der Verweis auf sein Protokoll, die Zahlen
  aus seinem Abschluss, die geänderten Dateien und eingereihten Doku-Aufträge und gesammelt
  die Rückfragen mit ihrer Frage.
- **Code-Doku.** Was der Abschluss von `/k-docs-code` nennt; ohne Lauf der Grund.
  Jeder wartende Auftrag für `code` steht mit Restzeit da; es gibt keinen Folge-Command.
- **Wartungslauf.** Ein Fehler hier steht noch einmal in dieser Meldung, auch wenn Befunde und
  Code-Doku durchgelaufen sind.
- Jeder Teil, der vorzeitig geendet hat, nennt seinen Grund.

## Fehlerfälle

- `kephalaion.ok` ist nicht `true` → kein Lauf, `kephalaion.message` nennen.
- `$ARGUMENTS` ist nicht leer → kein Lauf, die Meldung aus Schritt 1.
- `k_playbook_maintain` unbekannt → melden, `/k-upgrade` und Neustart des MCP-Servers nennen,
  mit Schritt 3 weiter; kein Ausweg über die Shell.
- `k_playbook_findings_check` oder ein Werkzeug von `/k-docs-code` unbekannt → wie im
  jeweiligen Text: Dieser Teil endet, der nächste läuft.

## Anti-Muster (nicht tun)

- **Die eingebundenen Texte aus dem Gedächtnis befolgen** oder ihre Regeln hier kürzen.
  Jeder Lauf liest seinen Text neu.
- **`k-playbook maintain` in der Shell aufrufen**, wenn das Werkzeug fehlt, oder `commit`
  setzen.
- **Bei einem Fehler des Wartungslaufs anhalten**, oder die Code-Doku auslassen, weil die
  Befunde vorzeitig geendet haben.
- **Einen wartenden Doku-Auftrag vorziehen.** Die Wartezeit gilt auch hier.
- **Läufe ohne Fortschritt wiederholen.** Ein Lauf, der weder wegräumt noch neu überspringt,
  ist der letzte.
