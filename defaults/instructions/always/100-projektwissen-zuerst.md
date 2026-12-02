## Projektwissen zuerst

Die maßgebliche Projektdokumentation ist `keph:/docs/`, das Verzeichnis in der Collection
des Projekts; das Briefing nennt es unter `Projektdoku`. Lies sie, bevor du den Code
analysierst. Erst wenn die Dokumentation fehlt, nicht passt oder ein konkreter Fix den
aktuellen Code verlangt, ist eine Code-Recherche nötig.

So findest du, was zur Frage passt:

1. **Konkrete Frage → `search`, mehrere Formulierungen in einem Zug.** Schick mehrere
   Kephalaion-`search`-Aufrufe parallel, einen je Formulierung, statt nacheinander zu suchen:
   - immer eine kurze **englische** Fassung in einfachen Wörtern (die Doku ist englisch; eine
     deutsche Formulierung findet heute fast nichts),
   - jeden Bezeichner, Fehlertext oder Dateinamen **wörtlich** als eigene Formulierung,
   - eine zweite Fassung aus anderem Blickwinkel, etwa das Symptom statt der vermuteten
     Ursache.

   Lieber zwei, drei kurze Formulierungen als eine lange Stichwortkette; keine Suchsyntax.
   `collection` ist `kephalaion.address`, wahlweise `path` wie `docs/manual`. Jeder Treffer
   nennt Dokument, Titel und Abschnitt mit `anchor`. Ist `search` nicht in deiner
   Werkzeugliste, lade es über die Werkzeugsuche, bevor du ausweichst.
2. **Vertiefen → `read`** mit `name` des Treffers und `section` gleich seinem `anchor`; ohne
   `section` das ganze Dokument.
3. **Überblick → `keph:/docs/index.md`** mit `read`, wenn die Frage breit ist („was gibt es zu
   …“) oder auch ein zweiter Durchgang mit anderen Wörtern nichts Passendes findet. Je
   Verzeichnis nennt eine `index.md` Titel und Beschreibung jedes Dokuments darin.

Erzeugtes liegt unter `generated/` (etwa `generated/versions/inventory.md`), Handgeschriebenes
unter `manual/`.

Steht `kephalaion.ok` nicht auf `true`, ist die Projektdoku nicht erreichbar. Sag das,
statt auszuweichen; einen Rückfall auf die Platte gibt es nicht.
