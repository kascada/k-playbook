package project

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// docs.include in K-PLAYBOOK.yaml nennt zusätzliche Wurzeln für den Code-Scan
// der Docs-Erzeuger (Task 211): Dateien oder Verzeichnisse, relativ zu
// project.dir, auch außerhalb von project.repoRoot — etwa die Hilfsskripte
// neben einem Repo-Verzeichnis. Die Liste steht versioniert in der Datei und
// gilt für jeden Rechner; deshalb nur relative Pfade (vgl. Task 144, der die
// absoluten Wurzeln des Inventars entfernt hat). Ein Command liest sie aus
// environment.docs.include und schreibt sie über AddDocsInclude, nie die Datei
// selbst.
//
// Für Pfade außerhalb von project.repoRoot tragen docs.exclude, die Pfade der
// Doku-Aufträge und die Zusatzquellen in hints die Form project:/<pfad> ab
// project.dir. Ein nackter Pfad bliebe mehrdeutig: In einem Projekt mit
// Repo-Unterverzeichnis kann es scripts/ innen und außen geben.

// docsProjectPrefix ist die Form project:/<pfad> für einen Pfad ab
// project.dir.
const docsProjectPrefix = DocSchemeProject + ":/"

// docsIncludeMissingReason steht unter includeProblems für einen gültigen
// Eintrag, den es nicht gibt; er bleibt in der Liste.
const docsIncludeMissingReason = "existiert nicht; bleibt in docs.include, gescannt wird nichts"

// docsGlobChars sind die Zeichen, die einen Pfad zum Muster machen.
const docsGlobChars = "*?["

// checkDocsProjectPattern prüft den Teil hinter project:/ eines Musters in
// docs.exclude. Zurück kommt der Grund, aus dem es verworfen wird, leer, wenn
// es gilt.
func checkDocsProjectPattern(rest string) string {
	slashed := strings.ReplaceAll(rest, `\`, "/")
	switch {
	case strings.TrimSpace(slashed) == "":
		return "project:/ ohne Pfad"
	case strings.HasPrefix(slashed, "/") || filepath.IsAbs(rest) || windowsDrive.MatchString(rest):
		return "absolut hinter project:/; der Pfad gilt relativ zu project.dir"
	}
	if cleaned := path.Clean(slashed); cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		if cleaned == "." {
			return "project:/ ohne Pfad"
		}
		return "führt mit .. aus project.dir heraus"
	}
	return ""
}

// docsProjectPatternRoot ist der feste Anfang eines Musters hinter project:/:
// die Pfadteile bis vor den ersten mit *, ? oder [, ohne / am Ende. Leer, wenn
// schon der erste Teil ein Muster ist.
func docsProjectPatternRoot(rest string) string {
	parts := []string{}
	for _, part := range strings.Split(strings.Trim(strings.ReplaceAll(rest, `\`, "/"), "/"), "/") {
		if part == "" || strings.ContainsAny(part, docsGlobChars) {
			break
		}
		parts = append(parts, part)
	}
	return path.Clean(strings.Join(parts, "/"))
}

// docsPathUnder sagt, ob der Pfad p (relativ, mit Schrägstrichen) gleich root
// ist oder darin liegt.
func docsPathUnder(root, p string) bool {
	return root != "" && root != "." && (p == root || strings.HasPrefix(p, root+"/"))
}

// docsIncludeRootOf nennt die Wurzel aus include (bereinigt), unter der der
// Pfad p ab project.dir liegt; die längste gewinnt. ok ist false ohne
// Treffer.
func docsIncludeRootOf(include []string, p string) (string, bool) {
	best := ""
	for _, entry := range include {
		root := docsIncludeClean(entry)
		if docsPathUnder(root, p) && len(root) > len(best) {
			best = root
		}
	}
	return best, best != ""
}

// docsExcludeIneffective sagt, warum ein gültiges Muster aus docs.exclude
// nicht wirkt: Die Form project:/<pfad> wirkt nur unter einer Wurzel aus
// docs.include. Jedes andere Muster wirkt; dann ist die Antwort leer.
func docsExcludeIneffective(pattern string, include []string) string {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(pattern, "!"), docsProjectPrefix)
	if !ok {
		return ""
	}
	if _, under := docsIncludeRootOf(include, docsProjectPatternRoot(rest)); under {
		return ""
	}
	return "liegt unter keinem Pfad aus docs.include und wirkt nicht; project:/<pfad> gilt nur für eingeschlossene Pfade, " +
		"ein Pfad in project.repo_root steht ohne project:/"
}

// docsExcludeEffective nimmt aus den gültigen Mustern von docs.exclude die,
// die nicht wirken (docsExcludeIneffective), und meldet sie unter problems.
func docsExcludeEffective(valid []string, problems []DocsExcludeProblem, include []string) ([]string, []DocsExcludeProblem) {
	kept := make([]string, 0, len(valid))
	for _, pattern := range valid {
		if reason := docsExcludeIneffective(pattern, include); reason != "" {
			problems = append(problems, DocsExcludeProblem{Pattern: pattern, Reason: reason})
			continue
		}
		kept = append(kept, pattern)
	}
	return kept, problems
}

// docsIncludeClean ist die bereinigte Form eines Eintrags aus docs.include:
// relativ zu project.dir, mit Schrägstrichen, ohne ./ vorn und / hinten. Ein
// vorangestelltes project:/ wird abgenommen — es nennt dieselbe Basis.
func docsIncludeClean(entry string) string {
	text := strings.ReplaceAll(strings.TrimSpace(entry), `\`, "/")
	text = strings.TrimPrefix(text, docsProjectPrefix)
	return path.Clean(text)
}

// checkDocsIncludePath prüft einen Eintrag aus docs.include. repoRoot ist
// project.repo_root, wie die Datei es nennt. Zurück kommt der Grund, aus dem
// er verworfen wird, leer, wenn er gilt. Ob es den Pfad gibt, prüft erst, wer
// project.dir kennt (contextDocs, DocsScope).
func checkDocsIncludePath(entry, repoRoot string) string {
	if strings.ContainsFunc(entry, isDocsExcludeLineBreaker) {
		return "enthält einen Zeilenumbruch oder ein anderes Steuerzeichen; ein Pfad steht in genau einer Zeile"
	}
	body := strings.TrimPrefix(strings.TrimSpace(entry), docsProjectPrefix)
	slashed := strings.ReplaceAll(body, `\`, "/")
	switch {
	case strings.HasPrefix(slashed, "!"):
		return "Wiedereinschluss mit ! gibt es in docs.include nicht; ein Eintrag nennt einen Pfad"
	case strings.HasPrefix(slashed, "/") || filepath.IsAbs(body) || windowsDrive.MatchString(body) ||
		slashed == "~" || strings.HasPrefix(slashed, "~/"):
		return "absolut; Pfade gelten relativ zu project.dir"
	case strings.ContainsAny(slashed, docsGlobChars):
		return "Glob-Muster; docs.include nennt Dateien oder Verzeichnisse"
	}
	cleaned := path.Clean(slashed)
	switch {
	case cleaned == "..", strings.HasPrefix(cleaned, "../"):
		return "führt mit .. aus project.dir heraus"
	case cleaned == ".":
		return "das ganze Projektverzeichnis; docs.include nennt einzelne Pfade"
	}
	parts := strings.Split(cleaned, "/")
	if parts[0] == ProjectDirName {
		return "liegt in /" + ProjectDirName + "/, das nie zum Scan gehört"
	}
	for _, part := range parts {
		if part == "keph-backup" || part == ".git" {
			return "liegt in " + part + "/, das nie zum Scan gehört"
		}
	}
	root := path.Clean(strings.ReplaceAll(strings.TrimSpace(repoRoot), `\`, "/"))
	if root == "" {
		root = "."
	}
	switch {
	case root != "." && cleaned == root:
		return "ist project.repo_root selbst, das ohnehin gescannt wird"
	case root != "." && strings.HasPrefix(root, cleaned+"/"):
		return "enthält project.repo_root; docs.include nennt Pfade daneben oder darin"
	}
	return ""
}

// parseDocsInclude liest docs.include wie parseDocsExclude docs.exclude.
// Doppelte erkennt es an der bereinigten Form (docsIncludeClean).
func parseDocsInclude(content, repoRoot string) ([]string, []DocsExcludeProblem) {
	return parseDocsList(content, "include",
		func(entry string) string { return checkDocsIncludePath(entry, repoRoot) }, docsIncludeClean)
}

// DocsIncludeResult ist die Antwort von AddDocsInclude.
type DocsIncludeResult struct {
	// Config ist der Pfad der geänderten (oder unberührten) Datei.
	Config string `json:"config"`
	// Include ist die gültige Liste danach.
	Include []string `json:"include"`
	// Added sind die Pfade, die neu dazugekommen sind.
	Added []string `json:"added"`
	// Rejected sind die verworfenen Pfade mit Grund; sie stehen nicht in der Datei.
	Rejected []DocsExcludeProblem `json:"rejected"`
	// Missing sind die eingetragenen Pfade, die es unter project.dir nicht
	// gibt — gemeldet, nicht verworfen.
	Missing []string `json:"missing,omitempty"`
	// Changed meldet, ob die Datei geschrieben wurde.
	Changed bool `json:"changed"`
}

// AddDocsInclude trägt Pfade in docs.include von K-PLAYBOOK.yaml ein und legt
// Liste oder Block an, wenn sie fehlen — die Fachlogik hinter `k-playbook docs
// include add` und dem MCP-Werkzeug k_playbook_docs_include_add, gebaut wie
// AddDocsExclude: zeilengenau, Nachbarschlüssel und Kommentare bleiben,
// unsupported bei einer Form, die sich nicht sicher ergänzen lässt. Jeder Pfad
// wird geprüft wie beim Lesen (checkDocsIncludePath); ein verworfener wird
// unter rejected gemeldet, nicht geschrieben. Einen, der in bereinigter Form
// schon dasteht, überspringt es; ist nichts neu, bleibt die Datei byte-gleich.
// Ein gültiger Pfad, den es nicht gibt, wird eingetragen und unter missing
// genannt.
func AddDocsInclude(projectDir string, paths []string) (DocsIncludeResult, error) {
	file := ConfigPath(projectDir)
	result := DocsIncludeResult{Config: file, Added: []string{}, Rejected: []DocsExcludeProblem{}}

	given := false
	for _, entry := range paths {
		given = given || strings.TrimSpace(entry) != ""
	}
	if !given {
		return result, docRefErrorf(DocCodeInvalidInput, "kein Pfad angegeben")
	}

	data, err := os.ReadFile(file)
	if err != nil {
		return result, err
	}
	content := string(data)
	config := parseConfig(content)
	existing := config.DocsInclude

	include := append([]string{}, existing...)
	seen := map[string]bool{}
	for _, entry := range existing {
		seen[docsIncludeClean(entry)] = true
	}
	for _, entry := range paths {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if reason := checkDocsIncludePath(entry, config.RepoRoot); reason != "" {
			result.Rejected = append(result.Rejected, DocsExcludeProblem{Pattern: entry, Reason: reason})
			continue
		}
		cleaned := docsIncludeClean(entry)
		if seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		include = append(include, entry)
		result.Added = append(result.Added, entry)
		if _, err := os.Lstat(filepath.Join(projectDir, filepath.FromSlash(cleaned))); err != nil {
			result.Missing = append(result.Missing, entry)
		}
	}
	result.Include = include
	if len(result.Added) == 0 {
		return result, nil
	}

	updated, err := insertDocsList(content, "include", result.Added)
	if err != nil {
		result.Include = existing
		result.Added = []string{}
		result.Missing = nil
		return result, err
	}
	if err := os.WriteFile(file, []byte(updated), 0o644); err != nil {
		return result, err
	}
	result.Changed = true
	return result, nil
}
