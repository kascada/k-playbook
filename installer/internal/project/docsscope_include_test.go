package project

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// docsScopeGit führt git im Verzeichnis aus und bricht den Test bei einem
// Fehler ab.
func docsScopeGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

// docsScopeFiles legt Dateien unter root an.
func docsScopeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// docsScopeCommit legt in dir ein Repo mit einem Commit an.
func docsScopeCommit(t *testing.T, dir string) {
	t.Helper()
	docsScopeGit(t, dir, "init", "-q", "-b", "main")
	docsScopeGit(t, dir, "add", "-A")
	docsScopeGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x")
}

// docsOmniProject legt ein Projekt im Zuschnitt von omni an: project.dir ist
// ein Repo mit Hilfsskripten, project.repo_root (omni-gw) ein eigenes Repo
// darin, das das äußere ignoriert. Beide haben ein scripts/. extra ergänzt
// den Block docs: der Konfiguration.
func docsOmniProject(t *testing.T, docs string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git nicht installiert")
	}
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	docsScopeFiles(t, root, map[string]string{
		".gitignore":                         "omni-gw/\n*.log\n",
		"Makefile":                           "all:\n",
		"scripts/a.sh":                       "#!/bin/sh\n",
		"scripts/bin/run.sh":                 "#!/bin/sh\n",
		"scripts/django-admin/run.py":        "print()\n",
		"scripts/.cache/x.sh":                "x",
		"scripts/node_modules/m.js":          "x",
		"scripts/local-grafana/data/d.json":  "{}",
		"scripts/local-grafana/compose.yml":  "x",
		"scripts/.gitignore":                 "tmp/\n",
		"scripts/tmp/t.sh":                   "x",
		"scripts/out.log":                    "x",
		"smoke/s.sh":                         "#!/bin/sh\n",
		".devcontainer/devcontainer.json":    "{}",
		".devcontainer/.secret/x":            "x",
		"keph-backup/docs/x.md":              "x",
		".k-playbook/K-PLAYBOOK.yaml":        omniConfig + docs,
		"omni-gw/.gitignore":                 "*.pyc\n",
		"omni-gw/scripts/inner.sh":           "#!/bin/sh\n",
		"omni-gw/app/main.py":                "x",
		"omni-gw/app/cache.pyc":              "x",
		"omni-gw/bin/tool":                   "#!/usr/bin/env bash\n",
		"omni-gw/installer/scripts/scope.go": "package scripts\n",
	})
	docsScopeCommit(t, filepath.Join(root, "omni-gw"))
	docsScopeCommit(t, root)
	return root
}

const omniDocs = `docs:
  exclude:
    - docs/
    - "project:/scripts/local-grafana/data/"
    - "project:/smoke/"
  include:
    - scripts/
    - .devcontainer/
    - fehlt/
    - scripts/node_modules
`

// Der omni-Fall: Pfade unter einer Wurzel aus docs.include sind im Scan, auch
// außerhalb von project.repoRoot; für sie gelten die festen Ausschlüsse,
// versteckt nur unterhalb der Wurzel, die .gitignore ihres Repos (nicht die
// des inneren) und aus docs.exclude die Form project:/<pfad>. Die Wurzel im
// äußeren Repo trägt dessen Stand; eine fehlende und eine selbst
// ausgeschlossene Wurzel stehen unter problems.
func TestDocsScopeIncludeOmni(t *testing.T) {
	root := docsOmniProject(t, omniDocs)
	result, err := DocsScope(context.Background(), root, DocsScopeOptions{Check: []string{
		"project:/scripts/a.sh", "project:/scripts/.cache/x.sh", "project:/scripts/node_modules/m.js",
		"project:/scripts/local-grafana/data/d.json", "project:/scripts/local-grafana/compose.yml",
		"project:/scripts/out.log", "project:/scripts/tmp/t.sh", "project:/smoke/s.sh", "project:/Makefile",
		"scripts/inner.sh", "project:/omni-gw/scripts/inner.sh", "app/cache.pyc", "app/x.log",
		"project:/.devcontainer/devcontainer.json", "project:/.devcontainer/.secret/x", "project:/keph-backup/docs/x.md",
		filepath.Join(root, "scripts", "a.sh"), "project:/scripts/x.pyc",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if result.ScanRoot != filepath.Join(root, "omni-gw") {
		t.Errorf("scanRoot: %s", result.ScanRoot)
	}
	if len(result.Include) != 4 {
		t.Fatalf("include: %+v", result.Include)
	}
	scripts := result.Include[0]
	if scripts.Path != "scripts/" || !scripts.Exists || scripts.InRepoRoot || len(scripts.Problems) != 0 ||
		scripts.Repo == nil || scripts.Repo.Root != root || scripts.Repo.Branch != "main" || scripts.Repo.Commit == "" || !scripts.Repo.Clean {
		t.Errorf("scripts/: %+v %+v", scripts, scripts.Repo)
	}
	if missing := result.Include[2]; missing.Exists || !reflect.DeepEqual(missing.Problems, []string{"fehlt"}) || missing.Repo != nil {
		t.Errorf("fehlt/: %+v", missing)
	}
	if excluded := result.Include[3]; len(excluded.Problems) != 1 || !strings.Contains(excluded.Problems[0], "selbst ausgeschlossen (further: node_modules/)") {
		t.Errorf("scripts/node_modules: %+v", excluded)
	}
	if got := result.Exclude.Hidden.Excepted; !reflect.DeepEqual(got, []string{"project:/.devcontainer"}) {
		t.Errorf("versteckt, ausgenommen: %v", got)
	}
	files := []string{}
	for _, file := range result.Exclude.Gitignore {
		files = append(files, file.File)
	}
	if want := []string{".gitignore", "project:/.gitignore", "project:/scripts/.gitignore"}; !reflect.DeepEqual(files, want) {
		t.Errorf("gitignore: %v, erwartet %v", files, want)
	}
	if len(result.Exclude.Rejected) != 1 || result.Exclude.Rejected[0].Pattern != "project:/smoke/" {
		t.Errorf("rejected: %+v", result.Exclude.Rejected)
	}

	want := map[string][2]string{
		"project:/scripts/a.sh":                      {"", ""},
		"project:/scripts/.cache/x.sh":               {"hidden", "."},
		"project:/scripts/node_modules/m.js":         {"further", "node_modules/"},
		"project:/scripts/local-grafana/data/d.json": {"config", "project:/scripts/local-grafana/data/"},
		"project:/scripts/local-grafana/compose.yml": {"", ""},
		"project:/scripts/out.log":                   {"gitignore", "project:/.gitignore: *.log"},
		"project:/scripts/tmp/t.sh":                  {"gitignore", "project:/scripts/.gitignore: tmp/"},
		"project:/smoke/s.sh":                        {"outside", ""},
		"project:/Makefile":                          {"outside", ""},
		"scripts/inner.sh":                           {"", ""},
		"project:/omni-gw/scripts/inner.sh":          {"", ""},
		"app/cache.pyc":                              {"gitignore", ".gitignore: *.pyc"},
		"app/x.log":                                  {"", ""},
		"project:/.devcontainer/devcontainer.json":   {"", ""},
		"project:/.devcontainer/.secret/x":           {"hidden", "."},
		"project:/keph-backup/docs/x.md":             {"outside", ""},
		filepath.Join(root, "scripts", "a.sh"):       {"", ""},
		"project:/scripts/x.pyc":                     {"", ""},
	}
	for _, check := range result.Checks {
		expected, ok := want[check.Path]
		if !ok {
			t.Errorf("unerwartet: %+v", check)
			continue
		}
		if check.Excluded != (expected[0] != "") || check.Reason != expected[0] || (expected[1] != "" && check.By != expected[1]) {
			t.Errorf("%s: %+v, erwartet %v", check.Path, check, expected)
		}
	}
	if len(result.Checks) != len(want) {
		t.Errorf("checks: %d, erwartet %d", len(result.Checks), len(want))
	}
}

// Der k-playbook-Fall: project.repo_root ist project.dir. Eine versteckte
// Wurzel kommt in den Scan, ohne anderes Repo; eine Wurzel im Scan ohne
// versteckten Teil ist ohnehin darin. Die .gitignore unter der versteckten
// Wurzel gilt dort.
func TestDocsScopeIncludeImRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git nicht installiert")
	}
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	docsScopeFiles(t, root, map[string]string{
		".k-playbook/K-PLAYBOOK.yaml":  "schema_version: 3\nproject:\n  repo_root: .\ndocs:\n  include:\n    - .devcontainer/\n    - share/scripts\n",
		".devcontainer/setup.sh":       "#!/bin/sh\n",
		".devcontainer/scripts/x.sh":   "x",
		"bin/k-tool":                   "#!/usr/bin/env bash\n",
		".hidden/scripts/y.sh":         "x",
		".devcontainer/.gitignore":     "cache/\n",
		".devcontainer/cache/c":        "x",
		".hidden/y.md":                 "x",
		"share/scripts/release.sh":     "#!/bin/sh\n",
		"installer/internal/scripts/a": "x",
	})
	docsScopeCommit(t, root)
	result, err := DocsScope(context.Background(), root, DocsScopeOptions{Check: []string{".devcontainer/setup.sh", ".devcontainer/cache/c", ".hidden/y.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Include) != 2 || !result.Include[0].InRepoRoot || result.Include[0].Repo != nil || len(result.Include[0].Problems) != 0 {
		t.Errorf(".devcontainer/: %+v", result.Include)
	}
	if problems := result.Include[1].Problems; len(problems) != 1 || !strings.Contains(problems[0], "ohnehin im Scan") {
		t.Errorf("share/scripts: %+v", result.Include[1])
	}
	if got := result.Exclude.Hidden.Excepted; !reflect.DeepEqual(got, []string{".devcontainer"}) {
		t.Errorf("ausgenommen: %v", got)
	}
	reasons := []string{}
	for _, check := range result.Checks {
		reasons = append(reasons, check.Reason+"|"+check.By)
	}
	if want := []string{"|", "gitignore|.devcontainer/.gitignore: cache/", "hidden|."}; !reflect.DeepEqual(reasons, want) {
		t.Errorf("checks: %v, erwartet %v", reasons, want)
	}
	// Kandidaten im k-playbook-Zuschnitt: außen gibt es nichts, innen zählt
	// eine Datei unter einer Wurzel aus docs.include einmal, das Go-Paket
	// scripts ohne Skriptdatei und ein verstecktes scripts/ sind keine.
	want := []DocsScopeCandidate{
		{Kind: DocsCandidateInside, Path: ".devcontainer/scripts/", Count: 1},
		{Kind: DocsCandidateInside, Path: "bin/", Count: 1},
		{Kind: DocsCandidateInside, Path: "share/scripts/", Count: 1},
	}
	if !reflect.DeepEqual(result.Candidates, want) || len(result.CandidateProblems) != 0 {
		t.Errorf("Kandidaten: %+v %v, erwartet %+v", result.Candidates, result.CandidateProblems, want)
	}
}

// Kandidaten im omni-Zuschnitt: outside aus den versionierten Dateien des
// äußeren Repos je Eintrag der obersten Ebene (versteckte, immer
// ausgeschlossene und feste Ausschlüsse zählen nicht), inside aus dem inneren
// Repo und unter einer Wurzel aus docs.include aus deren Repo. Eine Wurzel aus
// docs.include deckt ihren outside-Kandidaten, docs.exclude nicht.
func TestDocsScopeKandidatenOmni(t *testing.T) {
	root := docsOmniProject(t, "")
	result, err := DocsScope(context.Background(), root, DocsScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []DocsScopeCandidate{
		{Kind: DocsCandidateOutside, Path: "Makefile", Count: 1},
		{Kind: DocsCandidateOutside, Path: "scripts/", Count: 3},
		{Kind: DocsCandidateOutside, Path: "smoke/", Count: 1},
		{Kind: DocsCandidateInside, Path: "omni-gw/bin/", Count: 1},
		{Kind: DocsCandidateInside, Path: "omni-gw/scripts/", Count: 1},
	}
	if !reflect.DeepEqual(result.Candidates, want) || len(result.CandidateProblems) != 0 {
		t.Errorf("ohne include: %+v %v\nerwartet %+v", result.Candidates, result.CandidateProblems, want)
	}

	root = docsOmniProject(t, omniDocs)
	result, err = DocsScope(context.Background(), root, DocsScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want = []DocsScopeCandidate{
		{Kind: DocsCandidateOutside, Path: "Makefile", Count: 1},
		{Kind: DocsCandidateOutside, Path: "smoke/", Count: 1},
		{Kind: DocsCandidateInside, Path: "omni-gw/bin/", Count: 1},
		{Kind: DocsCandidateInside, Path: "omni-gw/scripts/", Count: 1},
		{Kind: DocsCandidateInside, Path: "scripts/bin/", Count: 1},
	}
	if !reflect.DeepEqual(result.Candidates, want) {
		t.Errorf("mit include: %+v\nerwartet %+v", result.Candidates, want)
	}
}

// Ein project.repo_root mit zwei Pfadteilen: Der Eintrag der obersten Ebene,
// der project.repoRoot enthält (src/), ist schon im Scan und kein
// outside-Kandidat, auch wenn neben dem Repo versionierte Skripte liegen;
// ein Nachbar wie tools/ bleibt einer.
func TestDocsScopeKandidatenRepoRootZweiTeile(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git nicht installiert")
	}
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	docsScopeFiles(t, root, map[string]string{
		".k-playbook/K-PLAYBOOK.yaml": "schema_version: 3\n\nproject:\n  repo_root: src/app\n  vcs: git\n",
		"src/run.sh":                  "#!/bin/sh\n",
		"src/app/main.py":             "x",
		"tools/t.sh":                  "#!/bin/sh\n",
	})
	docsScopeCommit(t, root)
	result, err := DocsScope(context.Background(), root, DocsScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []DocsScopeCandidate{
		{Kind: DocsCandidateOutside, Path: "tools/", Count: 1},
	}
	if !reflect.DeepEqual(result.Candidates, want) || len(result.CandidateProblems) != 0 {
		t.Errorf("Kandidaten: %+v %v, erwartet %+v", result.Candidates, result.CandidateProblems, want)
	}
}

// Ohne git gibt es keine Kandidaten, aber eine Meldung.
func TestDocsScopeKandidatenOhneGit(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	docsScopeFiles(t, root, map[string]string{
		".k-playbook/K-PLAYBOOK.yaml": omniConfig,
		"omni-gw/scripts/a.sh":        "x",
		"scripts/b.sh":                "x",
	})
	result, err := DocsScope(context.Background(), root, DocsScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candidates) != 0 || len(result.CandidateProblems) != 2 {
		t.Errorf("ohne git: %+v %v", result.Candidates, result.CandidateProblems)
	}
}

// Die Doku-Aufträge im omni-Fall: Ein Pfad außerhalb von project.repoRoot
// steht als project:/<pfad>. check, order add und orders split halten das
// gleichnamige scripts/ innen und außen auseinander; ein project:/-Pfad in
// project.repoRoot wird nackt, einer unter keiner Wurzel aus docs.include gilt
// als fehlend, und der volle Lauf umfasst beide.
func TestDocsOrdersIncludeOmni(t *testing.T) {
	root := docsOmniProject(t, omniDocs)
	at := docsOrdersClock()
	docsOrdersNow(t, at)
	orders, store := newDocsOrders(t)
	config, err := ReadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	orders.setProject(root, config)
	store.Put("docs/generated/code/01-a.md", "---\ntitle: A\ndescription: D\n---\n")

	scope, err := DocsScope(context.Background(), root, DocsScopeOptions{Check: []string{"scripts", "project:/scripts/"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(scope.Checks) != 2 || scope.Checks[0].Excluded || !scope.Checks[0].Exists || scope.Checks[1].Excluded || !scope.Checks[1].Exists {
		t.Errorf("check scripts innen und außen: %+v", scope.Checks)
	}

	added := docsOrderAdd(t, orders, "code", "S1", "Skripte geändert",
		"project:/scripts/a.sh", "scripts/inner.sh", "project:/omni-gw/app/main.py", "project:/scripts/./django-admin/", "project:/smoke/s.sh")
	if added.Status != DocsOrderCreated ||
		!reflect.DeepEqual(added.Pfade, []string{"project:/scripts/a.sh", "scripts/inner.sh", "app/main.py", "project:/scripts/django-admin", "project:/smoke/s.sh"}) ||
		!reflect.DeepEqual(added.Missing, []string{"project:/smoke/s.sh"}) {
		t.Errorf("order add: %+v", added)
	}
	content, _ := store.Content(strings.TrimPrefix(added.Ref, "keph:/"))
	if !strings.Contains(content, "pfade:\n  - \"project:/scripts/a.sh\"\n  - scripts/inner.sh\n") {
		t.Errorf("Kopf:\n%s", content)
	}
	inner := docsOrderAdd(t, orders, "code", "S1", "Inneres Skript", "scripts/inner.sh")
	outer := docsOrderAdd(t, orders, "code", "S1", "Äußeres Verzeichnis", "project:/scripts")
	if inner.Status != DocsOrderCovered || outer.Status != DocsOrderExtended ||
		!reflect.DeepEqual(outer.Pfade, []string{"project:/scripts/a.sh", "scripts/inner.sh", "app/main.py", "project:/scripts/django-admin", "project:/smoke/s.sh", "project:/scripts"}) {
		t.Errorf("gedeckt/ergänzt: %+v %+v", inner, outer)
	}

	result, err := orders.Orders(context.Background(), "code")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Orders) != 1 || len(result.Orders[0].Pfade) != 6 || len(result.Problems) != 0 {
		t.Fatalf("orders: %+v", result)
	}
	if docsPathsDepend([]string{"scripts"}, []string{"project:/scripts"}) || !docsPathsDepend([]string{"."}, []string{"project:/scripts"}) ||
		!docsPathsDepend([]string{"project:/scripts"}, []string{"project:/scripts/a.sh"}) {
		t.Error("Abhängigkeit innen/außen oder voller Lauf falsch")
	}

	store.Docs[strings.TrimPrefix(added.Ref, "keph:/")].Updated = at.Add(-3 * time.Hour).UTC().Format(time.RFC3339Nano)
	split, err := orders.Split(context.Background(), DocsSplitInput{
		Sitzung: "V1",
		Documents: []DocsSplitDocument{
			{Dokument: "20-helper-scripts.md", Aktion: "neu", Pfade: []string{"project:/scripts/", "project:/omni-gw/scripts"}, Anlass: "Skripte"},
			{Dokument: "21-inner.md", Aktion: "umschreiben", Pfade: []string{"scripts"}, Anlass: "Inneres"},
		},
		Raw: []string{added.Ref},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(split.Documents) != 2 || len(split.ClosedRaw) != 1 {
		t.Fatalf("split: %+v", split)
	}
	helper, _ := store.Content(strings.TrimPrefix(split.Documents[0].Ref, "keph:/"))
	if !strings.Contains(helper, "pfade:\n  - \"project:/scripts\"\n  - scripts\n") {
		t.Errorf("zerlegter Auftrag:\n%s", helper)
	}
	after, err := orders.Orders(context.Background(), "code")
	if err != nil || len(after.SplitOrders) != 2 || !reflect.DeepEqual(after.SplitOrders[0].Pfade, []string{"project:/scripts", "scripts"}) {
		t.Errorf("gelesen: %+v %v", after.SplitOrders, err)
	}

	for _, bad := range []string{"project:/../weg", "project:/", "project://abs"} {
		if _, err := cleanDocsOrderPath(bad); DocRefErrorCode(err) != DocCodeInvalidInput {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// project.repoRoot in der Form project:/<pfad>: project:/omni-gw ist
// vorhanden, obwohl es unter keiner Wurzel aus docs.include liegt, und bleibt
// so stehen (nackt wäre es der volle Lauf); project:/omni-gw/<datei> wird
// nackt. check, order add und orders split behandeln beide gleich, nur eine
// Datei, die es nicht gibt, gilt als fehlend.
func TestDocsOrdersRepoRootProjektform(t *testing.T) {
	root := docsOmniProject(t, omniDocs)
	docsOrdersNow(t, docsOrdersClock())
	orders, store := newDocsOrders(t)
	config, err := ReadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	orders.setProject(root, config)
	store.Put("docs/generated/code/01-a.md", "---\ntitle: A\ndescription: D\n---\n")

	scope, err := DocsScope(context.Background(), root, DocsScopeOptions{Check: []string{"project:/omni-gw", "project:/omni-gw/app/main.py"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(scope.Checks) != 2 {
		t.Fatalf("check: %+v", scope.Checks)
	}
	for _, check := range scope.Checks {
		if check.Excluded || !check.Exists {
			t.Errorf("check %s: %+v", check.Path, check)
		}
	}

	added := docsOrderAdd(t, orders, "code", "S1", "Repo geändert",
		"project:/omni-gw", "project:/omni-gw/app/main.py", "project:/omni-gw/fehlt.py")
	if added.Status != DocsOrderCreated ||
		!reflect.DeepEqual(added.Pfade, []string{"project:/omni-gw", "app/main.py", "fehlt.py"}) ||
		!reflect.DeepEqual(added.Missing, []string{"fehlt.py"}) {
		t.Errorf("order add: %+v", added)
	}
	if got := orders.missingPaths([]string{"project:/omni-gw", "project:/omni-gw/app/main.py", "project:/omni-gw/fehlt.py"}); !reflect.DeepEqual(got, []string{"project:/omni-gw/fehlt.py"}) {
		t.Errorf("missingPaths ungenormt: %v", got)
	}

	split, err := orders.Split(context.Background(), DocsSplitInput{
		Sitzung: "V1",
		Documents: []DocsSplitDocument{
			{Dokument: "30-repo.md", Aktion: "neu", Pfade: []string{"project:/omni-gw", "project:/omni-gw/app/main.py"}, Anlass: "Repo"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	after, err := orders.Orders(context.Background(), "code")
	if err != nil || len(split.Documents) != 1 || len(after.SplitOrders) != 1 ||
		!reflect.DeepEqual(after.SplitOrders[0].Pfade, []string{"project:/omni-gw", "app/main.py"}) {
		t.Errorf("split: %+v gelesen: %+v %v", split, after.SplitOrders, err)
	}
}
