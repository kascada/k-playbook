---
title: Leichter Review-Dialog
description: Ergänzung zu dialog.md für den Modus light (Tasks mit rigor light im Frontmatter) — genau eine Critic-Runde ohne Verweisprüfung, kein Editor, der Moderator übernimmt eindeutige Empfehlungen selbst, ask-user bleibt, keine Folgerunden, kein Alignment-Check, kurzes Review-Log mit derselben Kopfzeile.
---

# Leichter Review-Dialog

Dieses Modul liest der Moderator von `k-playbook:/commands/_task-refine/dialog.md`, wenn
`MODUS = light` ist. `light` ist der Modus nur, wenn alle `REVIEW_TARGETS` im Frontmatter
`rigor: light` tragen (`k-playbook:/instructions/on-demand/tasks.md`, „Kopf“, „Schalter
`rigor`“); der Auftraggeber bestimmt ihn und übergibt ihn. Es gilt der Dialog aus `dialog.md`
mit den Abweichungen unten; alles Übrige — Regeln, Revisionskette, „Als Sub-Agent einer
Gruppe“, „Inhalte lesen“, Rückgabeformat — bleibt. Auch das Feld `rigor` bleibt, wie es ist:
Kein Edit setzt, ändert oder entfernt es.

## Ablauf

1. **Genau eine Critic-Runde** mit dem Prompt aus „Critic-Runde“ in `dialog.md`. Der Absatz
   `References:` entfällt (er steht dort nur `<if MODUS is voll>`): keine Verweisprüfung gegen
   `verweise-nachziehen.md`. Den Intent bekommt der Critic wie sonst. Füge dem Prompt vor
   „Output format“ diese Zeile an:

   ```
   No Editor follows: make every Empfehlung a concrete, minimal change where you can (the exact wording to put in). Never touch the frontmatter field rigor.
   ```

2. **Routen** wie in „An den Editor routen“, aber es gibt keinen Editor-Sub-Agenten:
   - `pass` und `decide` — Ergibt die Empfehlung des Critics, bei `decide` mit deiner
     Entscheidung, eine eindeutige, minimale Änderung, wendest du sie selbst an, nach
     „Vorschläge prüfen und anwenden“: gleicher Schreibweg (an einem Task
     `k_playbook_doc_replace` mit `since_revision` = `REVISION`, an einer Datei das
     Edit-Werkzeug), danach nachlesen und `CURRENT_FILE_STATE` setzen. Ist sie nicht eindeutig
     oder bräuchte sie mehr als eine kleine Änderung, änderst du nichts; das Issue kommt unter
     „Offen“.
   - `skip` — kommt mit Grund unter „Offen“.
   - `ask-user` bleibt: Verlangt ein Issue eine echte Entscheidung, wird gefragt wie im vollen
     Dialog — der Hauptkontext mit Fertig-Meldung, der Sub-Agent einer Gruppe gibt die Frage
     mit Zwischenstand zurück. Mit der Antwort wendest du die Änderung an, wenn sie damit
     eindeutig ist; sonst kommt das Issue unter „Offen“. Eine Fortsetzung startet keine neue
     Critic-Runde.
3. **Keine Folgerunden** — „Offenes zurück an den Critic“ und „Critic antwortet“ entfallen —
   und **kein Intent-Alignment-Check**.
4. **Kurzes Review-Log** an jedes Ziel, wie im vollen Dialog nach „Review-Log anhängen“ — auch
   an eines ohne Änderung, mit demselben Zählen vorher und demselben Weg nach
   `outcome_unknown` —, aber in der Form unten. `Runden` ist in der Rückgabe `1`.

## Kurzes Review-Log

Die Kopfzeile bleibt dieselbe wie im vollen Dialog, damit `/k-task-run` den Task als geprüft
erkennt; `<datum>` ist `now.date`. Die Spalte `Ergebnis` sagt je Issue `gefixt`, `offen` oder
die Antwort des Nutzers bei `ask-user`. Ohne Issues bleibt die Tabelle ohne Zeilen, und unter
`### Geänderte Dateien` steht `— keine Änderungen`.

```markdown
---
## Review-Log (<datum>)

**Modus:** light
**Ziel:** <Anzeigeform des Ziels>

### Critic-Issues
| ID | Kategorie | Datei | Stelle | Problem | Empfehlung | Ergebnis |

### Geänderte Dateien
- <Ziel>: <what changed> (FEHLER-01)
- oder: — keine Änderungen

### Offen (nicht gefixt)
- <ID>: <reason>
```
