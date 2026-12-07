package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// Der Block docs: in K-PLAYBOOK.yaml hält fest, was die Docs-Erzeuger beim
// Code-Scan auslassen, zusätzlich zu den festen Ausschlüssen ihres
// Command-Texts. Ein Command liest die Liste aus environment.docs.exclude,
// dem Teilabruf environment des Briefings (BuildBriefingEnvironment), und
// schreibt sie über AddDocsExclude — nie die Datei selbst (Task 116). Das
// Kommando context, das sie früher unter context.docs.exclude ausgab, ist
// entfernt.

// DocsExcludeProblem ist ein Eintrag, der nicht in die Liste kommt, samt Grund.
// Dieselbe Form meldet das Lesen (environment.docs.problems) und das Eintragen
// (rejected).
type DocsExcludeProblem struct {
	Pattern string `json:"pattern"`
	Reason  string `json:"reason"`
}

// ContextDocs ist der Abschnitt docs, wie ihn der Teilabruf environment des
// Briefings liefert und der Kontext der Oberfläche trägt (Context.Docs). Beide
// Listen sind nie null: ohne Block ist exclude leer, und es gibt nichts zu
// deuten.
type ContextDocs struct {
	// Exclude sind die Muster aus docs.exclude, die die Prüfung bestanden haben,
	// in der Reihenfolge der Datei und ohne Doppelte. Ein Muster gilt relativ zu
	// project.repoRoot; ein Pfad außerhalb steht als project:/<pfad> ab
	// project.dir und wirkt nur unter einer Wurzel aus Include.
	Exclude []string `json:"exclude"`
	// Problems sind die verworfenen Einträge mit Grund, auch ein
	// project:/-Eintrag, der unter keiner Wurzel aus Include liegt.
	Problems []DocsExcludeProblem `json:"problems"`
	// Include sind die Pfade aus docs.include, die die Prüfung bestanden haben:
	// zusätzliche Wurzeln des Code-Scans, relativ zu project.dir, in der
	// Reihenfolge der Datei und ohne Doppelte (docs_include.go).
	Include []string `json:"include"`
	// IncludeProblems sind die verworfenen Einträge von docs.include mit Grund,
	// dazu die gültigen, die es nicht gibt — diese bleiben in Include.
	IncludeProblems []DocsExcludeProblem `json:"includeProblems"`
}

// contextDocs baut den Abschnitt aus der gelesenen Konfiguration. Nennt der
// Block maintenance: ein gültiges Sicherungsziel unterhalb von
// project.repoRoot, kommt es als verankerter Eintrag relativ zu
// project.repoRoot dazu (maintenanceDocsExclude), gleich ob die Sicherung
// eingeschaltet ist: Der Export ist kein Quelltext, und eine
// Änderung darin löst so auch keinen Doku-Auftrag aus. In docs.exclude der
// Datei wird er nicht geschrieben.
//
// Ein gültiger Eintrag von docs.include, den es unter project.dir nicht gibt,
// bleibt in Include und steht zusätzlich unter IncludeProblems: gemeldet, nicht
// verworfen.
func contextDocs(projectDir string, config Config) ContextDocs {
	docs := ContextDocs{Exclude: []string{}, Problems: []DocsExcludeProblem{},
		Include: []string{}, IncludeProblems: []DocsExcludeProblem{}}
	docs.Exclude = append(docs.Exclude, config.DocsExclude...)
	docs.Problems = append(docs.Problems, config.DocsProblems...)
	docs.Include = append(docs.Include, config.DocsInclude...)
	docs.IncludeProblems = append(docs.IncludeProblems, config.DocsIncludeProblems...)
	if projectDir != "" {
		for _, entry := range config.DocsInclude {
			if _, err := os.Lstat(filepath.Join(projectDir, filepath.FromSlash(docsIncludeClean(entry)))); err != nil {
				docs.IncludeProblems = append(docs.IncludeProblems, DocsExcludeProblem{Pattern: entry, Reason: docsIncludeMissingReason})
			}
		}
	}
	if entry, ok := maintenanceDocsExclude(projectDir, config); ok && !containsString(docs.Exclude, entry) {
		docs.Exclude = append(docs.Exclude, entry)
	}
	return docs
}

// docsBlockComment steht im geschriebenen Block unter docs:, nicht darüber:
// alles über dem Schlüssel liegt außerhalb dessen, was replaceTopLevelBlock
// ersetzt, und sammelte sich mit jedem Eintragen ein weiteres Mal an.
const docsBlockComment = `  # exclude: vom Code-Scan der Docs-Erzeuger ausgenommen, zusätzlich zu den
  # festen Ausschlüssen. Muster wie in .gitignore, relativ zu project.repo_root;
  # außerhalb davon als project:/<pfad> ab project.dir, nur unter einem Pfad
  # aus include. include: zusätzlich gescannte Pfade, relativ zu project.dir.
`

// docsBlockExample ist der Block, wie ihn eine neue Konfiguration trägt: ganz
// als Kommentar, mit Beispiel und ohne Einträge. Ohne Block ändert sich nichts.
const docsBlockExample = `# docs:
#   # exclude: vom Code-Scan der Docs-Erzeuger ausgenommen, zusätzlich zu den
#   # festen Ausschlüssen. Muster wie in .gitignore, relativ zu project.repo_root;
#   # außerhalb davon als project:/<pfad> ab project.dir, nur unter einem Pfad
#   # aus include. Eintragen mit ` + "`k-playbook docs exclude add <muster>…`" + `.
#   # include: zusätzlich gescannte Pfade (Dateien oder Verzeichnisse), relativ
#   # zu project.dir. Eintragen mit ` + "`k-playbook docs include add <pfad>…`" + `.
#   exclude:
#     - docs/
#     - vendor/
#   include:
#     - scripts/
`

// docsBlock rendert den Block mit den Einträgen von exclude in dieser
// Reihenfolge.
func docsBlock(patterns []string) string {
	return docsListBlock("exclude", patterns)
}

// docsListBlock rendert den Block docs: mit genau einer Liste key.
func docsListBlock(key string, patterns []string) string {
	var builder strings.Builder
	builder.WriteString("docs:\n")
	builder.WriteString(docsBlockComment)
	builder.WriteString("  " + key + ":\n")
	for _, pattern := range patterns {
		fmt.Fprintf(&builder, "    - %s\n", docsYAMLScalar(pattern))
	}
	return builder.String()
}

// windowsDrive erkennt einen Pfad wie C:\ oder C:/ — auf Linux kein absoluter
// Pfad für filepath.IsAbs, gemeint ist er trotzdem.
var windowsDrive = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// checkDocsExcludePattern prüft ein Muster gegen project.repo_root als Basis.
// Zurück kommt der Grund, aus dem es verworfen wird, leer, wenn es gilt.
//
// Ein führender Schrägstrich zählt als absolut, obwohl er in einer .gitignore
// das Muster an die Wurzel bindet: Die Liste nennt Pfade im Projekt, und ein
// Pfad wie /home/… soll nicht still als „home/… ab der Wurzel" durchgehen. Ein
// Muster mit Schrägstrich in der Mitte ist in .gitignore ohnehin gebunden.
// Ein vorangestelltes ! (Wiedereinschluss) wird für die Prüfung abgenommen.
//
// Die Form project:/<pfad> nennt ein Muster ab project.dir, für Pfade
// außerhalb von project.repo_root (Task 211). Für sie gilt dasselbe: kein
// absoluter Pfad dahinter, kein .. über project.dir hinaus, nicht leer. Ob sie
// unter einer Wurzel aus docs.include liegt, prüft docsExcludeEffective.
//
// Ein Muster steht in genau einer Zeile: Mit Zeilenumbruch, Wagenrücklauf oder
// einem anderen Steuerzeichen (auch Tabulator und die Unicode-Zeilentrenner)
// wird es verworfen. Roh eingefügt ergäbe ein Zeilenumbruch eine Zeile außerhalb
// des Blocks, und die gelesene Liste wiche von der gemeldeten ab. Beim Lesen
// trifft dieselbe Regel einen Eintrag, der ein solches Zeichen mitten in der
// Zeile oder als Escape in Anführungszeichen trägt.
func checkDocsExcludePattern(pattern string) string {
	if strings.ContainsFunc(pattern, isDocsExcludeLineBreaker) {
		return "enthält einen Zeilenumbruch oder ein anderes Steuerzeichen; ein Muster steht in genau einer Zeile"
	}
	body := strings.TrimPrefix(pattern, "!")
	if rest, ok := strings.CutPrefix(body, docsProjectPrefix); ok {
		return checkDocsProjectPattern(rest)
	}
	slashed := strings.ReplaceAll(body, `\`, "/")
	if strings.HasPrefix(slashed, "/") || filepath.IsAbs(body) || windowsDrive.MatchString(body) ||
		slashed == "~" || strings.HasPrefix(slashed, "~/") {
		return "absolut; Muster gelten relativ zu project.repo_root"
	}
	if cleaned := path.Clean(slashed); cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "führt mit .. aus project.repo_root heraus"
	}
	return ""
}

// isDocsExcludeLineBreaker erkennt ein Zeichen, das in einem Muster nicht
// stehen darf: Steuerzeichen (C0, DEL, C1 samt NEL) und die Unicode-Zeilen-
// und Absatztrenner, die manche YAML-Leser als Zeilenende nehmen.
func isDocsExcludeLineBreaker(r rune) bool {
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
}

// parseDocsExclude liest docs.exclude zeilenweise: nur die Blockliste, je
// Zeile `- <muster>`, tiefer eingerückt als exclude: oder — ebenso gültiges
// YAML — in derselben Spalte wie exclude:. Leere Einträge und Kommentare werden
// übersprungen, Doppelte still zusammengefasst. Die Flussform in einer Zeile
// wird nicht gelesen, sondern als Problem gemeldet — still übergangen sähe sie
// aus wie keine Liste. `exclude: []` ist die leere Liste.
//
// Zurück kommen die gültigen Muster und die verworfenen samt Grund.
func parseDocsExclude(content string) (valid []string, problems []DocsExcludeProblem) {
	return parseDocsList(content, "exclude", checkDocsExcludePattern, func(item string) string { return item })
}

// parseDocsList liest eine Liste key unter docs: so, wie parseDocsExclude es
// für exclude beschreibt. check verwirft einen Eintrag mit Grund; same ist die
// Form, an der Doppelte erkannt werden.
func parseDocsList(content, key string, check func(string) string, same func(string) string) (valid []string, problems []DocsExcludeProblem) {
	valid, problems = []string{}, []DocsExcludeProblem{}
	seen := map[string]bool{}

	inDocs := false
	childIndent := -1
	listIndent := -1
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if isTopLevelYAMLLine(line) {
			key, _, _ := strings.Cut(trimmed, ":")
			inDocs = strings.TrimSpace(key) == "docs"
			childIndent, listIndent = -1, -1
			continue
		}
		if !inDocs {
			continue
		}
		indent := lineIndent(line)

		if listIndent >= 0 {
			// Ein Eintrag ist tiefer eingerückt als exclude: oder steht als
			// `- …` in derselben Spalte (Liste ohne Einrückung).
			if indent > listIndent || (indent == listIndent && isYAMLSeqItem(trimmed)) {
				if strings.HasPrefix(trimmed, "-") {
					item := docsExcludeItem(strings.TrimPrefix(trimmed, "-"))
					if item == "" {
						continue
					}
					if reason := check(item); reason != "" {
						problems = append(problems, DocsExcludeProblem{Pattern: item, Reason: reason})
					} else if !seen[same(item)] {
						seen[same(item)] = true
						valid = append(valid, item)
					}
				}
				continue
			}
			listIndent = -1
		}

		// Kinder von docs: sind die Zeilen mit der Einrückung der ersten.
		if childIndent < 0 {
			childIndent = indent
		}
		if indent != childIndent {
			continue
		}
		name, value, found := strings.Cut(trimmed, ":")
		if !found || strings.TrimSpace(name) != key {
			continue
		}
		value = docsExcludeValue(value)
		switch {
		case value == "":
			listIndent = indent
		case value == "[]":
		default:
			problems = append(problems, DocsExcludeProblem{
				Pattern: value,
				Reason:  "Wert in einer Zeile wird nicht gelesen; je " + docsListItemWord(key) + " eine Zeile `- <" + strings.ToLower(docsListItemWord(key)) + ">` unter " + key + ":",
			})
		}
	}
	return valid, problems
}

// docsExcludeValue ist der Wert hinter `exclude:` ohne Kommentar: leer für die
// Blockliste, `[]` für die leere Flussliste, sonst der Wert in einer Zeile.
func docsExcludeValue(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "#") {
		return ""
	}
	if strings.TrimSpace(strings.SplitN(value, "#", 2)[0]) == "[]" {
		return "[]"
	}
	return value
}

// docsListItemWord nennt, was ein Eintrag der Liste key ist: ein Muster in
// exclude, ein Pfad in include.
func docsListItemWord(key string) string {
	if key == "include" {
		return "Pfad"
	}
	return "Muster"
}

// isYAMLSeqItem erkennt eine Zeile `- …` (oder einen leeren `-`) einer
// Blockliste. Ein Schlüssel wie `-x: y` ist kein Eintrag.
func isYAMLSeqItem(trimmed string) bool {
	return trimmed == "-" || strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "-\t")
}

// docsExcludeItem nimmt einen Listeneintrag ohne Spiegelstrich: Anführungs-
// zeichen ab, ein Kommentar dahinter weg.
func docsExcludeItem(value string) string {
	value = strings.TrimSpace(value)
	switch {
	case strings.HasPrefix(value, `"`):
		var unquoted string
		if err := json.NewDecoder(strings.NewReader(value)).Decode(&unquoted); err == nil {
			return strings.TrimSpace(unquoted)
		}
		return strings.TrimSpace(strings.Trim(value, `"`))
	case strings.HasPrefix(value, "'"):
		var builder strings.Builder
		for index := 1; index < len(value); index++ {
			if value[index] == '\'' {
				if index+1 < len(value) && value[index+1] == '\'' {
					builder.WriteByte('\'')
					index++
					continue
				}
				return strings.TrimSpace(builder.String())
			}
			builder.WriteByte(value[index])
		}
		return strings.TrimSpace(strings.Trim(value, "'"))
	}
	for _, marker := range []string{" #", "\t#"} {
		if index := strings.Index(value, marker); index >= 0 {
			value = value[:index]
		}
	}
	return strings.TrimSpace(value)
}

// DocsExcludeResult ist die Antwort von AddDocsExclude.
type DocsExcludeResult struct {
	// Config ist der Pfad der geänderten (oder unberührten) Datei.
	Config string `json:"config"`
	// Exclude ist die gültige Liste danach.
	Exclude []string `json:"exclude"`
	// Added sind die Muster, die neu dazugekommen sind.
	Added []string `json:"added"`
	// Rejected sind die verworfenen Muster mit Grund; sie stehen nicht in der Datei.
	Rejected []DocsExcludeProblem `json:"rejected"`
	// Changed meldet, ob die Datei geschrieben wurde.
	Changed bool `json:"changed"`
}

// AddDocsExclude trägt Muster in docs.exclude von K-PLAYBOOK.yaml ein und legt
// den Block an, wenn er fehlt — die Fachlogik hinter `k-playbook docs exclude
// add` und dem MCP-Werkzeug k_playbook_docs_exclude_add. Ohne ein nicht leeres
// Muster ist das invalid_input. Jedes Muster wird geprüft wie beim Lesen; ein
// verworfenes wird gemeldet, nicht geschrieben. Ein Muster, das schon in der
// Liste steht, wird übersprungen; ist nichts neu, bleibt die Datei byte-gleich.
//
// Fehlt der Block docs:, hängt replaceTopLevelBlock ihn an. Steht er da, wird
// er nicht neu gerendert: Die neuen Einträge kommen als eigene Zeilen hinter
// den letzten vorhandenen Eintrag der Liste (planDocsListEdit), und jede
// andere Zeile — Nachbarschlüssel wie include:, Kommentare, vorhandene und
// verworfene Einträge — bleibt byte-gleich. Steht docs: oder exclude: in einer
// Form, die sich so nicht sicher ergänzen lässt (etwa die Flussform
// `exclude: [docs/]`), wird nichts geschrieben: Das ist unsupported mit Grund.
//
// Ein Muster der Form project:/<pfad>, das unter keiner Wurzel aus
// docs.include liegt, wirkt nicht und wird wie ein ungültiges unter rejected
// gemeldet (docsExcludeIneffective, Task 211).
func AddDocsExclude(projectDir string, patterns []string) (DocsExcludeResult, error) {
	file := ConfigPath(projectDir)
	result := DocsExcludeResult{Config: file, Added: []string{}, Rejected: []DocsExcludeProblem{}}

	given := false
	for _, pattern := range patterns {
		given = given || strings.TrimSpace(pattern) != ""
	}
	if !given {
		return result, docRefErrorf(DocCodeInvalidInput, "kein Muster angegeben")
	}

	data, err := os.ReadFile(file)
	if err != nil {
		return result, err
	}
	content := string(data)
	existing, _ := parseDocsExclude(content)
	include := parseConfig(content).DocsInclude

	exclude := append([]string{}, existing...)
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		reason := checkDocsExcludePattern(pattern)
		if reason == "" {
			reason = docsExcludeIneffective(pattern, include)
		}
		if reason != "" {
			result.Rejected = append(result.Rejected, DocsExcludeProblem{Pattern: pattern, Reason: reason})
			continue
		}
		if containsString(exclude, pattern) {
			continue
		}
		exclude = append(exclude, pattern)
		result.Added = append(result.Added, pattern)
	}
	result.Exclude = exclude
	if len(result.Added) == 0 {
		return result, nil
	}

	updated, err := insertDocsList(content, "exclude", result.Added)
	if err != nil {
		// Nichts geschrieben: Die Antwort darf nicht so tun, als stünden die
		// Muster jetzt in der Liste.
		result.Exclude = existing
		result.Added = []string{}
		return result, err
	}
	if err := os.WriteFile(file, []byte(updated), 0o644); err != nil {
		return result, err
	}
	result.Changed = true
	return result, nil
}

// docsExcludeEdit sagt, wie insertDocsList die neuen Einträge in einen
// vorhandenen Block docs: setzt, ohne eine andere Zeile anzufassen.
type docsExcludeEdit struct {
	// at ist der Index der Zeile, vor der eingefügt wird.
	at int
	// header ist die Zeile `<key>:`, wenn der Schlüssel neu angelegt wird.
	header string
	// itemIndent ist die Einrückung der neuen Einträge.
	itemIndent int
	// replace ist der Index einer Zeile, die durch replacement ersetzt wird,
	// sonst -1 — nur für `<key>: []`, das zur Blockliste wird.
	replace     int
	replacement string
}

// insertDocsList setzt die Einträge in die Liste docs.<key> ein (exclude oder
// include). Fehlt der Block docs:, legt replaceTopLevelBlock ihn hinten an;
// sonst wird nur eingefügt.
func insertDocsList(content, key string, added []string) (string, error) {
	lines := strings.Split(content, "\n")
	edit, found, err := planDocsListEdit(lines, key)
	if err != nil {
		return "", err
	}
	if !found {
		return replaceTopLevelBlock(content, "docs", docsListBlock(key, added)), nil
	}

	if edit.replace >= 0 {
		lines[edit.replace] = edit.replacement
	}
	// Eine Datei mit CRLF bekommt auch in den neuen Zeilen CRLF.
	eol := ""
	if edit.at > 0 && strings.HasSuffix(lines[edit.at-1], "\r") {
		eol = "\r"
	}
	inserted := []string{}
	if edit.header != "" {
		inserted = append(inserted, edit.header+eol)
	}
	for _, pattern := range added {
		inserted = append(inserted, strings.Repeat(" ", edit.itemIndent)+"- "+docsYAMLScalar(pattern)+eol)
	}
	result := append([]string{}, lines[:edit.at]...)
	result = append(result, inserted...)
	result = append(result, lines[edit.at:]...)
	return strings.Join(result, "\n"), nil
}

// docsListUnsupported ist der Fehler für eine Form, die AddDocsExclude oder
// AddDocsInclude nicht sicher ergänzen kann. Geschrieben wird dann nichts.
func docsListUnsupported(key string, line int, reason string) error {
	return docRefErrorf(DocCodeUnsupported,
		"docs in K-PLAYBOOK.yaml, Zeile %d: %s — nichts eingetragen; je %s eine Zeile `- <%s>` unter "+
			"docs.%s: von Hand umstellen, dann erneut eintragen", line+1, reason, docsListItemWord(key), strings.ToLower(docsListItemWord(key)), key)
}

// planDocsListEdit sucht im Block docs: die Stelle für neue Einträge der Liste
// key, so wie parseDocsList den Block liest. found ist false, wenn der Block
// fehlt. Eine Form, bei der ein Einfügen Inhalt verlöre oder ungültiges YAML
// ergäbe, ist ein Fehler, statt geraten zu werden: docs: mit Wert in der
// Kopfzeile oder als Liste, key: mehrfach, mit Wert in einer Zeile (Flussform,
// außer der leeren `[]`) oder mit Zeilen unter key:, die kein Eintrag
// `- <eintrag>` in einer gemeinsamen Spalte sind.
func planDocsListEdit(lines []string, key string) (docsExcludeEdit, bool, error) {
	unsupported := func(line int, reason string) error { return docsListUnsupported(key, line, reason) }
	edit := docsExcludeEdit{replace: -1}

	start := -1
	for index, line := range lines {
		if !isTopLevelYAMLLine(line) {
			continue
		}
		key, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		if strings.TrimSpace(key) != "docs" {
			continue
		}
		if start >= 0 {
			return edit, true, unsupported(index, "docs: steht mehrfach auf oberster Ebene")
		}
		if value = strings.TrimSpace(value); value != "" && !strings.HasPrefix(value, "#") {
			return edit, true, unsupported(index, fmt.Sprintf("docs: trägt einen Wert in der Kopfzeile (%s)", value))
		}
		start = index
	}
	if start < 0 {
		return edit, false, nil
	}
	end := len(lines)
	for index := start + 1; index < len(lines); index++ {
		if isTopLevelYAMLLine(lines[index]) {
			end = index
			break
		}
	}

	isContent := func(line string) bool {
		trimmed := strings.TrimSpace(line)
		return trimmed != "" && !strings.HasPrefix(trimmed, "#")
	}

	// Kinder von docs: sind die Zeilen mit der Einrückung der ersten.
	childIndent := -1
	lastIndented := start
	exclude := -1
	for index := start + 1; index < end; index++ {
		line := lines[index]
		if strings.TrimSpace(line) != "" && lineIndent(line) > 0 {
			lastIndented = index
		}
		if !isContent(line) {
			continue
		}
		indent := lineIndent(line)
		trimmed := strings.TrimSpace(line)
		if childIndent < 0 {
			childIndent = indent
			if isYAMLSeqItem(trimmed) {
				return edit, true, unsupported(index, "docs: ist eine Liste, keine Zuordnung mit "+key+":")
			}
		}
		if indent != childIndent {
			continue
		}
		name, _, found := strings.Cut(trimmed, ":")
		if !found || strings.TrimSpace(name) != key {
			continue
		}
		if exclude >= 0 {
			return edit, true, unsupported(index, key+": steht mehrfach unter docs:")
		}
		exclude = index
	}

	if exclude < 0 {
		// Kein key: — hinter die letzte eingerückte Zeile des Blocks.
		// Kommentare ohne Einrückung am Ende gehören zu dem, was folgt.
		if childIndent < 0 {
			childIndent = 2
		}
		edit.at = lastIndented + 1
		edit.header = strings.Repeat(" ", childIndent) + key + ":"
		edit.itemIndent = childIndent + 2
		return edit, true, nil
	}

	line := lines[exclude]
	colon := strings.Index(line, ":")
	switch value := docsExcludeValue(line[colon+1:]); value {
	case "":
	case "[]":
		// Die leere Flussliste wird zur Blockliste: `[]` fällt weg, ein
		// Kommentar dahinter bleibt stehen.
		body, crlf := strings.CutSuffix(line, "\r")
		rest := body[colon+1:]
		cut := strings.Index(rest, "[]")
		replacement := body[:colon+1]
		if tail := rest[cut+2:]; strings.TrimSpace(tail) != "" {
			replacement += tail
		}
		if crlf {
			replacement += "\r"
		}
		edit.replace, edit.replacement = exclude, replacement
		edit.at = exclude + 1
		edit.itemIndent = childIndent + 2
		return edit, true, nil
	default:
		return edit, true, unsupported(exclude,
			fmt.Sprintf("%s: trägt einen Wert in einer Zeile (%s), etwa die Flussform, und wird nicht umgeschrieben", key, value))
	}

	// Blockliste: Einträge tiefer als key: oder in derselben Spalte.
	itemIndent := -1
	last := exclude
	for index := exclude + 1; index < end; index++ {
		line := lines[index]
		if !isContent(line) {
			continue
		}
		indent := lineIndent(line)
		trimmed := strings.TrimSpace(line)
		if indent < childIndent || (indent == childIndent && !isYAMLSeqItem(trimmed)) {
			break
		}
		if !isYAMLSeqItem(trimmed) {
			return edit, true, unsupported(index, "unter "+key+": steht eine Zeile, die kein Eintrag `- <"+strings.ToLower(docsListItemWord(key))+">` ist")
		}
		if itemIndent >= 0 && indent != itemIndent {
			return edit, true, unsupported(index, "die Einträge unter "+key+": stehen nicht in einer Spalte")
		}
		itemIndent = indent
		last = index
	}
	if itemIndent < 0 {
		itemIndent = childIndent + 2
	}
	edit.at = last + 1
	edit.itemIndent = itemIndent
	return edit, true, nil
}
