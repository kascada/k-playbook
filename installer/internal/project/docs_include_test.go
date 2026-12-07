package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// omniConfig ist eine Konfiguration im Zuschnitt von omni: project.repo_root
// ist ein Unterverzeichnis, die Hilfsskripte liegen daneben.
const omniConfig = "schema_version: 3\n\nproject:\n  repo_root: omni-gw\n  vcs: git\n"

// Gültige Einträge kommen in der Reihenfolge der Datei, Doppelte (auch in
// anderer Schreibweise) einmal; verworfen werden absolute, aus project.dir
// führende, Glob-Muster, immer ausgeschlossene, das ganze Projektverzeichnis
// und Einträge, die project.repo_root sind oder enthalten — je mit Grund.
func TestReadConfigLiestDocsInclude(t *testing.T) {
	config := readDocsConfig(t, omniConfig+`
docs:
  include:
    - scripts/
    - ./scripts
    - smoke/
    - Makefile
    - .devcontainer/
    - project:/tools/x.sh
    - /abs/pfad
    - ~/home
    - ../nachbar
    - scripts/../../weg
    - "scripts/*.sh"
    - "!scripts/"
    - .k-playbook/work
    - sub/keph-backup/docs
    - lib/.git/hooks
    - .
    - omni-gw
    - omni-gw/inner
  exclude:
    - docs/
`)
	if want := []string{"scripts/", "smoke/", "Makefile", ".devcontainer/", "project:/tools/x.sh", "omni-gw/inner"}; !reflect.DeepEqual(config.DocsInclude, want) {
		t.Errorf("DocsInclude = %v, erwartet %v", config.DocsInclude, want)
	}
	rejected := map[string]string{}
	for _, problem := range config.DocsIncludeProblems {
		if problem.Reason == "" {
			t.Errorf("verworfen ohne Grund: %+v", problem)
		}
		rejected[problem.Pattern] = problem.Reason
	}
	for pattern, part := range map[string]string{
		"/abs/pfad": "absolut", "~/home": "absolut", "../nachbar": "..", "scripts/../../weg": "..",
		"scripts/*.sh": "Glob", "!scripts/": "Wiedereinschluss", ".k-playbook/work": ".k-playbook",
		"sub/keph-backup/docs": "keph-backup", "lib/.git/hooks": ".git", ".": "ganze Projektverzeichnis",
		"omni-gw": "selbst",
	} {
		if !strings.Contains(rejected[pattern], part) {
			t.Errorf("%s: Grund %q, erwartet mit %q", pattern, rejected[pattern], part)
		}
	}
	if len(rejected) != 11 {
		t.Errorf("verworfen: %v", rejected)
	}
	if want := []string{"docs/"}; !reflect.DeepEqual(config.DocsExclude, want) {
		t.Errorf("DocsExclude = %v, erwartet %v", config.DocsExclude, want)
	}
}

// Ein Eintrag, der project.repo_root enthält, wird verworfen — nur wenn
// project.repo_root ein Unterverzeichnis ist.
func TestReadConfigDocsIncludeEnthaeltRepoRoot(t *testing.T) {
	config := readDocsConfig(t, "schema_version: 3\nproject:\n  repo_root: apps/omni-gw\ndocs:\n  include:\n    - apps\n    - apps/tools\n")
	if want := []string{"apps/tools"}; !reflect.DeepEqual(config.DocsInclude, want) {
		t.Errorf("DocsInclude = %v, erwartet %v", config.DocsInclude, want)
	}
	if len(config.DocsIncludeProblems) != 1 || !strings.Contains(config.DocsIncludeProblems[0].Reason, "enthält project.repo_root") {
		t.Errorf("DocsIncludeProblems = %+v", config.DocsIncludeProblems)
	}
	config = readDocsConfig(t, "schema_version: 3\nproject:\n  repo_root: .\ndocs:\n  include:\n    - .devcontainer/\n    - share/scripts\n")
	if want := []string{".devcontainer/", "share/scripts"}; !reflect.DeepEqual(config.DocsInclude, want) || len(config.DocsIncludeProblems) != 0 {
		t.Errorf("repo_root .: %v %v", config.DocsInclude, config.DocsIncludeProblems)
	}
}

// Die Flussform wird auch bei include nicht gelesen, aber gemeldet.
func TestReadConfigMeldetDocsIncludeFlussform(t *testing.T) {
	config := readDocsConfig(t, "schema_version: 3\ndocs:\n  include: [scripts/]\n")
	if len(config.DocsInclude) != 0 || len(config.DocsIncludeProblems) != 1 ||
		!strings.Contains(config.DocsIncludeProblems[0].Reason, "- <pfad>") {
		t.Errorf("DocsInclude = %v, Probleme = %+v", config.DocsInclude, config.DocsIncludeProblems)
	}
}

// environment.docs trägt include und dessen Probleme; ein gültiger Eintrag,
// den es nicht gibt, bleibt in include und steht zusätzlich unter
// includeProblems.
func TestContextDocsTraegtInclude(t *testing.T) {
	root := t.TempDir()
	writeFile(t, ConfigPath(root), omniConfig+"docs:\n  include:\n    - scripts/\n    - fehlt/\n    - /abs\n")
	writeFile(t, filepath.Join(root, "scripts", "a.sh"), "#!/bin/sh\n")
	config, err := ReadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	docs := contextDocs(root, config)
	if want := []string{"scripts/", "fehlt/"}; !reflect.DeepEqual(docs.Include, want) {
		t.Errorf("Include = %v, erwartet %v", docs.Include, want)
	}
	if len(docs.IncludeProblems) != 2 || docs.IncludeProblems[0].Pattern != "/abs" ||
		docs.IncludeProblems[1] != (DocsExcludeProblem{Pattern: "fehlt/", Reason: docsIncludeMissingReason}) {
		t.Errorf("IncludeProblems = %+v", docs.IncludeProblems)
	}
	data, err := json.Marshal(docs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"include":["scripts/","fehlt/"],"includeProblems":[{"pattern":"/abs"`) {
		t.Errorf("JSON: %s", data)
	}

	built, err := BuildContext(root)
	if err == nil && !reflect.DeepEqual(built.Docs.Include, []string{"scripts/", "fehlt/"}) {
		t.Errorf("Kontext der Oberfläche: %+v", built.Docs)
	}
}

// docs.exclude nimmt für Pfade außerhalb von project.repo_root die Form
// project:/<pfad> an. Sie wirkt nur unter einer Wurzel aus docs.include; ohne
// eine solche wird sie mit Grund gemeldet. Bestehende Einträge bleiben gültig.
func TestReadConfigDocsExcludeProjektform(t *testing.T) {
	config := readDocsConfig(t, omniConfig+`docs:
  exclude:
    - docs/
    - "project:/scripts/local-grafana/data/"
    - "!project:/scripts/keep.sh"
    - "project:/scripts/**/*.log"
    - "project:/smoke/"
    - "project:/**/tmp"
    - "project:/../weg"
    - "project://abs"
    - "project:/"
  include:
    - scripts/
`)
	if want := []string{"docs/", "project:/scripts/local-grafana/data/", "!project:/scripts/keep.sh", "project:/scripts/**/*.log"}; !reflect.DeepEqual(config.DocsExclude, want) {
		t.Errorf("DocsExclude = %v, erwartet %v", config.DocsExclude, want)
	}
	reasons := map[string]string{}
	for _, problem := range config.DocsProblems {
		reasons[problem.Pattern] = problem.Reason
	}
	for pattern, part := range map[string]string{
		"project:/smoke/": "wirkt nicht", "project:/**/tmp": "wirkt nicht", "project:/../weg": "..",
		"project://abs": "absolut", "project:/": "ohne Pfad",
	} {
		if !strings.Contains(reasons[pattern], part) {
			t.Errorf("%s: Grund %q, erwartet mit %q", pattern, reasons[pattern], part)
		}
	}
	if len(reasons) != 5 {
		t.Errorf("Probleme: %v", reasons)
	}
}

// exclude add nimmt die Form project:/<pfad> unter einer Wurzel aus
// docs.include an und weist sie ohne eine solche unter rejected ab.
func TestAddDocsExcludeProjektform(t *testing.T) {
	root := t.TempDir()
	writeFile(t, ConfigPath(root), omniConfig+"docs:\n  include:\n    - scripts/\n")
	result, err := AddDocsExclude(root, []string{"project:/scripts/local-grafana/data/", "project:/smoke/", "project:/../x"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Added, []string{"project:/scripts/local-grafana/data/"}) || len(result.Rejected) != 2 ||
		result.Rejected[0].Pattern != "project:/smoke/" || !strings.Contains(result.Rejected[0].Reason, "wirkt nicht") {
		t.Errorf("Antwort = %+v", result)
	}
	after := readConfigFile(t, root)
	if want := omniConfig + "docs:\n  include:\n    - scripts/\n  exclude:\n    - \"project:/scripts/local-grafana/data/\"\n"; after != want {
		t.Errorf("Datei:\n%s\nerwartet:\n%s", after, want)
	}
	config, err := ReadConfig(root)
	if err != nil || !reflect.DeepEqual(config.DocsExclude, []string{"project:/scripts/local-grafana/data/"}) || len(config.DocsProblems) != 0 {
		t.Errorf("ReadConfig: %v %v %v", config.DocsExclude, config.DocsProblems, err)
	}
}

// include add legt Liste und Block an, ergänzt eine vorhandene Liste
// zeilengenau neben exclude, überspringt Doppelte (auch in anderer
// Schreibweise), weist Ungültiges unter rejected ab und trägt einen fehlenden
// Pfad ein, nennt ihn aber unter missing.
func TestAddDocsInclude(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	head := omniConfig + "\n# vor docs\n"
	tail := "\n# Kommentar danach\nmaintenance:\n  daily: []\n"
	writeFile(t, ConfigPath(root), head+"docs:\n  exclude:\n    - docs/   # Handdoku\n"+tail)

	result, err := AddDocsInclude(root, []string{"scripts/", "./scripts", "smoke/", "/abs", "scripts/*.sh", " "})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed || !reflect.DeepEqual(result.Added, []string{"scripts/", "smoke/"}) ||
		!reflect.DeepEqual(result.Include, []string{"scripts/", "smoke/"}) || !reflect.DeepEqual(result.Missing, []string{"smoke/"}) ||
		len(result.Rejected) != 2 {
		t.Errorf("Antwort = %+v", result)
	}
	after := readConfigFile(t, root)
	want := head + "docs:\n  exclude:\n    - docs/   # Handdoku\n  include:\n    - scripts/\n    - smoke/\n" + tail
	if after != want {
		t.Errorf("Datei:\n%s\nerwartet:\n%s", after, want)
	}

	again, err := AddDocsInclude(root, []string{"scripts"})
	if err != nil || again.Changed || len(again.Added) != 0 || readConfigFile(t, root) != want {
		t.Errorf("Doppelter Eintrag: %+v %v", again, err)
	}
	more, err := AddDocsInclude(root, []string{"Makefile"})
	if err != nil || !reflect.DeepEqual(more.Include, []string{"scripts/", "smoke/", "Makefile"}) {
		t.Errorf("Ergänzen: %+v %v", more, err)
	}
	if after := readConfigFile(t, root); !strings.Contains(after, "  include:\n    - scripts/\n    - smoke/\n    - Makefile\n"+tail) {
		t.Errorf("nicht hinter dem letzten Eintrag ergänzt:\n%s", after)
	}

	if _, err := AddDocsInclude(root, []string{" "}); DocRefErrorCode(err) != DocCodeInvalidInput {
		t.Errorf("ohne Pfad: %v", err)
	}
}

// Ohne Block docs: legt include add ihn mit Kommentar an; eine Flussform wird
// nicht umgeschrieben (unsupported).
func TestAddDocsIncludeBlockUndFlussform(t *testing.T) {
	root := t.TempDir()
	writeFile(t, ConfigPath(root), omniConfig)
	if _, err := AddDocsInclude(root, []string{"scripts/"}); err != nil {
		t.Fatal(err)
	}
	if after := readConfigFile(t, root); !strings.HasSuffix(after, "\ndocs:\n"+docsBlockComment+"  include:\n    - scripts/\n") {
		t.Errorf("Block nicht angelegt:\n%s", after)
	}

	writeFile(t, ConfigPath(root), omniConfig+"docs:\n  include: [scripts/]\n")
	before := readConfigFile(t, root)
	if _, err := AddDocsInclude(root, []string{"smoke/"}); DocRefErrorCode(err) != DocCodeUnsupported || !strings.Contains(err.Error(), "include:") {
		t.Errorf("Flussform: %v", err)
	}
	if readConfigFile(t, root) != before {
		t.Error("Datei bei unsupported geändert")
	}
}
