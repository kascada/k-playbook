# k-session-contact

Bereite die eigene Session als Kooperationspartner vor. Optionales Argument, je Client: in
OpenCode Thema oder Aufgabenrahmen, in Claude Code der Wunschname der Sitzung (unter „Name“).
Kein Argument ist nötig; dann beschreibe den aktuellen Kontext knapp.

## Erster Schritt

Liegt das Briefing dieser Sitzung vor, verwende es; sonst rufe `k-playbook briefing` auf und
lies die Ausgabe. Lies `k-playbook:/instructions/on-demand/session-kommunikation.md`.

## Plattform prüfen

Stelle fest, in welchem Client du läufst. In OpenCode V2 gilt der Abschnitt „OpenCode“, in
Claude Code der Abschnitt „Claude Code“; den jeweils anderen nicht ausführen und keine Karte
des anderen Clients erzeugen. In einem anderen Client melde kurz, dass das Verfahren dort
nicht definiert ist; keine Kontaktkarte erzeugen.

## Kontaktvereinbarung

Halte für diese Session fest: Sie nimmt im vereinbarten Rahmen konkrete Session-Aufträge
entgegen und beantwortet sie nach der On-demand-Anweisung. Werkzeuge, Playwright-Tests und
Änderungen sind entsprechend dem einzelnen Auftrag und bestehenden Berechtigungen erlaubt;
kein pauschales Verbot. Die Vorbereitung selbst startet keine Tests, ändert keine Dateien,
öffnet keinen Browser, nimmt keine frühere Arbeit wieder auf und sendet keine Nachricht an
andere Sessions. Keine Berechtigungen ändern und keine zusätzlichen Dienste starten.

Die Vereinbarung bleibt Gesprächskontext, keine dauerhafte Registrierung. Sie garantiert weder
freie Kapazität noch Empfang nach Verlust des Kontexts. Konflikte mit laufender Arbeit werden
bei Auftragseingang geklärt; der Nutzer kann den Rahmen jederzeit ändern oder aufheben.

## OpenCode

### Eigene Session bestimmen

Nutze eine verlässlich im Laufzeitkontext angebotene eigene OpenCode-Session-ID oder eine
geeignete Selbst-Auskunft eines angebotenen Werkzeugs. Die Kennung `session` aus dem
k-playbook-Briefing ist **keine** OpenCode-Session-ID. IDs von Subagenten sind nicht die eigene
ID. Keine Kennung erfinden, keine allein nach Titel, Arbeitsverzeichnis oder jüngstem
Zeitstempel ausgewählte Session als die eigene ausgeben.

Falls die eigene ID nicht zuverlässig zugänglich ist, frage den Nutzer nach der ID dieser
Session aus der Oberfläche oder einer bestätigten Zuordnung. Eine Kontaktkarte mit
`Session: unbekannt` darf als unvollständig ausgegeben werden, aber nicht als einsatzbereit.
Keine fremden Gesprächsinhalte zur Identifikation durchsuchen. Prüfe eine bestätigte ID mit
einem passenden OpenCode-Werkzeug oder `opencode api get /api/session/SESSION_ID` und gleiche
die verfügbaren Angaben ab. Bei Fehler oder Widerspruch keine Bereitschaft behaupten.

### Kontaktkarte ausgeben

Gib einen kopierbaren Textblock aus:

```text
OpenCode-Session-Kontakt
Session: <bestätigte eigene ses_… oder unbekannt>
Erreichbarkeit: über denselben OpenCode-Server wie diese Session
Projekt/Arbeitsverzeichnis: <bekannter Pfad>
Thema/Aufgabenrahmen: <Argument oder knapper aktueller Kontext>
Fähigkeiten: <tatsächlich angebotene relevante Werkzeuge>
Aktuelle Arbeit: <knapper Stand und mögliche Überschneidungen>
Auftragsmodus: Konkreter Umfang je Auftrag; Werkzeuge und Änderungen nach Auftrag und Berechtigungen.
Antwortweg: Anfragende Session holt die Antwort mit Auftrag-ID ab; keine automatische Rücknachricht.
Status: <Kontakt vorbereitet oder unvollständig: eigene ID nicht bestätigt>
```

Keine Authentifizierungsdaten oder unnötigen Gesprächsinhalte aufnehmen. Ein vorhandenes
Playwright-Werkzeug belegt noch keine offene Anwendung oder Anmeldung: Solche Angaben nur
nennen, wenn sie aus dieser Session tatsächlich bekannt sind, sonst als ungeprüft kennzeichnen.
Die Serverzuordnung nicht aus einem Verzeichnisnamen ableiten; eine Karte ist zwischen
getrennten Host-/DevContainer-Instanzen nicht automatisch verwendbar.

Beende mit einem kurzen Hinweis: Die andere Session erhält die Karte und einen konkreten
Auftrag, etwa „Lass diese Session den Anmeldeablauf per Playwright prüfen“. Kein Probeversand
und keine Endlosschleife. Die Kontaktkarte ist eine Vereinbarung, keine technische Freigabe.

## Claude Code

Eine andere Claude-Sitzung erreicht diese über `SendMessage`. Die Karte nennt dafür nur, was
Claude Code tatsächlich nutzen kann, gemessen an der eigenen Sitzung, nichts geraten. Kein
OpenCode-Stoff: keine `ses_…`-ID, kein `opencode api`, kein Abholen der Antwort.

### Eigene Claude-Sitzung bestimmen

1. **Umgebung und Sitzungsdatei.** Lies beides in einem Shell-Aufruf; gib dabei keine
   anderen Umgebungsvariablen aus, vor allem kein `CLAUDE_CODE_MESSAGING_TOKEN`, und lies
   keine `*.key`-Datei:

   ```bash
   printf 'CLAUDE_CODE_SESSION_ID=%s\nCLAUDE_CODE_MESSAGING_SOCKET=%s\n' \
     "$CLAUDE_CODE_SESSION_ID" "$CLAUDE_CODE_MESSAGING_SOCKET"
   pid=$$
   while [ "${pid:-1}" -gt 1 ]; do
     f="$HOME/.claude/sessions/$pid.json"
     if [ -f "$f" ]; then echo "datei=$f"; cat "$f"; echo; break; fi
     pid=$(ps -o ppid= -p "$pid" | tr -d ' ')
   done
   ```

   Die Sitzungsdatei ist die erste `~/.claude/sessions/<pid>.json` auf dem Weg vom
   Shell-Prozess zu seinen Vorfahren. Daraus gelten `sessionId`, `cwd`,
   `messagingSocketPath`, `name` und `nameSource`. Wähle nie eine Datei nach Name,
   Arbeitsverzeichnis oder jüngstem Zeitstempel: Dateien beendeter Sitzungen bleiben dort
   liegen. Läuft der Command in einem Sub-Agenten, führt der Weg zur Sitzung des
   Hauptkontexts; sie ist die erreichbare.
2. **Name und Kurzkennung.** Rufe `ListAgents` auf (bei verzögerten Werkzeugen erst über die
   Werkzeugsuche laden). Der Kopf „This session is \<Name\> [\<Kurzkennung\>]“ nennt beides.
   Die Kurzkennung ist kein Teil der `sessionId`. Steht `ListAgents` nicht zur Verfügung,
   nimm `name` aus der Sitzungsdatei und schreibe die Kurzkennung als unbekannt.
3. **Abgleich.** Die Karte ist vorbereitet, wenn `CLAUDE_CODE_SESSION_ID` gleich `sessionId`
   der Datei ist, `CLAUDE_CODE_MESSAGING_SOCKET` gleich `messagingSocketPath` und der Socket
   existiert (`test -S <pfad>`). Fehlen die Umgebungsvariablen, genügen Sitzungsdatei aus dem
   Prozessbaum und vorhandener Socket. Weichen ID oder Socket ab, fehlt die Datei oder der
   Socket: keine Bereitschaft behaupten, `Status: unvollständig: <Grund>`. Ein anderer Name in
   `ListAgents` als in der Datei ist kein Grund dafür; Namen ändern sich, es gilt der aus
   `ListAgents`.

### Name

Das Argument ist der Wunschname dieser Sitzung. Setze ihn nie selbst: `/rename` ist ein
eingebautes Kommando, das nur der Nutzer eintippt, und die Sitzungsdatei pflegt Claude Code
selbst; nicht hineinschreiben.

- Weicht der Wunschname vom aktuellen Namen ab, nennt die Karte den aktuellen Namen und den
  Wunschnamen als ausstehend, und die Ausgabe endet mit dem Hinweis: „Tippe
  `/rename <Wunschname>` ein; danach zeigt `/k-session-contact` den neuen Namen.“
- Stimmt er überein, kein Hinweis.
- Ohne Argument und bei `nameSource` `derived` oder `auto`: ein kurzer Hinweis, dass ein
  sprechender Name mit `/rename <name>` anderen Sitzungen hilft, diese zu erkennen.

Thema und Aufgabenrahmen kommen in Claude Code aus dem aktuellen Kontext.

### Kontaktkarte für Claude

Gib einen kopierbaren Textblock aus:

```text
Claude-Session-Kontakt
Name: <Name aus ListAgents> [<Kurzkennung>] (Erkennungshilfe; gewünscht: <Wunschname>, ausstehend — nur falls abweichend)
Adresse: uds:<messagingSocketPath>
Session-ID: <sessionId>
Projekt/Arbeitsverzeichnis: <cwd>
Thema/Aufgabenrahmen: <knapper aktueller Kontext>
Aktuelle Arbeit: <knapper Stand und mögliche Überschneidungen>
Gültigkeit: gilt für die laufende Sitzung; nach einem Neustart oder --resume neue Karte holen.
Auftragsmodus: Konkreter Umfang je Auftrag; Werkzeuge und Änderungen nach Auftrag und Berechtigungen.
Antwortweg: Antwort per SendMessage an die anfragende Sitzung; Auftrag-ID wiederholen.
Status: <Kontakt vorbereitet oder unvollständig: Grund>
```

Regeln für die Karte:

- **Adressiert wird nur über `uds:`.** Der Socket heißt nach der Prozessnummer der Sitzung
  und ändert sich beim Umbenennen nicht; nach einem Neustart oder `--resume` läuft die Sitzung
  in einem neuen Prozess, die Adresse gilt dann nicht mehr.
- **„Name:“ ist eine Erkennungshilfe.** Ob eine andere Sitzung in `ListAgents` denselben
  Namen und dieselbe Kurzkennung sieht, ist nicht gemessen; Namen wechseln (`derived` →
  `auto` → `user`).
- **„Session-ID“ dient dem Wiederfinden.** Gilt die Adresse nicht mehr, sucht die andere
  Sitzung in `~/.claude/sessions/*.json` die Datei mit dieser `sessionId` und einem
  vorhandenen Socket und nimmt deren `messagingSocketPath`.
- Keine Authentifizierungsdaten (kein Messaging-Token, keine `*.key`-Datei) und keine
  unnötigen Gesprächsinhalte.

Beende mit einem kurzen Hinweis: Die andere Sitzung erhält die Karte und einen konkreten
Auftrag im Format aus der On-demand-Anweisung und sendet ihn mit `SendMessage` an die
`uds:`-Adresse der Karte; die Antwort kommt ebenfalls per `SendMessage`. Kein Probeversand
und keine Endlosschleife. Die Kontaktkarte ist eine Vereinbarung, keine technische Freigabe.
