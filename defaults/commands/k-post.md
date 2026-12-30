# k-post

Zeigt die eigene Post und sendet Nachrichten. Ohne Argument nennt er die Zahl der neuen
Nachrichten im eigenen Eingang und zeigt sie erst auf Wunsch; danach fragt er je Nachricht,
ob sie abgelegt oder gelöscht wird. Mit Argument sendet er eine Nachricht: Das erste Wort ist
der User, ein zweites Wort mit `:` die Ziel-Collection, der Rest der Text.

Eine Nachricht geht an eine Person; ein Fehler oder Wunsch an ein Projekt ist eine Meldung
und geht über `/k-feedback`. Beide laufen über dieselbe Post: Liegt das Ziel in der eigenen
Collection, kommt die Sendung sofort an. Liegt es in einer anderen, wartet sie im eigenen
Ausgang, bis der Zusteller am Hub sie abholt.

Produces:

- `keph:/user/<user>/inbox/<NNN>-<slug>.md` — eine neue Nachricht im Eingang des Empfängers,
  wenn das Ziel die eigene Collection ist; nur mit Argument und erst nach Bestätigung, über
  `k_playbook_post_send`.
- `keph:/queue/post/<id>.md` — eine neue Nachricht im eigenen Ausgang, wenn das Ziel eine
  andere Collection ist; ebenso nur nach Bestätigung.
- Abgelegte Nachrichten unter `keph:/user/<eigener-user>/inbox/done/` und gelöschte
  Nachrichten, je nur nach Rückfrage.

Nichts sonst. Auf die Platte schreibt dieser Command nichts.

## Schritt 1 — Briefing und Zugriffsweg

include: _shared/erster-schritt.md

Ausgang (`queue/post/`) und Eingang (`user/<user>/inbox/`, abgelegt unter `inbox/done/`)
liegen in der Collection (`k-playbook:/guidelines/betrieb.md`, „Was wohin“). Ihr Format gehört
Go. **Sie werden in diesem Command nie direkt gelesen und nie direkt geschrieben** — weder
über Kephalaion noch mit Read, Write oder Edit. Jede Auskunft und jede Änderung läuft über den
Zugriffsweg unten.

Steht `kephalaion.ok` nicht auf `true`, endet der Command hier mit `kephalaion.message`: Ohne
Kephalaion gibt es keine Post und keinen Rückfall auf die Platte.

Zugriffsweg, in dieser Reihenfolge, der erste verfügbare gewinnt:

1. **MCP-Werkzeuge.** Bietet der Client `k_playbook_post_send`, `k_playbook_post_list`,
   `k_playbook_post_read`, `k_playbook_post_done` und `k_playbook_post_delete` an, werden sie
   benutzt. `projectDir` ist `project.dir` aus dem Briefing.
2. **Subkommando.** Sonst `k-playbook post send|list|read|done|delete` über die Shell; die
   Ausgabe ist JSON auf stdout. Das ist kein Notbehelf: Der MCP-Server kann fehlen, das Binary
   ist mit der Installation da. `k-playbook post --help` nennt die Flags.

Beide Wege rufen dieselbe Fachlogik und geben dieselben Felder zurück: je Nachricht `ref`,
`number`, `revision`, `done`, `title`, der Umschlag (`sorte`, `id`, `an`, `ziel`, `absender`,
`gesendet`, `zugestellt`, `unzustellbar`) und die Herkunft (`von`, `user`, `client`, `modell`,
`sitzung`); `body` nur beim Lesen einer einzelnen Nachricht.

**Sichtbarkeit.** Ein Eingang ist für jeden sichtbar, der die Collection lesen darf. Sag das
dem Nutzer, bevor er eine Nachricht sendet, deren Inhalt nicht alle Leser der Collection
sehen sollen.

## Schritt 2 — Argument deuten

| Eingabe | Aktion |
|---|---|
| kein Argument | Zahl der neuen Nachrichten nennen, erst auf Wunsch zeigen (Schritt 3) |
| `alle` | wie ohne Argument, dazu die abgelegten unter `inbox/done/` |
| `ausgang` | zeigen, was im eigenen Ausgang auf den Zusteller wartet (Schritt 3) |
| `<user>` | Nachricht an `<user>` in der eigenen Collection; der Text fehlt, also nachfragen (Schritt 4) |
| `<user> <hub>:<collection>` | Nachricht an `<user>` in der Ziel-Collection; Text nachfragen (Schritt 4) |
| `<user> [<hub>:<collection>] <text>` | Nachricht senden (Schritt 4) |

Ein zweites Wort mit `:` ist die Ziel-Collection; ohne es gilt die eigene
(`kephalaion.address`). Alles danach ist der Text. Fehlt der User, frag nach ihm.

## Schritt 3 — Zeigen

Ohne Argument: Rufe `k_playbook_post_list` auf (bzw. `k-playbook post list`) und nenne nur die
Zahl aus `unread`, etwa „Du hast 3 neue Nachrichten. Soll ich sie zeigen?“ Ist sie 0, sag das
in einem Satz und ende. Zeige nichts, bevor der Nutzer es will.

Will er sie sehen, lies jede neue Nachricht mit `k_playbook_post_read` (`number`) bzw.
`k-playbook post read <nr>` und zeige je Nachricht Nummer, Absender (`user` aus der Collection `absender`),
`gesendet`, Titel und den Text. Eine Nachricht mit `unzustellbar` ist eine Rücksendung: Nenne
den Grund und das ursprüngliche Ziel (`ziel`, `an`).

Danach frag je Nachricht: ablegen oder löschen? Erst nach der Antwort genau ein Aufruf je
Nachricht:

- **ablegen:** `k_playbook_post_done` mit `number` und `since_revision` (die `revision` aus dem
  Lesen) — bzw. `k-playbook post done <nr> --since <revision>`. Die Nachricht liegt danach
  unter `inbox/done/`.
- **löschen:** `k_playbook_post_delete` ebenso — bzw. `k-playbook post delete <nr> --since
  <revision>`.
- **liegen lassen:** nichts tun; sie bleibt neu.

Lege nie selbst ab und lösche nie ohne Antwort, auch nicht „aufgeräumt“ am Ende.

Mit `alle` rufe die Liste mit `includeDone: true` (`--all`) auf und zeige die abgelegten mit.
Mit `ausgang` rufe sie mit `ausgang: true` (`--ausgang`) auf und zeige je wartender Sendung
`id`, `sorte`, `ziel`, `an`, Titel und `gesendet`. Eine wartende Sendung zurückziehen geht mit
`k_playbook_post_delete` und ihrem `ref`, nur auf Wunsch.

## Schritt 4 — Senden

Fehlt der Text, frag danach. Schlage aus dem Text vor:

- `title` — eine Zeile, die die Nachricht ohne den Text erkennbar macht,
- `body` — der Text in Markdown. Der Text des Nutzers geht dabei nicht verloren; ergänze ihn
  höchstens, schreib ihn nicht um.

Zeige Empfänger (`an`), Ziel-Collection und Vorschlag und frage: „Passt das so, oder soll ich
etwas anpassen?“ Weise dabei darauf hin, dass der Eingang für jeden sichtbar ist, der die
Ziel-Collection lesen darf. Erst nach der Bestätigung genau ein Aufruf:

- **MCP:** `k_playbook_post_send` mit `sorte: nachricht`, `an`, `ziel` (leer für die eigene
  Collection), `title`, `body`, `sitzung` (die Sitzungs-ID aus der Zeile `Sitzung:` des
  Briefings) und `modell` (deine Modell-ID); `client` nur, wenn du ihn kennst.
- **Subkommando:** `k-playbook post send --sorte nachricht --an <user> [--ziel
  <hub>:<collection>] --title … --von ki --client <client> --modell <modell> --sitzung
  <sitzung>`, den Text auf stdin. Schreibt der Mensch selbst in der Shell, nimmt er `--von
  mensch` ohne `--client` und `--modell`.

Umschlag, Absender und Herkunft setzt das Werkzeug; du schreibst sie nicht in den Text.
Bestätige in einer Zeile: bei `zugestellt: true` „Nachricht zugestellt: `<ref>`“, sonst
„Nachricht wartet im Ausgang auf den Zusteller: `<ref>`“.

## Fehlerfälle

- `invalid_input`: ein ungültiger Wert oder ein fehlendes Feld; die Meldung nennt alle.
  Korrigieren und erneut aufrufen, nichts wurde geschrieben.
- `forbidden`: Dem Account fehlt ein Recht. Eine zugestellte Nachricht ablegen oder löschen
  braucht `read` und `supersede` auf die Collection, weil sie dem Absender oder `admin` gehört;
  eine eigene Nachricht oder Sendung und das Senden in den Eingang eines anderen Users brauchen
  `read` und `write` (oder jeweils einen Verzeichnis-Scope über dem Ziel). Die Meldung nennt die
  Abhilfe; gib sie weiter, nichts wurde geschrieben.
- `not_found`, `foreign_user`, `wrong_dir` oder eine mehrdeutige Nummer: die Liste zeigen und
  wählen lassen. Fremde Eingänge fasst dieser Command nicht an.
- `foreign_change`: Die Nachricht hat inzwischen jemand anderes geändert; nichts wurde
  geschrieben. Nicht still nachziehen — den Nutzer mit `revision` und `updatedAt` fragen.
- `outcome_unknown`: nicht wiederholen, sondern mit `k_playbook_post_list` (`includeDone`
  bzw. `ausgang`) nachsehen, ob der Vorgang geschehen ist.
- `kephalaion_unavailable`: wie in Schritt 1 — Meldung mit `kephalaion.message`, nichts auf
  die Platte.
- `k-playbook post` meldet `unbekanntes Kommando`: Die Installation ist älter als dieser
  Command. Melden, `/k-upgrade` nennen, die Ablage **nicht** von Hand nachbauen.

Folge-Command: keiner.

## Anti-Muster (nicht tun)

- **Eingang oder Ausgang selbst lesen oder schreiben**, auch nicht „nur kurz nachsehen“ und
  auch nicht in einer fremden Collection: Es gäbe eine zweite Auslegung des Formats, die in
  keine Prüfung eingeht.
- **Nachrichten ungefragt zeigen, ablegen oder löschen.** Erst die Zahl, dann auf Wunsch der
  Inhalt, dann je Nachricht die Frage.
- **Einen Fehler oder Wunsch an ein Projekt als Nachricht senden.** Das ist eine Meldung über
  `/k-feedback`.
- **Den Umschlag in den Text schreiben** — wer sendet, wohin, wann. Das setzt das Werkzeug.
- **Ohne Bestätigung senden.**
