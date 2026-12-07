package project

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Der Scope der Docs-Erzeuger, die den Code durchsuchen (/k-docs-code und
// /k-docs-tools), als Rechnung im Programm (Task 179): k-playbook docs scope.
// Die Regeln stehen in k-playbook:/commands/_docs/scope.md;
// das Programm entscheidet nur, was sich rechnen lässt. Ob ein anderer Stand
// beschrieben wird und was der Nutzer im Preflight ergänzt, bleibt bei der
// Sitzung. Der Scope liest nur lokal (K-PLAYBOOK.yaml, git, Dateisystem) und
// braucht keine Kephalaion-Anbindung.

// docsScopeAlways sind die Verzeichnisse, die nie zum Scan gehören, so wie
// die Ausgabe sie nennt: .k-playbook/ nur direkt unter dem Projektverzeichnis
// (daher der Anker), keph-backup/ und .git/ auf jeder Ebene. Gerechnet wird
// nicht mit diesen Mustern, sondern mit alwaysExcludedAbs und
// alwaysExcludedRel.
var docsScopeAlways = []string{"/.k-playbook/", "keph-backup/", ".git/"}

// docsScopeFurther sind die weiteren Ausschlüsse ohne Rückfrage; sie gelten
// auf jeder Ebene.
var docsScopeFurther = []string{
	"venv/", "env/", "node_modules/", "dist/", "build/", "target/", "_bases/", "__pycache__/",
	"coverage/", "htmlcov/", "tests/fixtures/", "**/*.min.js", "**/*.lock", "**/*.bundle.*",
}

// docsScopeMaxGitignores begrenzt, wie viele .gitignore der Scope einsammelt.
const docsScopeMaxGitignores = 200

// DocsScopeStand ist der Stand von SCAN_ROOT: Branch, Commit und ob
// `git status --porcelain` leer ist. Git ist false, wenn SCAN_ROOT kein
// git-Arbeitsbaum ist oder git nicht antwortet; Message sagt dann warum.
type DocsScopeStand struct {
	Git     bool   `json:"git"`
	Branch  string `json:"branch,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Clean   bool   `json:"clean"`
	Message string `json:"message,omitempty"`
}

// DocsScopeExtra ist der zusätzliche Pfad EXTRA_PATH samt Prüfung. Path ist
// der Pfad ab Projektverzeichnis, Abs der absolute.
type DocsScopeExtra struct {
	Path           string `json:"path"`
	Abs            string `json:"abs"`
	Exists         bool   `json:"exists"`
	InProject      bool   `json:"inProject"`
	AlwaysExcluded bool   `json:"alwaysExcluded"`
}

// DocsScopeHidden sagt, ob versteckte Pfade ausgeschlossen sind, und nennt
// die Ausnahmen aus dem Argument.
type DocsScopeHidden struct {
	Excluded bool     `json:"excluded"`
	Excepted []string `json:"excepted,omitempty"`
}

// DocsScopeIgnoreFile sind die Muster einer .gitignore; File ist ihr Pfad ab
// SCAN_ROOT, außerhalb von project.repoRoot (unter oder über einer Wurzel aus
// docs.include) als project:/<pfad> ab project.dir.
type DocsScopeIgnoreFile struct {
	File     string   `json:"file"`
	Patterns []string `json:"patterns"`
}

// DocsScopeExclude sind die wirksamen Ausschlüsse nach Herkunft.
type DocsScopeExclude struct {
	Always    []string              `json:"always"`
	Hidden    DocsScopeHidden       `json:"hidden"`
	Further   []string              `json:"further"`
	Gitignore []DocsScopeIgnoreFile `json:"gitignore"`
	Config    []string              `json:"config"`
	Rejected  []DocsExcludeProblem  `json:"rejected"`
}

// DocsScopeCheck ist das Ergebnis von --check für einen Pfad: Exists, ob es
// ihn gibt, Excluded, ob er ausgeschlossen ist, Reason die Herkunft (always,
// hidden, further, gitignore, config) und By das Muster oder der Name, der
// ihn trifft. Suggest ist der berichtigte Pfad, wenn es den Pfad nur deshalb
// nicht gibt, weil das Repo-Verzeichnis ein zweites Mal vorangestellt ist
// (docsRepoPrefixFix, Task 193).
type DocsScopeCheck struct {
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Suggest  string `json:"suggest,omitempty"`
	Excluded bool   `json:"excluded"`
	Reason   string `json:"reason,omitempty"`
	By       string `json:"by,omitempty"`
}

// DocsScopeIncludeRepo ist das Repo einer Wurzel aus docs.include, die nicht
// im Repo von SCAN_ROOT liegt: Root ist seine Wurzel (absolut), dazu Branch,
// Commit und ob `git status --porcelain` dort leer ist — nur zur Anzeige.
// Beschrieben wird unter einer solchen Wurzel immer der Arbeitsbaum.
type DocsScopeIncludeRepo struct {
	Root    string `json:"root"`
	Branch  string `json:"branch,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Clean   bool   `json:"clean"`
	Message string `json:"message,omitempty"`
}

// DocsScopeInclude ist eine Wurzel aus docs.include (Task 211): Path wie in
// der Datei (relativ zu project.dir), Abs der absolute Pfad, Exists, ob es
// ihn gibt, InRepoRoot, ob er in project.repoRoot liegt. Problems nennt, was
// an der Wurzel nicht stimmt — sie fehlt, ein Ausschluss trifft sie selbst,
// oder sie liegt ohnehin im Scan. Repo ist gesetzt, wenn sie in einem anderen
// Repo liegt als SCAN_ROOT.
type DocsScopeInclude struct {
	Path       string                `json:"path"`
	Abs        string                `json:"abs"`
	Exists     bool                  `json:"exists"`
	InRepoRoot bool                  `json:"inRepoRoot"`
	Problems   []string              `json:"problems,omitempty"`
	Repo       *DocsScopeIncludeRepo `json:"repo,omitempty"`
}

// DocsScopeResult ist die Antwort von docs scope.
type DocsScopeResult struct {
	ScanRoot   string          `json:"scanRoot"`
	ProjectDir string          `json:"projectDir"`
	Stand      DocsScopeStand  `json:"stand"`
	Extra      *DocsScopeExtra `json:"extra,omitempty"`
	// Include sind die Wurzeln aus docs.include, zusätzlich zu SCAN_ROOT im
	// Scan; leer ohne Einträge.
	Include []DocsScopeInclude `json:"include"`
	// Candidates sind die Kandidaten für Skriptorte (docsscope_candidates.go):
	// outside außerhalb des Scans, inside im Scan; leer ohne. CandidateProblems
	// nennt, warum eine Grundlage fehlt (kein git).
	Candidates        []DocsScopeCandidate `json:"candidates"`
	CandidateProblems []string             `json:"candidateProblems,omitempty"`
	Exclude           DocsScopeExclude     `json:"exclude"`
	Checks            []DocsScopeCheck     `json:"checks,omitempty"`
	// GitignoreTruncated ist die Zahl der .gitignore-Dateien, die nicht
	// gelesen wurden, weil docsScopeMaxGitignores gegriffen hat; 0 und dann
	// nicht gesetzt, wenn alle gelesen sind.
	GitignoreTruncated int `json:"gitignoreTruncated,omitempty"`
}

// DocsScopeOptions sind die Eingaben: ExtraPath ergänzt den Scope um genau
// einen Pfad, Check nennt Pfade, für die gemeldet wird, ob sie ausgeschlossen
// sind (relativ zu SCAN_ROOT, absolut oder als project:/<pfad> ab
// project.dir).
type DocsScopeOptions struct {
	ExtraPath string
	Check     []string
}

type docsScope struct {
	projectDir string
	scanRoot   string
	// projectReal und scanReal sind project.dir und SCAN_ROOT mit
	// ausgewerteten Symlinks — die Basis, an der Pfade verglichen werden.
	projectReal string
	scanReal    string
	further     []ignoreRule
	config      []ignoreRule
	// projectRules sind die Einträge von docs.exclude der Form project:/<pfad>,
	// verankert an project.dir; sie gelten unter den Wurzeln aus docs.include.
	projectRules []ignoreRule
	ignores      []docsScopeIgnores
	includes     []*docsScopeRoot
	extraRel     string // ab SCAN_ROOT, leer ohne EXTRA_PATH

	// loaded sind die schon gelesenen .gitignore (absolut), gitignoreFiles die
	// gemeldeten in der Reihenfolge des Lesens, truncated die nicht gelesenen.
	loaded         map[string]*docsScopeIgnores
	gitignoreFiles []DocsScopeIgnoreFile
	listed         map[string]bool
	truncated      int
}

// docsScopeIgnores sind die Regeln einer .gitignore: dir ist ihr Verzeichnis
// (absolut, ausgewertet), file ihr Name, wie ihn die Ausgabe nennt.
type docsScopeIgnores struct {
	dir   string
	file  string
	rules []ignoreRule
}

// docsScopeRoot ist eine Wurzel aus docs.include im Scope: rel ab
// project.dir, abs ausgewertet; top ist das Verzeichnis, ab dem die
// .gitignore der Wurzel gelten (die Wurzel ihres Repos, höchstens
// project.dir), ignores sind diese .gitignore, die oberste zuerst.
type docsScopeRoot struct {
	entry   string
	rel     string
	abs     string
	exists  bool
	top     string
	ignores []docsScopeIgnores
}

// DocsScope rechnet den Scope aus K-PLAYBOOK.yaml, dem Stand von git und dem
// Dateisystem.
func DocsScope(ctx context.Context, projectDir string, opts DocsScopeOptions) (DocsScopeResult, error) {
	config, err := ReadConfig(projectDir)
	if err != nil {
		return DocsScopeResult{}, docRefErrorf(DocCodeInvalidInput, "K-PLAYBOOK.yaml nicht lesbar: %v", err)
	}
	scanRoot := RepoRootDir(projectDir, config)
	docs := contextDocs(projectDir, config)
	result := DocsScopeResult{ScanRoot: scanRoot, ProjectDir: projectDir, Include: []DocsScopeInclude{}}
	result.Stand = docsScopeStand(ctx, scanRoot)

	scope := &docsScope{projectDir: projectDir, scanRoot: scanRoot,
		projectReal: evalSymlinksOr(projectDir), scanReal: evalSymlinksOr(scanRoot),
		loaded: map[string]*docsScopeIgnores{}, listed: map[string]bool{}}
	scope.further = compileIgnoreRules(docsScopeFurther, true)
	var plain, anchored []string
	for _, pattern := range docs.Exclude {
		negate := strings.HasPrefix(pattern, "!")
		if rest, ok := strings.CutPrefix(strings.TrimPrefix(pattern, "!"), docsProjectPrefix); ok {
			anchored = append(anchored, map[bool]string{true: "!", false: ""}[negate]+"/"+strings.TrimPrefix(rest, "/"))
			continue
		}
		plain = append(plain, pattern)
	}
	scope.config = compileIgnoreRules(plain, false)
	scope.projectRules = compileIgnoreRules(anchored, false)

	if strings.TrimSpace(opts.ExtraPath) != "" {
		extra, err := scope.extra(opts.ExtraPath)
		if err != nil {
			return DocsScopeResult{}, err
		}
		result.Extra = &extra
	}

	result.Exclude = DocsScopeExclude{
		Always:   append([]string{}, docsScopeAlways...),
		Hidden:   DocsScopeHidden{Excluded: true},
		Further:  append([]string{}, docsScopeFurther...),
		Config:   append([]string{}, docs.Exclude...),
		Rejected: append([]DocsExcludeProblem{}, docs.Problems...),
	}
	if scope.extraRel != "" && docsHiddenPath(scope.extraRel) {
		result.Exclude.Hidden.Excepted = []string{scope.extraRel}
	}
	scope.collectGitignores()

	scanTop := gitTopLevel(ctx, scope.scanReal)
	for _, entry := range docs.Include {
		scope.includes = append(scope.includes, scope.includeRoot(ctx, entry))
	}
	for _, root := range scope.includes {
		include := DocsScopeInclude{Path: root.entry, Abs: root.abs, Exists: root.exists}
		_, include.InRepoRoot = relWithin(scope.scanReal, root.abs)
		if !root.exists {
			include.Problems = append(include.Problems, "fehlt")
		} else {
			if top := gitTopLevel(ctx, root.gitDir()); top != "" && top != scanTop {
				stand := docsScopeStand(ctx, top)
				include.Repo = &DocsScopeIncludeRepo{Root: top, Branch: stand.Branch, Commit: stand.Commit, Clean: stand.Clean, Message: stand.Message}
			}
			if check := scope.check(docsProjectPrefix + root.rel); check.Excluded {
				include.Problems = append(include.Problems, fmt.Sprintf("selbst ausgeschlossen (%s: %s) — kommt nicht in den Scan", check.Reason, check.By))
			} else if relScan, in := relWithin(scope.scanReal, root.abs); in && !docsHiddenPath(relScan) {
				include.Problems = append(include.Problems, "liegt in project.repoRoot und ist ohnehin im Scan")
			}
		}
		if docsHiddenPath(root.rel) {
			result.Exclude.Hidden.Excepted = append(result.Exclude.Hidden.Excepted, scope.displayPath(root.abs))
		}
		result.Include = append(result.Include, include)
	}
	result.Candidates, result.CandidateProblems = scope.candidates(ctx)
	result.GitignoreTruncated = scope.truncated
	result.Exclude.Gitignore = append(make([]DocsScopeIgnoreFile, 0, len(scope.gitignoreFiles)), scope.gitignoreFiles...)

	for _, raw := range opts.Check {
		result.Checks = append(result.Checks, scope.check(raw))
	}
	return result, nil
}

// evalSymlinksOr wertet Symlinks aus; geht das nicht, bleibt der Pfad.
func evalSymlinksOr(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return filepath.Clean(p)
}

// relWithin nennt den Pfad abs ab base mit Schrägstrichen; ok ist false, wenn
// er nicht darin liegt. Liegt er auf base selbst, ist rel ".".
func relWithin(base, abs string) (string, bool) {
	rel, err := filepath.Rel(base, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// gitTopLevel ist die Wurzel des git-Repos, in dem dir liegt, mit
// ausgewerteten Symlinks; leer ohne git.
func gitTopLevel(ctx context.Context, dir string) string {
	out, code, _ := runGit(ctx, dir, "rev-parse", "--show-toplevel")
	if code != 0 || strings.TrimSpace(out) == "" {
		return ""
	}
	return evalSymlinksOr(strings.TrimSpace(out))
}

// gitDir ist das Verzeichnis, in dem git für die Wurzel gefragt wird: sie
// selbst, bei einer Datei ihr Verzeichnis.
func (r *docsScopeRoot) gitDir() string {
	if info, err := os.Stat(r.abs); err == nil && !info.IsDir() {
		return filepath.Dir(r.abs)
	}
	return r.abs
}

// displayPath nennt einen absoluten Pfad, wie die Ausgabe ihn zeigt: ab
// SCAN_ROOT, außerhalb davon als project:/<pfad> ab project.dir.
func (s *docsScope) displayPath(abs string) string {
	if rel, ok := relWithin(s.scanReal, abs); ok {
		return rel
	}
	if rel, ok := relWithin(s.projectReal, abs); ok {
		return docsProjectPrefix + rel
	}
	return abs
}

// includeRoot bereitet eine Wurzel aus docs.include vor: ausgewerteter Pfad,
// ihr Repo und die .gitignore, die für sie gelten — die unter ihr und die von
// ihr aufwärts bis zur Wurzel ihres Repos, höchstens bis project.dir; ohne git
// bis project.dir.
func (s *docsScope) includeRoot(ctx context.Context, entry string) *docsScopeRoot {
	rel := docsIncludeClean(entry)
	root := &docsScopeRoot{entry: entry, rel: rel, abs: filepath.Join(s.projectReal, filepath.FromSlash(rel)), top: s.projectReal}
	info, err := os.Lstat(root.abs)
	if err != nil {
		return root
	}
	root.exists = true
	if top := gitTopLevel(ctx, root.gitDir()); top != "" {
		if _, inside := relWithin(s.projectReal, top); inside {
			root.top = top
		}
	}
	// Aufwärts: vom Verzeichnis über der Wurzel bis top, die oberste zuerst.
	var upward []string
	for dir := filepath.Dir(root.abs); ; dir = filepath.Dir(dir) {
		if _, inside := relWithin(root.top, dir); !inside {
			break
		}
		upward = append([]string{dir}, upward...)
		if dir == root.top {
			break
		}
	}
	for _, dir := range upward {
		if ignores, ok := s.loadGitignore(filepath.Join(dir, ".gitignore")); ok {
			root.ignores = append(root.ignores, *ignores)
		}
	}
	if info.IsDir() {
		root.ignores = append(root.ignores, s.walkGitignores(root.abs, func(dir string) string {
			rel, _ := relWithin(s.projectReal, dir)
			return rel
		})...)
	}
	return root
}

// loadGitignore liest eine .gitignore einmal, zählt sie gegen
// docsScopeMaxGitignores und meldet sie unter exclude.gitignore. ok ist false,
// wenn es sie nicht gibt, sie keine Muster trägt oder die Grenze greift.
func (s *docsScope) loadGitignore(full string) (*docsScopeIgnores, bool) {
	if ignores, seen := s.loaded[full]; seen {
		return ignores, ignores != nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, false
	}
	patterns := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	if len(patterns) == 0 {
		s.loaded[full] = nil
		return nil, false
	}
	if len(s.gitignoreFiles) >= docsScopeMaxGitignores {
		s.truncated++
		s.loaded[full] = nil
		return nil, false
	}
	ignores := &docsScopeIgnores{dir: filepath.Dir(full), file: s.displayPath(full), rules: compileIgnoreRules(patterns, false)}
	s.loaded[full] = ignores
	if !s.listed[ignores.file] {
		s.listed[ignores.file] = true
		s.gitignoreFiles = append(s.gitignoreFiles, DocsScopeIgnoreFile{File: ignores.file, Patterns: patterns})
	}
	return ignores, true
}

// collectGitignores sammelt die .gitignore unter SCAN_ROOT, die Wurzel
// zuerst. Verzeichnisse, die ohnehin ausgeschlossen sind (alwaysExcludedRel),
// und versteckte werden nicht betreten.
func (s *docsScope) collectGitignores() {
	s.ignores = s.walkGitignores(s.scanReal, func(dir string) string {
		rel, _ := relWithin(s.scanReal, dir)
		return rel
	})
	// Bis hier stehen nur die .gitignore unter SCAN_ROOT in der Liste; die
	// der Wurzeln aus docs.include kommen danach dazu.
	sort.SliceStable(s.gitignoreFiles, func(i, j int) bool {
		return strings.Count(s.gitignoreFiles[i].File, "/") < strings.Count(s.gitignoreFiles[j].File, "/")
	})
}

// walkGitignores sammelt die .gitignore unter start, die oberste zuerst.
// Verzeichnisse unter start, die immer ausgeschlossen, versteckt oder von den
// weiteren festen Ausschlüssen getroffen sind, werden nicht betreten; für
// diese gilt der Pfad, den furtherRel nennt.
func (s *docsScope) walkGitignores(start string, furtherRel func(dir string) string) []docsScopeIgnores {
	var found []docsScopeIgnores
	filepath.WalkDir(start, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(start, full)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if rel == "." {
				return nil
			}
			if s.alwaysExcludedRel(full, rel) {
				return filepath.SkipDir
			}
			if strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			if _, ok := ignoreVerdict(s.further, furtherRel(full), true); ok {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() != ".gitignore" {
			return nil
		}
		if ignores, ok := s.loadGitignore(full); ok {
			found = append(found, *ignores)
		}
		return nil
	})
	depth := func(dir string) int { return strings.Count(filepath.ToSlash(dir), "/") }
	sort.SliceStable(found, func(i, j int) bool { return depth(found[i].dir) < depth(found[j].dir) })
	return found
}

// includeOf nennt die Wurzel aus docs.include, unter der ein Pfad (ab
// project.dir) liegt; die längste gewinnt.
func (s *docsScope) includeOf(relProject string) *docsScopeRoot {
	var best *docsScopeRoot
	for _, root := range s.includes {
		if root.exists && docsPathUnder(root.rel, relProject) && (best == nil || len(root.rel) > len(best.rel)) {
			best = root
		}
	}
	return best
}

// check meldet, ob ein Pfad ausgeschlossen ist und warum. Relativ gilt der
// Pfad ab SCAN_ROOT, als project:/<pfad> ab project.dir. Ein Pfad unter einer
// Wurzel aus docs.include ist im Scan, auch außerhalb von SCAN_ROOT; für ihn
// gelten dieselben Ausschlüsse, versteckt aber nur unterhalb der Wurzel, die
// .gitignore der Wurzel und aus docs.exclude die Form project:/<pfad>.
func (s *docsScope) check(raw string) DocsScopeCheck {
	item := DocsScopeCheck{Path: raw}
	rest, projectForm := strings.CutPrefix(strings.TrimSpace(raw), docsProjectPrefix)
	abs := raw
	switch {
	case projectForm:
		abs = filepath.Join(s.projectReal, filepath.FromSlash(rest))
	case !filepath.IsAbs(abs):
		abs = filepath.Join(s.scanRoot, abs)
	}
	abs = evalSymlinksOr(filepath.Clean(abs))
	isDir := strings.HasSuffix(raw, "/")
	exists := false
	if info, err := os.Stat(abs); err == nil {
		isDir, exists = info.IsDir(), true
	}
	item.Exists = exists
	// Einen Pfad, den es nicht gibt, kann niemand als Datei oder Verzeichnis
	// belegen: Er gilt als Verzeichnis, wenn ihn ein Muster nur für
	// Verzeichnisse trifft.
	if !exists {
		isDir = true
	}
	var root *docsScopeRoot
	relProject, inProject := relWithin(s.projectReal, abs)
	if inProject {
		root = s.includeOf(relProject)
	}
	rel, inScan := relWithin(s.scanReal, abs)
	if !inScan && root == nil {
		item.Excluded, item.Reason, item.By = true, "outside", "liegt außerhalb von "+s.scanRoot
		if inProject {
			item.By += " und unter keinem Pfad aus docs.include"
		}
		return item
	}
	if inScan && rel == "." {
		return item
	}
	if !exists && inScan && !projectForm {
		if fixed, ok := docsRepoPrefixFix(s.scanRoot, rel); ok {
			item.Suggest = fixed
		}
	}
	if s.alwaysExcludedAbs(abs, s.projectDir) || (inProject && s.alwaysExcludedAbs(abs, s.projectReal)) {
		item.Excluded, item.Reason = true, "always"
		item.By = docsScopeAlwaysName(abs, s.projectReal)
		return item
	}
	if root != nil {
		below := strings.TrimPrefix(strings.TrimPrefix(relProject, root.rel), "/")
		if docsHiddenPath(below) {
			item.Excluded, item.Reason, item.By = true, "hidden", "."
			return item
		}
		furtherRel := relProject
		if inScan {
			furtherRel = rel
		}
		if hit, ok := ignoreVerdict(s.further, furtherRel, isDir); ok {
			item.Excluded, item.Reason, item.By = true, "further", hit.source
			return item
		}
		if file, hit, ok := gitignoreVerdict(root.ignores, root.top, abs, isDir); ok {
			item.Excluded, item.Reason, item.By = true, "gitignore", file+": "+hit.source
			return item
		}
		if inScan {
			if hit, ok := ignoreVerdict(s.config, rel, isDir); ok {
				item.Excluded, item.Reason, item.By = true, "config", hit.source
				return item
			}
		}
		if hit, ok := ignoreVerdict(s.projectRules, relProject, isDir); ok {
			item.Excluded, item.Reason, item.By = true, "config", docsProjectPrefix+strings.TrimPrefix(strings.TrimPrefix(hit.source, "!"), "/")
		}
		return item
	}
	explicit := s.extraRel != "" && (rel == s.extraRel || strings.HasPrefix(rel, s.extraRel+"/"))
	if !explicit {
		if docsHiddenPath(rel) {
			item.Excluded, item.Reason, item.By = true, "hidden", "."
			return item
		}
	} else if strings.Contains("/"+rel+"/", "/.git/") {
		item.Excluded, item.Reason, item.By = true, "always", ".git/"
		return item
	}
	if hit, ok := ignoreVerdict(s.further, rel, isDir); ok {
		item.Excluded, item.Reason, item.By = true, "further", hit.source
		return item
	}
	if file, hit, ok := gitignoreVerdict(s.ignores, s.scanReal, abs, isDir); ok {
		item.Excluded, item.Reason, item.By = true, "gitignore", file+": "+hit.source
		return item
	}
	if !explicit {
		if hit, ok := ignoreVerdict(s.config, rel, isDir); ok {
			item.Excluded, item.Reason, item.By = true, "config", hit.source
		}
	}
	return item
}

// docsScopeAlwaysName nennt, welches immer ausgeschlossene Verzeichnis einen
// Pfad trifft, in der Schreibweise von docsScopeAlways.
func docsScopeAlwaysName(abs string, projectDir string) string {
	dir := filepath.Join(projectDir, ProjectDirName)
	if abs == dir || strings.HasPrefix(abs, dir+string(filepath.Separator)) {
		return "/" + ProjectDirName + "/"
	}
	for _, part := range strings.Split(filepath.ToSlash(abs), "/") {
		if part == "keph-backup" {
			return "keph-backup/"
		}
	}
	return ".git/"
}

// gitignoreVerdict wertet .gitignore für einen Pfad aus: Gegangen wird von
// top abwärts Pfadteil für Pfadteil; je Ebene gilt jede Datei, deren
// Verzeichnis über dem Pfadteil liegt, mit dem Pfad ab ihrem Verzeichnis, die
// tiefere zuletzt.
func gitignoreVerdict(ignores []docsScopeIgnores, top string, abs string, isDir bool) (string, ignoreRule, bool) {
	rel, ok := relWithin(top, abs)
	if !ok || rel == "." {
		return "", ignoreRule{}, false
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		prefix := filepath.Join(top, filepath.FromSlash(strings.Join(parts[:i+1], "/")))
		dir := i < len(parts)-1 || isDir
		var hit ignoreRule
		file := ""
		excluded := false
		for _, entry := range ignores {
			below, ok := relWithin(entry.dir, prefix)
			if !ok || below == "." {
				continue
			}
			for _, rule := range entry.rules {
				if rule.dirOnly && !dir {
					continue
				}
				if rule.re.MatchString(below) {
					excluded = !rule.negate
					hit, file = rule, entry.file
				}
			}
		}
		if excluded {
			return file, hit, true
		}
	}
	return "", ignoreRule{}, false
}

// docsScopeStand liest Branch, Commit und Sauberkeit von SCAN_ROOT.
func docsScopeStand(ctx context.Context, scanRoot string) DocsScopeStand {
	stand := DocsScopeStand{}
	branch, code, reason := runGit(ctx, scanRoot, "rev-parse", "--abbrev-ref", "HEAD")
	if code != 0 {
		stand.Message = "kein git-Arbeitsbaum oder git antwortet nicht"
		if reason != "" {
			stand.Message += ": " + reason
		}
		return stand
	}
	stand.Git = true
	stand.Branch = strings.TrimSpace(branch)
	if commit, code, _ := runGit(ctx, scanRoot, "log", "-1", "--format=%h"); code == 0 {
		stand.Commit = strings.TrimSpace(commit)
	}
	if status, code, reason := runGit(ctx, scanRoot, "status", "--porcelain"); code == 0 {
		stand.Clean = strings.TrimSpace(status) == ""
	} else if reason != "" {
		stand.Message = "git status: " + reason
	}
	return stand
}

// extra prüft EXTRA_PATH: Er muss existieren, innerhalb des
// Projektverzeichnisses liegen und nicht in einem immer ausgeschlossenen
// Verzeichnis. Relativ gilt er ab dem Projektverzeichnis.
func (s *docsScope) extra(arg string) (DocsScopeExtra, error) {
	abs := arg
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(s.projectDir, abs)
	}
	abs = filepath.Clean(abs)
	extra := DocsScopeExtra{Abs: abs}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		extra.Exists = true
		abs = resolved
	}
	root := s.projectDir
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	rel, err := filepath.Rel(root, abs)
	extra.InProject = err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
	if extra.InProject {
		extra.Path = filepath.ToSlash(rel)
	}
	switch {
	case !extra.InProject:
		return extra, docRefErrorf(DocCodeInvalidInput,
			"%s liegt außerhalb von %s — ein anderes Projekt wird dort dokumentiert, nicht von hier", arg, s.projectDir)
	case !extra.Exists:
		return extra, docRefErrorf(DocCodeInvalidInput, "%s existiert nicht", extra.Abs)
	}
	if s.alwaysExcludedAbs(abs, root) {
		extra.AlwaysExcluded = true
		return extra, docRefErrorf(DocCodeInvalidInput,
			"%s liegt in einem Verzeichnis, das nie zum Scan gehört (%s)", arg, strings.Join(docsScopeAlways, ", "))
	}
	if scanRel, err := filepath.Rel(s.scanRoot, abs); err == nil && !strings.HasPrefix(scanRel, "..") {
		s.extraRel = filepath.ToSlash(scanRel)
		if s.extraRel == "." {
			s.extraRel = ""
		}
	}
	return extra, nil
}

// alwaysExcludedAbs prüft einen absoluten Pfad gegen die immer
// ausgeschlossenen Verzeichnisse: <projectDir>/.k-playbook/, dazu
// keph-backup/ und .git/ auf jeder Ebene.
func (s *docsScope) alwaysExcludedAbs(abs string, projectRoot string) bool {
	for _, base := range []string{s.projectDir, projectRoot} {
		dir := filepath.Join(base, ProjectDirName)
		if abs == dir || strings.HasPrefix(abs, dir+string(filepath.Separator)) {
			return true
		}
	}
	for _, part := range strings.Split(filepath.ToSlash(abs), "/") {
		if part == "keph-backup" || part == ".git" {
			return true
		}
	}
	return false
}

// alwaysExcludedRel ist alwaysExcludedAbs für das Einsammeln der .gitignore:
// full ist der absolute Pfad, rel derselbe ab SCAN_ROOT. .k-playbook/ trifft
// nur direkt unter dem Projektverzeichnis, keph-backup/ und .git/ auf jeder
// Ebene unter SCAN_ROOT — ein solcher Name über SCAN_ROOT schließt nichts aus.
func (s *docsScope) alwaysExcludedRel(full string, rel string) bool {
	dir := filepath.Join(s.projectDir, ProjectDirName)
	if full == dir || strings.HasPrefix(full, dir+string(filepath.Separator)) {
		return true
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "keph-backup" || part == ".git" {
			return true
		}
	}
	return false
}

// docsHiddenPath sagt, ob ein Pfadteil mit . beginnt.
func docsHiddenPath(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return true
		}
	}
	return false
}
