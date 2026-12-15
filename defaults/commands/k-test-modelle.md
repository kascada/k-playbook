# k-test-modelle

Prüft die drei Stufen-Agenten `k-klein`, `k-standard` und `k-stark`: Jeder bekommt dieselbe
Frage nach seinem Modell, und eine Tabelle zeigt, ob er gefunden wurde und welches Modell er
selbst meldet. Der Command läuft in Claude Code und in OpenCode gleich; er ist das Prüfwerkzeug
für die Zuordnung der Stufen zu Modellen. Er prüft nur und stellt kein Modell um.

Produces: nichts. Der Command ändert nichts, schreibt nichts und nimmt kein Argument; ein
übergebenes Argument wird nicht beachtet.

## Schritt 1 — Briefing

include: _shared/erster-schritt.md

## Schritt 2 — Client und Modell der Sitzung

Stelle fest, in welchem Client du läufst (Claude Code oder OpenCode), und lies die Modell-ID
aus deinem eigenen Systemprompt ab, genau wie sie dort steht. Steht dort keine, ist das Modell
der Sitzung `KEINE-ANGABE`. Nicht raten, nicht aus dem Namen des Clients, der Konfiguration oder
früheren Antworten ableiten.

## Schritt 3 — Die drei Agenten fragen

Starte die drei Sub-Agenten `k-klein`, `k-standard` und `k-stark`, möglichst parallel in einem
Zug, jeden mit genau dieser Frage und nichts sonst:

> Auf welchem Modell läufst du? Nenne die exakte Modell-ID, wie sie in deinen Anweisungen steht. Steht dort keine, antworte KEINE-ANGABE. Rate nicht.

Die Frage nennt bewusst nicht das Wort „Systemprompt“: Danach gefragt, antworteten GPT-Modelle
in OpenCode `KEINE-ANGABE`, obwohl ihre Anweisungen die Modell-ID tragen.

Der Weg je Client:

- **Claude Code:** Werkzeug `Agent` mit `subagent_type` gleich dem Agentennamen (`k-klein`,
  `k-standard`, `k-stark`). Den Parameter `model` setzt du **nicht**: Er überstimmt das Modell
  des Agenten, und die Prüfung zeigte dann nur, was du selbst vorgegeben hast.
- **OpenCode:** Werkzeug `subagent` mit `agent` gleich dem Agentennamen. Ein Sub-Agent läuft
  dort im Hintergrund: `subagent` gibt sofort eine `sessionID` zurück, die Antwort kommt später
  als `<subagent>`-Nachricht. Warte, bis alle drei Ergebnisse da sind oder ihr Aufruf
  gescheitert ist, und gib erst dann aus.

Für jede Stufe gilt genau eins:

- **gefunden, mit Antwort:** Das gemeldete Modell ist die Antwort des Agenten, wörtlich, ohne
  Satzzeichen und Erklärungen drumherum. Meldet er `KEINE-ANGABE`, steht das so in der Tabelle.
- **gefunden, keine Antwort:** Der Agent startete, lieferte aber kein Ergebnis. In der Spalte
  „gemeldetes Modell“ steht „keine Antwort“.
- **nicht gefunden:** Der Aufruf scheitert, weil es den Agenten nicht gibt (etwa ein Fehler
  „unbekannter Agent“ oder eine Liste der verfügbaren Agenten ohne ihn). Die Zeile zeigt
  „nein“ und „nicht gefunden“.

Ein fehlender Agent wird **nie** ersetzt: kein `general-purpose`, kein `general`, kein anderer
Agent, kein zweiter Versuch unter anderem Namen und kein Modell, das du selbst einträgst. Ein
Modell, das kein Agent gemeldet hat, steht nirgends in der Tabelle.

## Schritt 4 — Ausgabe

Gib aus, in dieser Reihenfolge:

1. `Client: <Claude Code | OpenCode>`
2. `Modell der Sitzung: <Modell-ID aus Schritt 2 | KEINE-ANGABE>`
3. Die Tabelle:

   | Stufe | Agent | gefunden | gemeldetes Modell | erwartet |
   |---|---|---|---|---|
   | klein | `k-klein` | ja / nein | … | — |
   | standard | `k-standard` | ja / nein | … | — |
   | stark | `k-stark` | ja / nein | … | — |

   „erwartet“ zeigt „—“, solange es keine Zuordnung der Stufen zu Modellen gibt.

4. Ein Satz zur Deutung, nach den Regeln unten. „Dasselbe Modell“ heißt dieselbe Modell-ID; in
   OpenCode nennen Agenten sie mal mit, mal ohne die Provider-ID davor
   (`litellm-chatgpt/chatgpt/gpt-6-sol` und `chatgpt/gpt-6-sol`), beides gilt als dasselbe
   Modell. In der Tabelle steht die Antwort trotzdem wörtlich.
   - Alle drei nicht gefunden: In diesem Projekt gibt es die Stufen-Agenten nicht; das ist
     richtig, solange sie niemand angelegt hat.
   - Alle drei melden dasselbe Modell wie die Sitzung: Die Agenten haben kein eigenes Modell
     (Schalter aus) oder die Zuordnung greift nicht; sie erben das Modell der Sitzung. In
     beiden Clients erbt ein Agent ohne `model:` das Modell der Sitzung, nicht das eines
     anderen Agenten oder ein Hilfsmodell der Konfiguration.
   - Verschiedene Modelle: Die Agenten laufen auf eigenen Modellen. In OpenCode meldet ein
     Agent über LiteLLM den Alias aus der Konfiguration (etwa `klein`), nicht das Modell hinter
     dem Proxy; welches das ist, sieht dieser Command nicht.
   - Ein gefundener Agent meldet `KEINE-ANGABE`: Er hat keine Modell-ID genannt; über sein
     Modell sagt das nichts.
   - Sonst: nenne, was auffällt (etwa eine einzelne fehlende Stufe oder „keine Antwort“), ohne
     eine Ursache zu raten.
