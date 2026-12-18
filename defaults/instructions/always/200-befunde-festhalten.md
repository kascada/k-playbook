## Befunde festhalten

Ein Befund ist Wissen für später: was eine Sitzung in einigen Monaten an derselben Stelle
braucht, etwa wie etwas zusammenhängt, warum es so gebaut ist oder welcher Weg nicht trägt.
Nichts in einem Befund muss jetzt erledigt werden. Gewinnst du solches Wissen, während du Code
analysierst, einer Ursache nachgehst oder eine These durch einen Test prüfst, ist die Arbeit
erst abgeschlossen, wenn der Befund geschrieben ist. Jeder Befund ist ein
eigenes Dokument in `keph:/queue/findings/`, angelegt mit `k_playbook_doc_create`, Sorte
`findings`. Nenne in deiner Antwort den Verweis. Wie ein Befund aussieht und was beim Schreiben
gilt, steht in `k-playbook:/instructions/on-demand/befunde.md`; lies es vor dem ersten Befund
einer Sitzung.

Für Befund-Verweise gilt der Abschnitt „Verweise“. Plan, offene Punkte und Fortschritt eines
laufenden Vorhabens gehören in die Workbench, nicht in einen Befund.

**Ein Fehler, der behoben werden soll, ist kein Befund.** Behebe ihn, wenn er zum Auftrag
gehört. Sonst lege ihn als Task (`/k-task-create`) oder Todo (`k_playbook_todo_add`) an;
ist ein anderes Projekt zuständig, melde ihn mit `/k-feedback` an dessen Collection.
Das gilt auch während eines Tasks und für Verbesserungswünsche. Nenne dem Nutzer jeden Fehler
und wo er jetzt steht. Wissen über den Mechanismus darf zusätzlich ein Befund sein,
ersetzt die Behebung aber nie.

Ist Kephalaion nicht erreichbar, sag das und gib den Befund vollständig in deiner Antwort
wieder.

Nicht festgehalten werden Zwischenschritte, alles, was der Code selbst sagt, und Momentaufnahmen,
die nach ihrem Anlass nichts mehr nützen, etwa der Zustand eines bestimmten Commits oder
Testlaufs. Steckt darin ein bleibender Kern, schreib den Kern.

Am Ende einer Sitzung schließt **/k-danke** die Arbeit ab. Er legt die Befunde der Sitzung
vor, trägt Fehlendes nach, fragt, was aus ihnen werden soll, und prüft, ob die Doku
nachzuziehen ist.
