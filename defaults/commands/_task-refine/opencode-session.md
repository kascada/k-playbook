---
title: "Refinement über eine OpenCode-Root-Session"
description: "Nur für /k-task-run … refine und das automatische leichte Refine von /k-task-run in OpenCode: je Gruppe eine eigenständige Moderator-Session, zugeordnete terminale Antworten, begrenztes Warten und sichere Rückgabe der Schreibhoheit vor Ausführung oder Rückfall."
---

# Refinement über eine OpenCode-Root-Session

Dieses Modul liest ausschließlich der Hauptkontext von `/k-task-run … refine` in OpenCode,
ebenso beim automatischen leichten Refine von `/k-task-run` (ungeprüfte Tasks mit
`rigor: light`, ohne das Wort `refine`).
Bei `/k-task-refine` bleibt das Selbstprüfen je Gruppe unverändert. Claude Code liest dieses
Modul nicht und behält seinen Gruppen-Sub-Agenten. Die folgenden Regeln ersetzen für diesen
Fall Übergabe und Auswertung des Gruppen-Sub-Agenten; Gruppenbildung und
Überschneidungs-Critic aus `k-playbook:/commands/_task-refine/gruppen.md` bleiben bestehen.

## Zugang und genau eine Session

Lies `k-playbook:/instructions/on-demand/session-kommunikation.md` für Auftrag, sicheren
Versand, Nachrichtengrenze, Antwortzuordnung und API-Aufrufe. Angebotene passende Werkzeuge
haben Vorrang, sonst `opencode api` mit dessen Server-Erkennung und Authentifizierung.
Fehlende MCP-Werkzeuge allein bedeuten nicht fehlende Fähigkeit. Prüfe den Zugang **vor**
dem Anlegen lesend, etwa mit der bestätigten eigenen Session-ID; ist diese unbekannt, mit
`opencode api get /api/info`. Prüfe außerdem das OpenAPI-Schema der angebundenen Installation
(`/openapi.json`) für Session-Erstellung, Status, Nachrichten, Berechtigungen und Kindaufträge.
Keine Endpunkte oder Statusfelder raten. Schlägt dies fehl, vor jeder Übergabe Rückfall mit
dem konkreten Fehler, ohne Moderator-Session.

Erzeuge eine neue eindeutige Auftrag-ID. Lege je Gruppe genau eine Root-Session im
`projectDir` an, bewusst **ohne `parentID`**. Beispiel mit festen Platzhaltern, Werte im echten
Aufruf mit einem JSON-Serializer einsetzen:

```bash
opencode api post /api/session --data '{"title":"Task NNN: Refinement AUFTRAG-ID","location":{"directory":"/absoluter/projektpfad"}}'
```

Bestätige ID, Root-Eigenschaft und Verzeichnis der Antwort. Bei unklarem Anlegeausgang erst
prüfen, ob diese Auftrag-ID bereits eine Session hat; nie blind nochmals anlegen. Merke ID
und Nachrichtengrenze vor dem ersten Versand. Titel und die spätere Zeile `Refine:` nennen
Auftrag-ID beziehungsweise Session-ID. Die Session bleibt nach dem Lauf bestehen.

Gruppen laufen **nacheinander**. Die nächste beginnt erst, wenn die vorige terminal ist und
ihre Schreibhoheit zurückgegeben hat; bei einer offenen Rückfrage oder unbekannter Beendigung
bleibt der Lauf angehalten. Keine zweite Moderator-Session für dieselbe Gruppe, keine doppelten
Critic- oder Editor-Aufträge, auch nicht bei Timeout oder unklarem Versandausgang.

## Auftrag und Schreibhoheit

Vor Übergabe je Task `^## Review-Log` mit `count_only` zählen und Anzahl und aktuelle Revision
merken: `k-playbook:/instructions/on-demand/tasks.md`, Abschnitt „Sub-Agenten“. Replica-Nachlauf,
`since_revision`, `outcome_unknown` und `Foreign-Change:` gelten genauso für die Session.
Solange sie zuständig ist, schreibt der Hauptkontext an keinen Task der Gruppe.

Der begrenzte Session-Auftrag beginnt mit „Führe zuerst `k-playbook briefing` aus und lies die
Ausgabe.“ Danach die Felder `Von` (bestätigte Ursprungssession oder ausdrücklich unbekannt),
`Auftrag-ID`, `Auftrag`, `Umfang`, `Ergebnis` und `Antwort` aus der Session-Anweisung. Einsetzen:

- `projectDir`, `REVIEW_TARGETS`, je Task `keph:`-Verweis, `REVISION` und vorher gezählte Anzahl
  `^## Review-Log`, dazu `MODUS` der Gruppe (`voll` oder `light`, nach „Modus der Gruppe“ in
  `gruppen.md`).
- Anleitung `k-playbook:/commands/_task-refine/dialog.md`, gelesen mit `k_playbook_doc_read`;
  die Session übernimmt den Moderator und die Regeln „Als Sub-Agent einer Gruppe“, einschließlich
  Rückfragen und Zwischenstand. Ausdrücklich erlaubt ist das Starten der read-only Advisors
  Critic, Editor und Alignment-Critic als eigene General-Purpose-Sub-Agenten (`general`); im
  Modus `light` nur der eine Critic, nach `k-playbook:/commands/_task-refine/leicht.md`. Keine
  sonstige Weiterdelegation oder automatische Rücknachricht.
- Lesewege: `k-playbook:` und `keph:` ausschließlich mit `k_playbook_doc_read` (`projectDir`),
  ersatzweise `k-playbook read`; `project:` direkt von der Platte ab `projectDir`.
- Nur Refinement der Gruppe: kein Code, keine Arbeitsbaumsperre, kein Task-Run, keine Commits,
  keine Deployments. Die Session ist der einzige Task-Schreiber; Advisors schreiben nicht.
- Vor jeder Rückgabe alle Kindaufträge beenden beziehungsweise deren Abschluss abholen. Die
  Rückgabe wiederholt `Auftrag-ID` und liefert je Task exakt den Block aus `dialog.md`
  (`Ziel`, `Ergebnis`, `Runden`, `Gefixt`, `Offen`, `Revision` oder `Foreign-Change:`), danach
  gegebenenfalls `Rückfrage` und `Zwischenstand`. Zusätzlich bestätigt sie ausdrücklich:
  `Schreibhoheit: zurückgegeben; Moderator und alle Kindaufträge beendet; keine weiteren Schreibaufträge`.
  Nach dieser Rückgabe keine Task-Schreibvorgänge ohne neue ausdrückliche Übergabe.

## Auf Fortschritt warten, Zustand prüfen, fortsetzen

Pro Auftrag höchstens **zwei Fortsetzungen**, ohne Antworten des Nutzers auf Rückfragen
mitzuzählen; alle Fortsetzungen bleiben bei derselben Session und Auftrag-ID. Es gibt
**keine feste Gesamtwartezeit und keine feste Anzahl von Statuszyklen**. Pausiere erst nach
**zehn Minuten aktiven Wartens ohne belegten Fortschritt**, sofern nicht schon ein Abschluss
oder ein konkreter Blocker vorliegt. Die Frist beginnt mit bestätigter Übergabe. Nutzerwartezeit
zählt nicht. Miss verstrichene Zeit, zähle keine Aufrufe.

- Fortschritt ist zum Beispiel ein neu abgeschlossener, dem Auftrag zugeordneter Kindauftrag,
  ein belegter neuer Prüfschritt im Zwischenstand oder ein erstmals beobachtetes Tool-Ergebnis
  aus der Prüfung. Nutze dafür nur im installierten Schema belegte Signale aus Moderator oder
  zugeordneten Kindern. Merke bereits gesehene Schritte, Nachrichten und Ergebnisse anhand
  ihrer Kennung; jedes Signal zählt nur einmal und nur nach der Übergabe. Nur solcher
  Fortschritt startet die Frist neu. `busy`, `retry`, wechselnde Statuswerte, ein aktualisierter
  Zeitstempel allein und die eigene Fortsetzungsnachricht zählen nicht.
- Prüfe unmittelbar nach der Übergabe und danach etwa alle 30 Sekunden. Nutze für die Pause
  zwischen den Prüfungen `wait`, wenn verfügbar; kehrt es sofort zurück und gibt es nichts
  zu behandeln, warte den Rest des Intervalls ab, statt in einer engen Schleife abzufragen.
  Begrenze jeden API-Aufruf einschließlich `wait` auf höchstens 30 Sekunden und die Restfrist
  (bei CLI etwa mit `timeout`). Prüfe bei Fristende Abschluss und Blocker anhand des letzten
  eingeholten Stands, bevor du wegen Stillstands pausierst. Ein Timeout eines einzelnen
  Aufrufs zählt weder als Fortschritt noch als Abschluss.

Ein Statuszyklus prüft Session-Zustand, ausstehende Berechtigungen, Kinder/Jobs und passende
Nachrichten. Verwende dafür das zuvor gelesene Installationsschema. In OpenCode 2.3.0 liefert
`GET /api/session/{sessionID}/permission` ausstehende Anfragen in `data`; auch Kind-Sessions
prüfen. `SessionStatus` kennt nur `idle`, `busy`, `retry`, keinen eigenen Permission-Status.
`GET /api/session/active` liefert den Laufzustand; Kind-Sessions über `parentID` samt Pagination
verfolgen. `GET /api/experimental/job` kann mit `sessionID` und `descendants=true` laufende
Kindaufträge zeigen. Eine leere Jobliste allein beweist keine Beendigung: die API listet nur
aktive und noch nicht konsumierte Jobs.

Bei ausstehender Berechtigungsanfrage **nicht weiter warten oder fortsetzen**: Session-ID,
Anfrage-ID und betroffene Aktion an den Nutzer melden; keine automatische Genehmigung oder
Lockerung. Die Zuschauerlosigkeit ist der Blocker, kein Anlass zu einem zweiten Moderator.

`wait` wartet nur auf idle. Weder Erfolg, Timeout, idle noch ein Zwischenstand gilt als
fachlicher Abschluss oder Rückgabe der Schreibhoheit. Eine Nachricht ist nur zulässig, wenn
sie neuer als die gemerkte Grenze ist, die passende Auftrag-ID enthält und das Rückgabeformat
vollständig erfüllt. Falls nötig Nachrichten paginiert lesen. Fehlen Revision und
`Foreign-Change:`, Review-Log nach `tasks.md`, „Sub-Agenten“, erneut zählen; dies rekonstruiert
nur den Schreibstand, ersetzt niemals das terminale Ergebnis.

Bei Zwischenstand oder fehlendem terminalem Ergebnis zuerst Zustand und Review-Log prüfen.
Solange der Moderator oder ein Kind arbeitet, nur beobachten. Nur bei bestätigtem idle ohne
laufenden Kindauftrag oder offene Berechtigung, vor Ablauf der Stillstandsfrist und innerhalb
der Fortsetzungsgrenze dieselbe Session gezielt fortsetzen: vorhandenen Auftrag fertigstellen,
laufende Runden nicht neu beauftragen, terminale Rückgabe samt Schreibhoheit liefern. Vor jedem
Senden neue Nachrichtengrenze merken und unklaren Versand erst auf Zustellung prüfen. Die Grenze
für Fortsetzungen beschränkt nur das Senden, nicht das Beobachten laufender Arbeit. Bei unklarem
Zustand nicht senden; lässt er sich nicht klären, pausieren statt übernehmen.

## Rückgaben und sicherer Rückfall

- Nur `Ergebnis: geprüft` je Ziel mit passender Auftrag-ID, gültigem Block und bestätigter
  Schreibhoheit erlaubt späteres Weiterlaufen ohne Rückfrage. Review-Log muss angehängt sein;
  Revisionen nach dem Revisionsvertrag übernehmen. Für die Gruppe müssen Moderator und alle
  Kindaufträge abgeschlossen sein.
- `Ergebnis: rückfrage`: Fertig-Meldung, Frage einzeln an den Nutzer; Zwischenstand und
  Revisionen behalten. Seine echte Antwort als Fortsetzung derselben Session mit ausdrücklicher
  erneuter Übergabe senden, nicht selbst beantworten. Nutzerwartezeit ausnehmen.
- `Foreign-Change:`: gesamte Gruppe anhalten, Fertig-Meldung „Rückfrage: fremder Schreiber“;
  `revision`, `updatedBy`, `updatedAt` nennen und fragen, wer weitermacht. Bei „weiter“ neue
  Revision und Zwischenstand an dieselbe Session, sonst keine weitere Task-Änderung. Bereits
  angehängte Review-Logs bleiben bestehen.
- `keine-subagenten`, `abgebrochen`, ungültige Rückgabe oder abgelehnte Fortsetzung sind
  mögliche Rückfallgründe, **keine** Abschlussbeweise. Eine offene Berechtigung oder Stillstand
  pausieren den Lauf, ohne den Auftrag als abgebrochen zu markieren.
- Bei Pause als `Refine: pausiert` Grund, Session-ID, Auftrag-ID und letzten belegten
  Fortschritt (oder „keiner“) nennen. Im Hauptkontext Nachrichtengrenze und Revisionsstand
  behalten. Bei „weiter“ in diesem Lauf zuerst dieselbe Session lesend prüfen. Ein inzwischen
  eingetroffenes gültiges Ergebnis normal auswerten. Nur wenn der Blocker weg ist und kein
  Ergebnis vorliegt, ein neues Stillstandsfenster für die Beobachtung öffnen; bereits gesehene
  Signale und die verbrauchten Fortsetzungen bleiben gezählt. Keine neue Session anlegen.

Vor Rückfall auf „Ohne Task-Refine“ oder Ausführung müssen Ende des Moderators **und aller
schreibenden Kindaufträge** sowie Rückgabe der Task-Schreibhoheit bestätigt sein. Eine gültige
Abschlussantwort mit ausdrücklicher Bestätigung und dazu widerspruchsfreiem Session-/Kinder-
Zustand erfüllt das. Fehlt diese Bestätigung, bleiben die Tasks angehalten; Nutzer über Grund,
Session-ID und unbekannte Schreibhoheit informieren. Kein automatischer Rückfall, kein
Übernehmen der Tasks, kein bloßes `interrupt` als Beweis: ein Interrupt beendet nicht zwingend
Kinder oder geparkte Eingaben. Beendigung nur im erlaubten Umfang und anhand des tatsächlichen
Schemas nachweisen; bei Unklarheit Nutzerentscheidung abwarten.

Nach sicherer Rückgabe führt ein gescheitertes Refinement mit konkretem Grund zur bisherigen
Rückfrage „Ohne Task-Refine“, nicht still zur Ausführung. Ein verspätetes Ergebnis nach Ende
des Wartens setzt keinen Lauf automatisch fort: erst Zuordnung, Schreibzuständigkeit und
Revisionsstand neu prüfen; bis dahin angehalten lassen. `Refine:` nennt immer die entstandene
Session-ID, auch bei Blockade oder Rückfall.

## Stand der Erprobung

Ein einzelner ausdrücklich genannter Task mit Root-Session, Critic/Editor und Alignment sowie
Fortsetzung nach idle ist laut Nutzerbericht vom 2026-12-01 erprobt. **Nicht erprobt** sind
mehrere Gruppen, echte Nutzerrückfragen, Fortsetzung nach `Foreign-Change:`, fehlendes terminales
Ergebnis, Permission-Blockade, Stillstand, verspätetes Ergebnis nach einer Pause und
nachweisbarer Fortschritt über mehr als zehn Minuten und mehr als 20 Statuszyklen mit
anschließender automatischer Ausführung. Die Regeln sind Anforderungen, keine behaupteten
Live-Messungen. Markierungen erst nach dokumentierter echter Messung entfernen.
