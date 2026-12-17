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

Ein Befund wartet darauf, in die Wissensablage übernommen zu werden, und verschwindet danach.
Verweise deshalb nicht auf ihn, auch nicht in Fortschrittszeilen oder Zusammenfassungen
(Abschnitt „Verweise“). Der Stand eines laufenden Vorhabens, also Plan, offene Punkte
und Fortschritt, ist kein Befund; er gehört in die Workbench (Abschnitt „Die Workbench“).

**Ein Fehler, der behoben werden soll, ist kein Befund.** Befunde werden gelesen, nicht
abgearbeitet; ein Fehler darin bleibt liegen. Für jeden Fehler stellst du sicher, dass er
behoben wird: Gehört er zu deinem Auftrag, behebst du ihn. Sonst legst du ihn dort an, wo er
abgearbeitet wird — als Task (`/k-task-create`) oder Todo (`k_playbook_todo_add`), und muss
ihn ein anderes Projekt beheben, etwa k-playbook oder Kephalaion, als Meldung (`/k-feedback`)
an dessen Collection.
Das gilt auch, wenn du einen Task ausführst und der Fehler außerhalb seines Auftrags liegt,
und ebenso für Verbesserungswünsche. Nenne dem Nutzer jeden Fehler und wo er jetzt steht. Was
du dabei über den Mechanismus lernst, darf zusätzlich ein Befund sein; er ersetzt die
Behebung nie.

Halte knapp fest, sobald etwas belegt ist. Ausführlicher wird es, sobald ein Problem erkannt
und gelöst ist; dann gehört auch dazu, welche Wege du ausgeschlossen hast. Jeder Befund nennt
Befund, Beleg (`pfad:zeile` oder Testausgabe) und Sicherheit (bestaetigt, unbestaetigt oder
widerlegt). Ist Kephalaion nicht erreichbar, sag das und gib den Befund vollständig in deiner
Antwort wieder.

Nicht festgehalten werden Zwischenschritte, alles, was der Code selbst sagt, Fehler, die
behoben werden sollen, und Momentaufnahmen, die nach ihrem Anlass nichts mehr nützen, etwa der Zustand eines
bestimmten Commits oder Testlaufs. Steckt darin ein bleibender Kern, schreib den Kern.

Am Ende einer Sitzung schließt **/k-danke** die Arbeit ab. Er legt die Befunde der Sitzung
vor, trägt Fehlendes nach, fragt, was aus ihnen werden soll, und prüft, ob die Doku
nachzuziehen ist.
