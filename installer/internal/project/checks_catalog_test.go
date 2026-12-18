package project

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestChecksConfig(t *testing.T) {
	missing := parseChecksConfig("schema_version: 3\n")
	if missing.Present || len(missing.Problems) > 0 || missing.Keep != 20 || missing.Grades["release"].Timeout != 30*time.Minute {
		t.Fatalf("Vorgaben: %+v", missing)
	}
	cfg := parseChecksConfig(`schema_version: 3
checks:
  keep: 3
  grades:
    schnell: { interval: 1d, timeout: 1s, report: [overdue, failed] }
    release:
      report:
        - always
other:
  outside: [
`)
	if !cfg.Present || len(cfg.Problems) > 0 || cfg.Keep != 3 || cfg.Grades["schnell"].Interval != 24*time.Hour || cfg.Grades["schnell"].Timeout != time.Second || len(cfg.Grades["schnell"].Report) != 2 || len(cfg.Grades["release"].Report) != 1 {
		t.Fatalf("Konfiguration: %+v", cfg)
	}
	for _, input := range []string{"checks: false", "checks: {keep: 0}", "checks: {}\nchecks: {}", "checks: {extra: 1}", "checks: {keep: 2, keep: 3}", "checks: {grades: {langsam: {}}}", "checks: {grades: {schnell: {report: failed}}}", "checks: {grades: {schnell: {report: [foo]}}}", "checks: {grades: {schnell: {timeout: 0s}}}", "checks: {grades: {schnell: {extra: true}}}"} {
		if len(parseChecksConfig(input).Problems) == 0 {
			t.Errorf("nicht abgelehnt: %s", input)
		}
	}
}

func TestChecksCatalog(t *testing.T) {
	root := t.TempDir()
	putCheck(t, root, "schnell", "20-ki.md", "---\ntitle: Status\nmcp: [readgate]\n---\nPrüfe lesend.\n", 0700)
	putCheck(t, root, "schnell", "10-shell.sh", "#!/bin/sh\nexit 0\n", 0700)
	putCheck(t, root, "release", "10-broken.md", "---\ntitle: Titel\nstufe: unknown\n---\nText\n", 0600)
	putCheck(t, root, "release", "20-file.txt", "kein Check\n", 0600)
	putCheck(t, root, "aufwendig", "01-shell.sh", "#!/bin/sh\nexit 0\n", 0700)
	fast, err := ListChecks(root, "schnell")
	if err != nil || len(fast.Problems) != 0 || len(fast.Checks) != 2 || fast.Checks[0].Kind != CheckShell || fast.Checks[1].Kind != CheckAI || fast.Checks[1].Level != "klein" || len(fast.Checks[1].MCP) != 1 {
		t.Fatalf("schnell: %+v, %v", fast, err)
	}
	all, err := ListChecks(root, "")
	if err != nil || len(all.Problems) != 2 || len(all.Checks) != 3 || all.Checks[2].Grade != "aufwendig" {
		t.Fatalf("alle: %+v, %v", all, err)
	}
}

func putCheck(t *testing.T, root, grade, name, text string, mode os.FileMode) {
	t.Helper()
	dir := filepath.Join(root, ProjectDirName, "checks", grade)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}
