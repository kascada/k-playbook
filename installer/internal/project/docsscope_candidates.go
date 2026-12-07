package project

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Kandidaten für Skriptorte (Task 211): docs scope meldet Orte, an denen
// Hilfsskripte liegen, rein lokal und nur auf Grundlage der versionierten
// Dateien (git ls-files). Zwei Arten:
//
//   - outside: ein Eintrag der obersten Ebene von project.dir außerhalb von
//     project.repoRoot, der nicht im Scan ist — die einzige Art, die /k-docs
//     als „Nicht im Scan“ zeigt und mit der Aktion include aufnehmen kann.
//   - inside: ein Verzeichnis im Scan mit einem typischen Namen für Skripte;
//     /k-docs-code nimmt diese Liste als Skriptorte eines vollen Laufs.
//
// Ein Kandidat ist nur Information: Abgelehnte werden nicht gespeichert und
// erscheinen beim nächsten Lauf wieder; auch docs.exclude blendet sie nicht
// aus.

// Die Arten eines Kandidaten.
const (
	DocsCandidateOutside = "outside"
	DocsCandidateInside  = "inside"
)

// docsScriptExtensions sind die Endungen einer Skriptdatei.
var docsScriptExtensions = map[string]bool{".sh": true, ".bash": true, ".py": true, ".ts": true, ".js": true, ".mjs": true}

// docsScriptNames sind Dateinamen, die ohne Endung eine Skriptdatei sind.
var docsScriptNames = map[string]bool{"Makefile": true, "justfile": true, "Taskfile.yml": true, "Taskfile.yaml": true}

// docsScriptDirNames sind die Namen eines Verzeichnisses, das als Skriptort
// im Scan (inside) gilt.
var docsScriptDirNames = map[string]bool{"scripts": true, "bin": true, "tools": true, "hack": true, "smoke": true}

// DocsScopeCandidate ist ein Kandidat: Kind outside oder inside, Path ab
// project.dir (ein Verzeichnis endet mit /), Count die Zahl der Skriptdateien
// darin.
type DocsScopeCandidate struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// isDocsScriptFile sagt, ob eine Datei eine Skriptdatei ist: nach Endung,
// Name oder einer Shebang-Zeile am Anfang.
func isDocsScriptFile(full string) bool {
	name := filepath.Base(full)
	if docsScriptNames[name] || docsScriptExtensions[strings.ToLower(filepath.Ext(name))] {
		return true
	}
	file, err := os.Open(full)
	if err != nil {
		return false
	}
	defer file.Close()
	head := make([]byte, 2)
	n, _ := file.Read(head)
	return n == 2 && string(head) == "#!"
}

// gitTrackedFiles nennt die versionierten Dateien unter dir, relativ zu dir;
// ok ist false ohne git oder wenn git nicht antwortet.
func gitTrackedFiles(ctx context.Context, dir string) ([]string, bool) {
	out, code, _ := runGit(ctx, dir, "ls-files", "-z", "--", ".")
	if code != 0 {
		return nil, false
	}
	files := []string{}
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, true
}

// candidates rechnet die Kandidaten beider Arten. problems nennt, warum eine
// Grundlage fehlt.
func (s *docsScope) candidates(ctx context.Context) ([]DocsScopeCandidate, []string) {
	result := []DocsScopeCandidate{}
	var problems []string

	// outside: nur, wenn project.repoRoot unter project.dir liegt und nicht
	// project.dir selbst ist.
	repoRel, inside := relWithin(s.projectReal, s.scanReal)
	if inside && repoRel != "." {
		files, ok := gitTrackedFiles(ctx, s.projectReal)
		if !ok {
			problems = append(problems, "außen: project.dir ist kein git-Arbeitsbaum, keine Kandidaten")
		} else {
			result = append(result, s.outsideCandidates(files, repoRel)...)
		}
	}

	insideFound := map[string]*DocsScopeCandidate{}
	var insideOrder []string
	// seen hält die gezählten Dateien: Eine Wurzel aus docs.include in
	// project.repoRoot liefert dieselben Dateien wie SCAN_ROOT.
	seen := map[string]bool{}
	add := func(full, dir string) {
		if seen[full] {
			return
		}
		seen[full] = true
		if entry, ok := insideFound[dir]; ok {
			entry.Count++
			return
		}
		insideFound[dir] = &DocsScopeCandidate{Kind: DocsCandidateInside, Path: dir, Count: 1}
		insideOrder = append(insideOrder, dir)
	}
	if files, ok := gitTrackedFiles(ctx, s.scanReal); ok {
		for _, file := range files {
			full := filepath.Join(s.scanReal, filepath.FromSlash(file))
			if dir, ok := docsScriptDir(file); ok && s.insideScript(full, file) {
				add(full, s.projectPath(filepath.Join(s.scanReal, filepath.FromSlash(dir))))
			}
		}
	} else {
		problems = append(problems, "innen: project.repoRoot ist kein git-Arbeitsbaum, keine Kandidaten")
	}
	for _, root := range s.includes {
		info, err := os.Stat(root.abs)
		if err != nil || !info.IsDir() {
			continue
		}
		files, ok := gitTrackedFiles(ctx, root.abs)
		if !ok {
			problems = append(problems, fmt.Sprintf("innen: %s liegt in keinem git-Arbeitsbaum, keine Kandidaten darunter", root.entry))
			continue
		}
		for _, file := range files {
			full := filepath.Join(root.abs, filepath.FromSlash(file))
			if dir, ok := docsScriptDir(file); ok && s.insideScript(full, docsProjectPrefix+path.Join(root.rel, file)) {
				add(full, s.projectPath(filepath.Join(root.abs, filepath.FromSlash(dir))))
			}
		}
	}
	sort.Strings(insideOrder)
	for _, dir := range insideOrder {
		result = append(result, *insideFound[dir])
	}
	return result, problems
}

// outsideCandidates zählt die versionierten Skriptdateien des Repos von
// project.dir je Eintrag der obersten Ebene außerhalb von project.repoRoot.
// Ausgelassen werden versteckte und immer ausgeschlossene Pfade, die weiteren
// festen Ausschlüsse und alles unter einer Wurzel aus docs.include; ein
// Eintrag in docs.exclude zählt nicht.
func (s *docsScope) outsideCandidates(files []string, repoRel string) []DocsScopeCandidate {
	counts := map[string]int{}
	var order []string
	for _, file := range files {
		if docsPathUnder(repoRel, file) || docsHiddenPath(file) {
			continue
		}
		full := filepath.Join(s.projectReal, filepath.FromSlash(file))
		if s.alwaysExcludedAbs(full, s.projectReal) {
			continue
		}
		if _, hit := ignoreVerdict(s.further, file, false); hit {
			continue
		}
		if root := s.includeOf(file); root != nil {
			continue
		}
		if !isDocsScriptFile(full) {
			continue
		}
		top, rest, nested := strings.Cut(file, "/")
		if nested && rest != "" {
			top += "/"
		}
		// Ein Eintrag, der project.repoRoot ist oder enthält, ist schon im
		// Scan. Verglichen wird ohne das / am Ende von top.
		if docsPathUnder(strings.TrimSuffix(top, "/"), repoRel) {
			continue
		}
		if counts[top] == 0 {
			order = append(order, top)
		}
		counts[top]++
	}
	sort.Strings(order)
	result := make([]DocsScopeCandidate, 0, len(order))
	for _, top := range order {
		result = append(result, DocsScopeCandidate{Kind: DocsCandidateOutside, Path: top, Count: counts[top]})
	}
	return result
}

// docsScriptDir nennt das oberste Verzeichnis eines Pfads (relativ, mit
// Schrägstrichen), dessen Name in docsScriptDirNames steht, samt dem Teil
// davor; ok ist false ohne ein solches.
func docsScriptDir(file string) (string, bool) {
	parts := strings.Split(file, "/")
	for i := 0; i < len(parts)-1; i++ {
		if docsScriptDirNames[parts[i]] {
			return strings.Join(parts[:i+1], "/"), true
		}
	}
	return "", false
}

// insideScript sagt, ob eine versionierte Datei als Skriptdatei im Scan zählt:
// Sie ist eine Skriptdatei, und check schließt sie nicht aus.
func (s *docsScope) insideScript(full string, raw string) bool {
	if !isDocsScriptFile(full) {
		return false
	}
	return !s.check(raw).Excluded
}

// projectPath nennt ein Verzeichnis ab project.dir mit / am Ende.
func (s *docsScope) projectPath(abs string) string {
	rel, ok := relWithin(s.projectReal, abs)
	if !ok {
		return abs + "/"
	}
	return rel + "/"
}
