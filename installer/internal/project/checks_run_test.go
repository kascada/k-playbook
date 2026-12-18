package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func checksFixture(t *testing.T, block string, trust bool) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ProjectDirName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ConfigPath(root), []byte("schema_version: 3\n"+block), 0600); err != nil {
		t.Fatal(err)
	}
	if trust {
		if _, err := SetChecksTrust(root, true); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func oneCheckRun(t *testing.T, root, grade string, code int) *CheckRun {
	t.Helper()
	b, err := RunChecks(context.Background(), root, grade, time.Now())
	if err != nil || b.ExitCode() != code || len(b.Attempts) != 1 {
		t.Fatalf("Lauf: %+v, %v", b, err)
	}
	return b.Attempts[0].Run
}

func TestChecksShellStatuses(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("dateigebundener Shell-Start benötigt Linux")
	}
	root := checksFixture(t, "checks: {grades: {schnell: {timeout: 100ms}}}\n", true)
	for i := 0; i < 5; i++ {
		putCheck(t, root, "schnell", fmt.Sprintf("%d.sh", i), fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$PWD\" 'zweite Zeile'\necho stderr >&2\nexit %d\n", i), 0700)
	}
	putCheck(t, root, "schnell", "timeout.sh", "#!/bin/sh\nsleep 8\n", 0700)
	r := oneCheckRun(t, root, "schnell", 1)
	if r.Completed == nil || r.Status != CheckError {
		t.Fatalf("%+v", r)
	}
	for i, status := range []string{CheckOK, CheckWarn, CheckError, CheckUnknown, CheckError, CheckError} {
		c := r.Checks[i]
		if c.Status != status {
			t.Errorf("%s: %s statt %s", c.Name, c.Status, status)
		}
		if i < 5 {
			log, err := os.ReadFile(filepath.Join(root, ProjectDirName, "work", "checks", r.ID, c.Log))
			if err != nil || !strings.Contains(string(log), "zweite Zeile") || !strings.Contains(string(log), "stderr") || c.Summary != root {
				t.Errorf("Ausgabe %s: %q, %q, %v", c.Name, c.Summary, log, err)
			}
		}
	}
	if r.Checks[5].Summary != "Zeitlimit überschritten" {
		t.Fatal(r.Checks[5])
	}
}

func TestChecksShellPlatform(t *testing.T) {
	shell := []CheckDefinition{{Kind: CheckShell, Path: ".k-playbook/checks/schnell/unit.sh"}}
	if err := checkShellPlatform("darwin", shell); err == nil || !strings.Contains(err.Error(), "darwin") || !strings.Contains(err.Error(), shell[0].Path) {
		t.Fatalf("Plattformmeldung: %v", err)
	}
	if err := checkShellPlatform("linux", shell); err != nil {
		t.Fatal(err)
	}
	if err := checkShellPlatform("darwin", []CheckDefinition{{Kind: CheckAI}}); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" {
		root := checksFixture(t, "", true)
		putCheck(t, root, "schnell", "unit.sh", "#!/bin/sh\nexit 0\n", 0700)
		b, err := RunChecks(context.Background(), root, "schnell", time.Now())
		if err != nil || len(b.Attempts) != 1 || b.ExitCode() != 2 || b.Attempts[0].Run != nil || !strings.Contains(b.Attempts[0].Error, runtime.GOOS) {
			t.Fatalf("Lauf: %+v, %v", b, err)
		}
		if _, err := checksWork(root, false); !os.IsNotExist(err) {
			t.Fatalf("Laufartefakte angelegt: %v", err)
		}
	}
}

func TestChecksShellScriptPathContract(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("dateigebundener Shell-Start benötigt Linux")
	}
	root := checksFixture(t, "", true)
	if err := os.WriteFile(filepath.Join(root, "helper.sh"), []byte("printf '%s\\n' 'Helfer geladen'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	putCheck(t, root, "schnell", "unit.sh", "#!/bin/sh\n[ \"$0\" = /proc/self/fd/3 ] || exit 2\n. ./helper.sh\n", 0700)
	r := oneCheckRun(t, root, "schnell", 0)
	if r.Checks[0].Summary != "Helfer geladen" {
		t.Fatal(r.Checks[0])
	}
}

func TestChecksShellOpensCatalogedFile(t *testing.T) {
	root := checksFixture(t, "", true)
	putCheck(t, root, "schnell", "unit.sh", "#!/bin/sh\nexit 0\n", 0700)
	catalog, err := ListChecks(root, "schnell")
	if err != nil || len(catalog.Checks) != 1 {
		t.Fatalf("Katalog: %+v, %v", catalog, err)
	}
	check := catalog.Checks[0]
	f, err := openShellCheck(root, check)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !os.SameFile(info, check.shellInfo) {
		t.Fatalf("unerwartetes Dateiobjekt: %v, %v", info, err)
	}
}

func TestChecksRejectWithoutRunning(t *testing.T) {
	root := checksFixture(t, "", false)
	putCheck(t, root, "schnell", "touch.sh", "#!/bin/sh\ntouch side-effect\n", 0700)
	if _, err := RunChecks(context.Background(), root, "schnell", time.Now()); err == nil {
		t.Fatal("fehlende Freigabe übergangen")
	}
	if _, err := SetChecksTrust(root, true); err != nil {
		t.Fatal(err)
	}
	putCheck(t, root, "schnell", "bad.txt", "kein Check", 0600)
	oneCheckRun(t, root, "schnell", 2)
	if _, err := os.Stat(filepath.Join(root, "side-effect")); !os.IsNotExist(err) {
		t.Fatal("Check wurde ausgeführt")
	}
	root = checksFixture(t, "", true)
	oneCheckRun(t, root, "schnell", 2)
}

func TestChecksParallelReportsAndFinish(t *testing.T) {
	root := checksFixture(t, "", true)
	oldText := "---\ntitle: Status\n---\nPrüfe lesend.\n"
	for i := 0; i < 8; i++ {
		putCheck(t, root, "schnell", fmt.Sprintf("%d.md", i), oldText, 0600)
	}
	r := oneCheckRun(t, root, "schnell", 3)
	if last, _, err := ShowChecks(root, "schnell"); err != nil || last != nil {
		t.Fatalf("offener Lauf im Stand: %+v, %v", last, err)
	}
	b, _ := RunChecks(context.Background(), root, "schnell", time.Now())
	if b.ExitCode() != 2 || !strings.Contains(b.Attempts[0].Error, r.ID) {
		t.Fatalf("zweiter Lauf: %+v", b)
	}
	var wg sync.WaitGroup
	for _, c := range r.Checks {
		wg.Go(func() {
			if _, err := ReportCheck(root, r.ID, c.Path, CheckOK, "Messung ok"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	last, _, err := ShowChecks(root, "")
	if err != nil || last == nil || last.ID != r.ID || last.Counts[CheckOK] != 8 {
		t.Fatalf("Stand: %+v, %v", last, err)
	}
	next := oneCheckRun(t, root, "schnell", 3)
	resumed, _, err := ShowChecks(root, next.ID)
	if err != nil || !resumed.ShellDone || resumed.Completed != nil {
		t.Fatalf("Wiederaufnahme: %+v, %v", resumed, err)
	}
	if _, err := ReportCheck(root, next.ID, next.Checks[0].Path, CheckOK, "Messung ok"); err != nil {
		t.Fatal(err)
	}
	closed, err := FinishChecks(root, next.ID)
	if err != nil || closed.ExitCode() != 1 || closed.Counts[CheckUnknown] != 7 || closed.Checks[1].Change != "neu rot" {
		t.Fatalf("Abschluss: %+v, %v", closed, err)
	}
}

func TestChecksFinishConcurrentWithReport(t *testing.T) {
	root := checksFixture(t, "", true)
	putCheck(t, root, "schnell", "status.md", "---\ntitle: Status\n---\nPrüfe lesend.\n", 0600)
	r := oneCheckRun(t, root, "schnell", 3)
	start := make(chan struct{})
	var wg sync.WaitGroup
	var reportErr, finishErr error
	wg.Go(func() {
		<-start
		_, reportErr = ReportCheck(root, r.ID, r.Checks[0].Path, CheckOK, "Messung ok")
	})
	wg.Go(func() {
		<-start
		_, finishErr = FinishChecks(root, r.ID)
	})
	close(start)
	wg.Wait()
	want := CheckUnknown
	if reportErr == nil {
		want = CheckOK
	}
	last, _, err := ShowChecks(root, "schnell")
	if finishErr != nil || err != nil || last == nil || last.Completed == nil || last.Status != want || last.Checks[0].Status != want {
		t.Fatalf("Abschluss: %+v, report: %v, finish: %v, show: %v", last, reportErr, finishErr, err)
	}
}

func TestChecksRecoveryWithoutStandCache(t *testing.T) {
	root := checksFixture(t, "checks: {grades: {schnell: {interval: 1d, report: [always]}}}\n", true)
	putCheck(t, root, "schnell", "status.md", "---\ntitle: Status\n---\nPrüfe lesend.\n", 0600)
	r := oneCheckRun(t, root, "schnell", 3)
	if _, err := FinishChecks(root, r.ID); err != nil {
		t.Fatal(err)
	}
	work, err := checksWork(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(work, "stand.json")); err != nil {
		t.Fatal(err)
	}
	if last, _, err := ShowChecks(root, "schnell"); err != nil || last == nil || last.ID != r.ID {
		t.Fatalf("Stand: %+v, %v", last, err)
	}
	if reports, _ := briefingChecks(root, time.Now()); len(reports) != 1 || reports[0].Due || reports[0].Last == nil || reports[0].Last.Directory != r.ID {
		t.Fatalf("Briefing: %+v", reports)
	}
	if batch, err := RunChecks(context.Background(), root, "due", time.Now()); err != nil || !batch.NothingDue {
		t.Fatalf("due: %+v, %v", batch, err)
	}
	if next := oneCheckRun(t, root, "schnell", 3); next.Previous != r.ID {
		t.Fatalf("Vorlauf: %s statt %s", next.Previous, r.ID)
	}
}

func TestChecksIsolateInvalidRunArtifacts(t *testing.T) {
	root := checksFixture(t, "checks: {keep: 1, grades: {schnell: {interval: 1d}, release: {interval: 1d, report: [failed]}}}\n", true)
	putCheck(t, root, "schnell", "status.md", "---\ntitle: Status\n---\nPrüfe lesend.\n", 0600)
	good := oneCheckRun(t, root, "release", 3)
	if _, err := FinishChecks(root, good.ID); err != nil {
		t.Fatal(err)
	}
	work, err := checksWork(root, false)
	if err != nil {
		t.Fatal(err)
	}
	legacy := "2099-01-01-000000-release"
	malformed := "2099-01-01-000001-schnell"
	missing := "2099-01-01-000002-schnell"
	for _, id := range []string{legacy, malformed, missing} {
		if err := os.Mkdir(filepath.Join(work, id), 0700); err != nil {
			t.Fatal(err)
		}
	}
	fake := *good
	finished := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	fake.ID, fake.Completed, fake.Status, fake.Signature = legacy, &finished, CheckOK, ""
	if err := writeCheckJSON(filepath.Join(work, legacy, "ergebnis.json"), &fake); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, malformed, "ergebnis.json"), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	last, problems, err := ShowChecks(root, "")
	if err != nil || last == nil || last.ID != good.ID || len(problems) != 3 ||
		problems[0].ID != legacy || !strings.Contains(problems[0].Reason, "Herkunftsnachweis") ||
		problems[1].ID != malformed || problems[2].ID != missing {
		t.Fatalf("Stand: %+v, Probleme: %+v, Fehler: %v", last, problems, err)
	}
	if r, _, err := ShowChecks(root, legacy); err == nil || r != nil {
		t.Fatalf("Alt-Lauf per ID akzeptiert: %+v, %v", r, err)
	}
	if _, err := FinishChecks(root, legacy); err == nil {
		t.Fatal("Alt-Lauf konnte abgeschlossen werden")
	}
	reports, problems := briefingChecks(root, time.Now())
	if len(reports) != 1 || reports[0].Last == nil || reports[0].Last.Directory != good.ID || len(problems) != 3 {
		t.Fatalf("Briefing: %+v, Probleme: %+v", reports, problems)
	}
	b, err := RunChecks(context.Background(), root, "due", time.Now())
	if err != nil || b.ExitCode() != 3 || len(b.Problems) != 3 || len(b.Attempts) != 1 || b.Attempts[0].Grade != "schnell" {
		t.Fatalf("due: %+v, %v", b, err)
	}
	if _, err := FinishChecks(root, b.Attempts[0].Run.ID); err != nil {
		t.Fatal(err)
	}
	next := oneCheckRun(t, root, "release", 3)
	if next.Previous != good.ID {
		t.Fatalf("Falscher Vorlauf: %s statt %s", next.Previous, good.ID)
	}
	for _, id := range []string{legacy, malformed, missing} {
		if _, err := os.Stat(filepath.Join(work, id)); err != nil {
			t.Fatalf("Ausgeschlossenes Artefakt %s nicht erhalten: %v", id, err)
		}
	}
}

func TestChecksReadErrorBlocksOnlySameGrade(t *testing.T) {
	root := checksFixture(t, "", true)
	putCheck(t, root, "schnell", "status.md", "---\ntitle: Status\n---\nPrüfe lesend.\n", 0600)
	other := oneCheckRun(t, root, "release", 3)
	if _, err := FinishChecks(root, other.ID); err != nil {
		t.Fatal(err)
	}
	open := oneCheckRun(t, root, "schnell", 3)
	work, err := checksWork(root, false)
	if err != nil {
		t.Fatal(err)
	}
	readErr := syscall.EIO
	readRun := func(work, id string) (*CheckRun, error) {
		if id == open.ID {
			return nil, &os.PathError{Op: "read", Path: filepath.Join(work, id, "ergebnis.json"), Err: readErr}
		}
		return readCheckRun(work, id)
	}
	checks := []CheckDefinition{open.Checks[0].CheckDefinition}
	shell, run, problems, err := startCheckRun(work, "schnell", checks, 20, readRun)
	if shell != nil {
		shell.Close()
	}
	if run != nil || !errors.Is(err, readErr) || len(problems) != 1 || problems[0].ID != open.ID {
		t.Fatalf("Start nicht mit Lauf-ID und Lesefehler blockiert: %+v, %+v, %v", run, problems, err)
	}
	runs, problems, err := scanCheckRunsWithReader(work, "", readRun, false)
	if stand := checkStand(runs); err != nil || len(problems) != 1 || stand["release"].Directory != other.ID {
		t.Fatalf("Stand anderer Grade nicht erhalten: %+v, %+v, %v", stand, problems, err)
	}
	shell, run, _, err = startCheckRun(work, "release", checks, 20, readRun)
	if shell != nil {
		shell.Close()
	}
	if err != nil || run == nil || run.Previous != other.ID {
		t.Fatalf("Anderer Grad nicht startbar: %+v, %v", run, err)
	}
	if _, err := FinishChecks(root, open.ID); err != nil {
		t.Fatal(err)
	}
	if next := oneCheckRun(t, root, "schnell", 3); next.Previous != open.ID {
		t.Fatalf("Vorlauf nach Behebung des Lesefehlers: %s statt %s", next.Previous, open.ID)
	}
}

func TestChecksRunProvenanceAndRevocation(t *testing.T) {
	root := checksFixture(t, "", true)
	putCheck(t, root, "schnell", "status.md", "---\ntitle: Status\n---\nPrüfe lesend.\n", 0600)
	r := oneCheckRun(t, root, "schnell", 3)
	if _, err := SetChecksTrust(root, false); err != nil {
		t.Fatal(err)
	}
	if got, _, err := ShowChecks(root, r.ID); err != nil || got.Signature != r.Signature {
		t.Fatalf("Herkunft nach Entzug: %+v, %v", got, err)
	}
	if _, err := FinishChecks(root, r.ID); err == nil {
		t.Fatal("Abschluss ohne Freigabe")
	}
	if _, err := SetChecksTrust(root, true); err != nil {
		t.Fatal(err)
	}
	if _, err := FinishChecks(root, r.ID); err != nil {
		t.Fatal(err)
	}
	_, grant, _, err := checkTrustLocation(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(grant + ".key"); err != nil {
		t.Fatal(err)
	}
	if got, _, err := ShowChecks(root, r.ID); err == nil || got != nil {
		t.Fatalf("Lauf ohne Herkunftsschlüssel geladen: %+v, %v", got, err)
	}
}

func TestChecksInterruptedAllocationDoesNotBlock(t *testing.T) {
	root := checksFixture(t, "", true)
	putCheck(t, root, "schnell", "status.md", "---\ntitle: Status\n---\nPrüfe lesend.\n", 0600)
	work, err := checksWork(root, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".checks-start-incomplete", "2026-01-02-000000-schnell"} {
		if err := os.Mkdir(filepath.Join(work, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	r := oneCheckRun(t, root, "schnell", 3)
	if got, _, err := ShowChecks(root, r.ID); err != nil || got.Signature == "" {
		t.Fatalf("veröffentlichter Lauf: %+v, %v", got, err)
	}
}

func TestChecksCatalogProblemsAloneNotDue(t *testing.T) {
	root := checksFixture(t, "checks: {grades: {schnell: {interval: 1d, report: [overdue]}}}\n", true)
	putCheck(t, root, "schnell", "README.md", "Kein Check-Frontmatter.\n", 0600)
	putCheck(t, root, "schnell", ".notes", "Kein ausführbarer Check.\n", 0600)
	catalog, err := ListChecks(root, "schnell")
	if err != nil || len(catalog.Checks) != 0 || len(catalog.Problems) != 2 {
		t.Fatalf("Katalog: %+v, %v", catalog, err)
	}
	if got, _ := briefingChecks(root, time.Now()); len(got) != 0 {
		t.Fatalf("Briefing: %+v", got)
	}
	if batch, err := RunChecks(context.Background(), root, "due", time.Now()); err != nil || !batch.NothingDue {
		t.Fatalf("due: %+v, %v", batch, err)
	}
	oneCheckRun(t, root, "schnell", 2)
}

func TestChecksDueSeparateAndInterruptedShell(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("dateigebundener Shell-Start benötigt Linux")
	}
	root := checksFixture(t, "checks: {grades: {schnell: {interval: 1d}, release: {interval: 1d}}}\n", true)
	putCheck(t, root, "schnell", "first.sh", "#!/bin/sh\nexit 0\n", 0700)
	b, err := RunChecks(context.Background(), root, "due", time.Now())
	if err != nil || b.ExitCode() != 0 || len(b.Attempts) != 2 {
		t.Fatalf("Fälligkeit: %+v, %v", b, err)
	}
	for _, g := range []string{"schnell", "release"} {
		r, _, e := ShowChecks(root, g)
		if e != nil || r == nil || r.Grade != g || len(r.Checks) != 1 {
			t.Fatalf("%s: %+v, %v", g, r, e)
		}
	}
	b, err = RunChecks(context.Background(), root, "due", time.Now())
	if err != nil || !b.NothingDue || b.ExitCode() != 0 {
		t.Fatalf("Nichtlauf: %+v, %v", b, err)
	}
	putCheck(t, root, "schnell", "first.sh", "#!/bin/sh\nsleep 10\n", 0700)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	b, err = RunChecks(ctx, root, "schnell", time.Now())
	if err != nil || b.ExitCode() != 3 {
		t.Fatalf("Abbruch: %+v, %v", b, err)
	}
	r, err := FinishChecks(root, b.Attempts[0].Run.ID)
	if err != nil || r.ExitCode() != 1 || r.Counts[CheckUnknown] != 1 {
		t.Fatalf("Abschluss: %+v, %v", r, err)
	}
}
