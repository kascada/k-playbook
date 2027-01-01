# k-task-split — interner Entwurf

Noch kein ausgelieferter Command. Keine Hülle, kein Include und kein Einstieg aus einem
aktiven Command. Die Freischaltung folgt getrennt nach der Abnahme.

## Einstieg

Lies das Briefing und `k-playbook:/instructions/on-demand/tasks.md`, insbesondere „Zuschnitt
eines Verbunds“. Wenn die Collection nicht verfügbar ist, nichts anlegen oder ändern.

- `/k-task-split <kurzname>`: neuen Verbund entwerfen.
- `/k-task-split <nummer|keph:-Verweis>`: bestehenden Task zum parent task machen.
- `/k-task-split <nummer|keph:-Verweis> detach`: subtask zu einem gewöhnlichen Task machen.
- Ein abschließendes Wort `run` vor der Moduswahl abnehmen und als ausdrücklichen Laufauftrag
  merken. Ohne dieses Wort keinen Lauf starten. Ein neuer Verbund hat keinen leichten Modus.

Bei einer Nummer `k_playbook_doc_list` mit `kind: tasks`, `number` und `done: true` nutzen.
Mehrdeutige Treffer nie nach Nummer auflösen: zulässige Varianten getrennt vorbereiten
und prüfen und die Wahl mit ihren Verweisen bündeln; kein Ziel vorauswählen. Bei einem
Verweis fremde User und `done/` abweisen. Bei einem
eindeutigen bestehenden Ziel den vollständigen Text samt Revision lesen; die Revision für
`since_revision` merken. Beim Teilen eines bestehenden Tasks weder einen parent task noch
einen subtask akzeptieren. `rigor: light` nur im Entwurf zum vollen Ablauf ändern und den
Wegfall in der Bestätigung ausdrücklich vorlegen. Bei `detach` keine gewöhnlichen, laufenden
oder bereits im Verbund erledigten Ziele lösen. Den laufenden parent task und eine gehaltene
Arbeitsbaumsperre beim Teilen als Ablehnungsgrund behandeln; nur lesen, nicht selbst sperren.

## Entwurf

- **Neu:** Der parent task trägt den Einleitungssatz, den gemeinsamen `## Intent`, gemeinsame
  `## Referenzen` und `## Tools` (sofern belegt), `## Ziel`, `## Kontext` und unter `## Zu bauen`
  genau einen Absatz pro subtask. Verwende dort `{{key}}` in Backticks als Platzhalter für
  seinen Dateinamen. Dazu kommt `## Ausführungskontext` mit dem Entscheidungsrahmen.
- **Bestehend:** Nummer, Name, Intent, Verweise und bisherige Laufgeschichte unverändert lassen.
  Die offenen Etappen sind naheliegende Schnitte; erledigte Etappen werden keine subtasks.
  Gib dem Werkzeug den neuen Abschnitt `## Zu bauen` und den Rahmen. Das Werkzeug erhält den
  bisherigen Text bis auf die vorgesehenen Ersetzungen und übernimmt erledigte Etappen;
  eine bisherige Snapshot-Zeile bleibt für die Wiederaufnahme erhalten. Ein Review-Log vor
  der neuen Split-Kennzeile gilt nicht als Prüfung des Verbunds.
- **Subtasks:** Je Teil `key`, `name`, `title`, `body`, `paths` und, wenn nötig, `after` angeben.
  `after` referenziert die Entwurfsschlüssel; `paths` sind literale repo-relative Pfade ohne
  Globs. Das Programm setzt Dateinamen und Kopf (`subtask-of`, `after`, `paths`); Pfade und
  Vorgänger nicht im Task-Rumpf duplizieren. Der subtask beschreibt seinen Auftrag und seine
  enge Validierung, ohne eigenen Intent und ohne den gemeinsamen Rahmen zu kopieren.
- **Detach:** Aus dem Intent des parent task den eigenen Intent des gelösten Tasks ableiten
  und im Block vorlegen. Standardmäßig verlieren Nachfolger nur die gelöste Abhängigkeit;
  Nachfolger mitlösen nur als ausdrücklich bestätigte Variante mit passendem eigenem Intent
  für jedes gelöste Ziel. Der Werkzeugeingang `intent` wird auf alle mitgelösten Ziele
  angewendet: Trägt er nicht für jedes als eigenständiger Intent, diese Variante nicht
  anbieten. Das Werkzeug bewahrt die Nummer, entfernt die Verbundfelder und passt den parent
  task und die verbleibenden Abhängigkeiten an. Ein verbleibender subtask bleibt im Verbund.

Ordne fachliche Abhängigkeiten mit `after`. Gemeinsame Dateien und Ressourcen, etwa
repo-weite Generatoren, gemeinsame Testressourcen oder feste Ports, bleiben beim
Schluss-subtask mit allen anderen als Vorgängern; der Controller baut nicht. Beschreibe für
jede Welle, warum **die volle Validierung** nach dieser Welle ohne die Schlussarbeit grün
werden kann. Die enge Validierung eines subtask bleibt auf seinen Pfadbesitz begrenzt und
belegt keine gemeinsamen Ressourcen. Bei Konflikten neu schneiden oder ordnen, ohne eine
Prüfung wegzulassen oder die Schlussarbeit vorzuziehen. Wenn das nicht gelingt oder keine
Welle mindestens zwei parallele Teile hat, keinen Verbund anwenden: bei Neuanlage mit dem
gewöhnlichen Entwurf fortfahren, bei Umwandlung den Task unverändert lassen. Für `detach`
wird kein neuer Verbund entworfen; die verbleibende Reihenfolge muss konsistent bleiben.

## Trockenlauf und Block 1

Erst lesen, planen und trocken prüfen, dann fragen. Verwende `k_playbook_task_split`
mit `projectDir: project.dir`, `dryRun: true` und `mode: new`, `convert` oder `detach`.
Bei `new` übergib `title`, `name`, `body` und `subtasks`, bei `convert` zusätzlich zum
Entwurf (`body`, `subtasks`) `ref` und `since_revision`; setze `allowFull: true` im
Trockenlauf nur als vorgelegte Option zum bestätigungspflichtigen Wegfall von `light`.
Bei `detach` übergib `ref`, `since_revision`, `intent` und ggf. `detachDependents`.

Bei Neuanlage und Umwandlung enthält `## Ausführungskontext` eine YAML-Zuordnung:
`Full validation commands` (nichtleere Liste), `Subtask commands` (Liste),
`Dirty worktree policy` (Umgang mit Voränderungen) und `Budget` (Bestimmung der
Wiederholungen und Ersatzgrenze); Ziel und feste Rahmenbedingungen ebenfalls festhalten,
wenn sie gebraucht werden. Budgetvorgabe: je gescheitertem subtask eine Wiederholung,
danach höchstens ein Ersatz; insgesamt höchstens so viele neue subtasks wie ursprüngliche,
maximal fünf. Ein unterbrochener Versuch ohne Ergebnis verbraucht kein Budget. Bei `detach`
wird der Rahmen nicht geändert. Der Trockenlauf prüft bei neuem/geändertem Rahmen auch alle
angegebenen Befehle gegen die Sperrmuster, einschließlich Befehlsverkettungen, und prüft beim
Entwurf den Graphen (Zyklen, unbekannte Vorgänger, ungeordnete Pfadüberschneidungen). Er führt
keine Befehle aus. Fehler zuerst beheben und trocken nachprüfen; ohne gültige Variante nichts
anwenden. Ein grüner Trockenlauf ersetzt weder Client-Rechte noch einen Testlauf.

**Block 1, eine Nachricht:** Tabelle der Wellen mit einer Zeile je subtask: Kurzauftrag,
Pfadbesitz, Vorgänger und enge Validierung. Dazu die volle Validierung nach jeder Welle,
Befehle samt nötiger Rechte, Umgang mit Voränderungen, Budget und das Trockenlaufergebnis.
Bei `detach` die betroffenen Tasks, den eigenen Intent und die geänderten Abhängigkeiten
statt neuer Wellen zeigen. Entscheidungen nummerieren, jeweils mit Vorschlag; Details der
Entwurfstexte auf Wunsch. Antworte mit der Bitte um „ja“ oder Korrekturen nach Nummer.

Für Rechte gilt die Messung unter `keph:/docs/manual/measuring-assistant-behaviour.md`,
„Parallel sub-agent permissions (M2)“: in Claude Code nötige Freigaben eng auf die
konkreten Befehle zuschneiden, statt auf spätere Einzelabfragen zu bauen. In OpenCode war
bei `ask` kein sichtbarer Dialog zu sehen; nicht darauf als Freigabe vertrauen, sondern
zulässige Befehle vorher ausdrücklich mit dem Nutzer im Block abstimmen. In beiden
Clients keine pauschalen Rechte und keine Ablehnungsregeln aufheben. Die vom Programm
laufenden Rahmenbefehle brauchen dieselbe Zustimmung, obwohl sie keinen Clientdialog öffnen.

Nach Korrekturen erneut trocken prüfen. Nur wenn das Ergebnis gegenüber dem vorgelegten
Stand samt ausdrücklichen Korrekturen abweicht (z. B. neue Konflikte, andere Wellen oder
weitere betroffene Ziele), einen neuen gebündelten Block vorlegen; keine zweite
Entwurfsbestätigung. Vor dem Anwenden bestehende Zielrevision und relevanten Stand
abgleichen; keine unbestätigten Änderungen übernehmen. Erst nach Zustimmung mit denselben
bestätigten Eingaben einmal ohne `dryRun` anwenden. Das Programm hält beim Schreiben die
Arbeitsbaumsperre und bestimmt Schreibreihenfolge und Rahmenprüfsumme; nie selbst
Teildokumente schreiben. Bei Fehler oder `outcome_unknown` den Stand lesen und berichten,
nicht blind wiederholen oder zurückrollen. Ohne erfolgreich angewendeten Stand keine Übergabe.

## Übergabe (noch nicht aktiv)

Nach erfolgreichem Anwenden eines neuen oder umgewandelten Verbunds immer den parent task
samt seinen subtasks im Hintergrund zur gemeinsamen Prüfung übergeben. Bei `detach` die
neu gewöhnlichen Tasks im Hintergrund prüfen. Der Hauptkontext nimmt für jedes Refine
vor dem Start die Lease nach `k-playbook:/commands/_task-refine/lease.md`, liest die Ziele
neu und gibt sie erst nach Abschluss und Ende aller Schreiber frei. Gelöste Einzel-Tasks
verwenden den gewöhnlichen Hintergrund-Refine-Ablauf von Create, nicht den Verbund-Refine.
Für die gemeinsame Prüfung und Block 2 folgt er
`k-playbook:/commands/_task-refine/verbund.md`; die Lease bleibt bis zum Ende aller
Rückfragen und Fortsetzungen gehalten. Das macht diesen Entwurf nicht zu einem aktiven Einstieg.

Ohne ausdrücklich abschließendes `run` keine Ausführung starten. Mit `run` die abgeschlossene
Prüfung und die freigegebene Lease abwarten; offene Rückfragen und ausstehende Bestätigungen
halten den Start auf. Für einen Verbund ist das Run-Ziel der parent task; bei `detach` sind
es die neu gewöhnlichen Tasks, nicht der bisherige parent task. Der Verbund-Einstieg bleibt
bis zur Freischaltung inaktiv.

### Vorgesehener Einstieg aus Create (noch nicht aktiv)

Vor dem Anlegen anhand des Gesprächs und der Regel in `tasks.md` prüfen, ob der Vorschlag
sinnvoll ist. Falls ja, die Aufteilung begründet als Alternative zum gewöhnlichen Task
anbieten und erst bei Zustimmung zum Vorschlag diesem Entwurf folgen. Der Wechsel zum
Entwurf ist keine Zustimmung zum Anwenden; die Entscheidung über den fertigen Verbund fällt
in Block 1. Ansonsten den gewöhnlichen Create-Ablauf fortsetzen.
