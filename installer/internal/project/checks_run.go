package project

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	CheckOK      = "ok"
	CheckWarn    = "warn"
	CheckError   = "fehler"
	CheckUnknown = "unbekannt"
)

var checkStatuses = [...]string{CheckOK, CheckWarn, CheckError, CheckUnknown}

type CheckResult struct {
	CheckDefinition
	Status     string     `json:"status,omitempty"`
	Summary    string     `json:"summary,omitempty"`
	Reported   string     `json:"reported,omitempty"`
	DurationMS int64      `json:"durationMs"`
	At         *time.Time `json:"at,omitempty"`
	Log        string     `json:"log,omitempty"`
	Change     string     `json:"change,omitempty"`
}

type CheckRun struct {
	ID        string         `json:"id"`
	Grade     string         `json:"grade"`
	Started   time.Time      `json:"started"`
	Completed *time.Time     `json:"completed,omitempty"`
	ShellDone bool           `json:"shellDone"`
	Status    string         `json:"status,omitempty"`
	Counts    map[string]int `json:"counts"`
	Previous  string         `json:"previous,omitempty"`
	Checks    []CheckResult  `json:"checks"`
	Signature string         `json:"signature,omitempty"`
}

type CheckStand struct {
	Completed time.Time      `json:"completed"`
	Status    string         `json:"status"`
	Counts    map[string]int `json:"counts"`
	Directory string         `json:"directory"`
}

type CheckRunAttempt struct {
	Grade string    `json:"grade"`
	Run   *CheckRun `json:"run,omitempty"`
	Error string    `json:"error,omitempty"`
}

// CheckRunProblem identifies an artifact excluded from the effective stand.
// Reasons describe the failed validation, never the unverified result fields.
type CheckRunProblem struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type CheckRunBatch struct {
	Attempts   []CheckRunAttempt `json:"attempts"`
	NothingDue bool              `json:"nothingDue"`
	Problems   []CheckRunProblem `json:"problems,omitempty"`
}

func (r *CheckRun) ExitCode() int {
	if r.Completed == nil {
		return 3
	}
	if r.Status != CheckOK {
		return 1
	}
	return 0
}

func (b CheckRunBatch) ExitCode() int {
	code := 0
	for _, a := range b.Attempts {
		if a.Error != "" {
			return 2
		}
		c := a.Run.ExitCode()
		if c == 1 || code == 0 {
			code = c
		}
	}
	return code
}

func checksWork(projectDir string, create bool) (string, error) {
	parent := projectDir
	for _, name := range []string{ProjectDirName, "work", "checks"} {
		parent = filepath.Join(parent, name)
		if create && name != ProjectDirName {
			if err := os.Mkdir(parent, 0700); err != nil && !os.IsExist(err) {
				return "", err
			}
		}
		info, err := os.Lstat(parent)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("kein echtes Check-Verzeichnis: %s", parent)
		}
	}
	if create {
		// The result directory ignores itself even in a project that has never
		// used any other feature writing to work/. Do not edit project rules.
		if err := writeCheckFile(filepath.Join(parent, ".gitignore"), []byte("*\n")); err != nil {
			return "", err
		}
	}
	return parent, nil
}

func writeCheckFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".checks-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(data)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func writeCheckJSON(path string, data any) error {
	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return writeCheckFile(path, append(bytes, '\n'))
}

// Only a definite invalid artifact may be skipped when deciding whether to
// start a run. Failure to read or verify a candidate leaves its state unknown.
var errInvalidCheckArtifact = errors.New("ungültiges Check-Laufartefakt")

func readCheckJSON(path string, target any) error {
	// An incomplete legacy directory may have no result file. If an observed
	// regular file fails to open, its state is unknown, even on ENOENT.
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %w", errInvalidCheckArtifact, err)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: keine reguläre Check-Datei: %s", errInvalidCheckArtifact, path)
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: keine reguläre Check-Datei: %s", errInvalidCheckArtifact, path)
	}
	bytes, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(bytes, target); err != nil {
		return fmt.Errorf("%w: %s: %w", errInvalidCheckArtifact, path, err)
	}
	return nil
}

// Scan only published run IDs. Isolate bad entries in place: they are never
// used as results or pruned, but remain available for manual inspection.
func scanCheckRuns(work, grade string) ([]*CheckRun, []CheckRunProblem, error) {
	return scanCheckRunsWithReader(work, grade, readCheckRun, false)
}

func scanCheckRunsWithReader(work, grade string, readRun func(string, string) (*CheckRun, error), forStart bool) ([]*CheckRun, []CheckRunProblem, error) {
	if work == "" {
		return nil, nil, nil
	}
	entries, err := os.ReadDir(work)
	if err != nil {
		return nil, nil, err
	}
	var runs []*CheckRun
	var problems []CheckRunProblem
	for _, ent := range entries {
		id := ent.Name()
		if !validCheckID(id) || (grade != "" && !strings.HasSuffix(id, "-"+grade)) {
			continue
		}
		r, err := readRun(work, id)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				_, statErr := os.Lstat(filepath.Join(work, id))
				if errors.Is(statErr, os.ErrNotExist) {
					// A completed run can be pruned after ReadDir.
					continue
				}
				if statErr != nil {
					err = statErr
				}
			}
			problems = append(problems, CheckRunProblem{ID: id, Reason: err.Error()})
			if forStart && !errors.Is(err, errInvalidCheckArtifact) {
				return nil, problems, fmt.Errorf("Lauf %s nicht prüfbar; neuer Start blockiert: %w", id, err)
			}
			continue
		}
		runs = append(runs, r)
	}
	return runs, problems, nil
}

// Completed authenticated run records are authoritative. stand.json is only
// a projection: readers recover even after an interrupted cache update.
func checkStand(runs []*CheckRun) map[string]CheckStand {
	stand := map[string]CheckStand{}
	for _, r := range runs {
		last := stand[r.Grade]
		if r.Completed != nil && (last.Directory == "" || !r.Completed.Before(last.Completed)) {
			stand[r.Grade] = CheckStand{*r.Completed, r.Status, r.Counts, r.ID}
		}
	}
	return stand
}

func validCheckID(id string) bool {
	const layout = "2006-01-02-150405"
	if len(id) <= len(layout)+1 || id[len(layout)] != '-' || checkGradeIndex(id[len(layout)+1:]) < 0 {
		return false
	}
	_, err := time.Parse(layout, id[:len(layout)])
	return err == nil
}

func readCheckRun(work, id string) (*CheckRun, error) {
	if !validCheckID(id) {
		return nil, fmt.Errorf("ungültige Lauf-ID %q", id)
	}
	dir := filepath.Join(work, id)
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: kein echtes Laufverzeichnis: %s", errInvalidCheckArtifact, id)
	}
	var r CheckRun
	if err := readCheckJSON(filepath.Join(dir, "ergebnis.json"), &r); err != nil {
		return nil, err
	}
	if r.ID != id || checkGradeIndex(r.Grade) < 0 || !strings.HasSuffix(id, "-"+r.Grade) || len(r.Checks) == 0 {
		return nil, fmt.Errorf("%w: ungültige Ergebnisdatei für %s", errInvalidCheckArtifact, id)
	}
	signature, err := hex.DecodeString(r.Signature)
	if err != nil || len(signature) != sha256.Size {
		return nil, fmt.Errorf("%w: Lauf %s hat keinen gültigen Herkunftsnachweis", errInvalidCheckArtifact, id)
	}
	expected, err := signCheckRun(work, &r)
	if err != nil {
		return nil, err
	}
	if !hmac.Equal(signature, expected) {
		return nil, fmt.Errorf("%w: Herkunft von Lauf %s nicht bestätigt", errInvalidCheckArtifact, id)
	}
	return &r, nil
}

func signCheckRun(work string, r *CheckRun) ([]byte, error) {
	key, identity, err := checkRunKey(work)
	if err != nil {
		return nil, err
	}
	snapshot := *r
	snapshot.Signature = ""
	data, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("k-playbook check run v1\n" + identity + "\x00"))
	_, _ = mac.Write(data)
	return mac.Sum(nil), nil
}

func saveCheckRunAt(work, dir string, r *CheckRun) error {
	signature, err := signCheckRun(work, r)
	if err != nil {
		return err
	}
	r.Signature = hex.EncodeToString(signature)
	return writeCheckJSON(filepath.Join(dir, "ergebnis.json"), r)
}

func saveCheckRun(work string, r *CheckRun) error {
	return saveCheckRunAt(work, filepath.Join(work, r.ID), r)
}

// A separate shell lock survives result-file replacement. Its release on process
// death lets finish distinguish an interrupted shell phase from an active one.
func lockChecks(work, name string, nonblock bool) (*os.File, error) {
	filename := filepath.Join(work, "."+name+".lock")
	fd, err := syscall.Open(filename, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), filename)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("ungültige Check-Sperrdatei: %s", filename)
	}
	mode := syscall.LOCK_EX
	if nonblock {
		mode |= syscall.LOCK_NB
	}
	for {
		err = syscall.Flock(fd, mode)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func checkConfigForRun(projectDir string) (ConfigChecks, error) {
	c, err := ReadConfig(projectDir)
	if err != nil {
		return c.Checks, err
	}
	if err := CheckSchema(c); err != nil {
		return c.Checks, err
	}
	if len(c.Checks.Problems) > 0 {
		return c.Checks, errors.New(strings.Join(c.Checks.Problems, "; "))
	}
	return c.Checks, nil
}

func checkDue(now time.Time, interval time.Duration, stand CheckStand, count int) bool {
	return interval > 0 && count > 0 && (stand.Completed.IsZero() || !now.Before(stand.Completed.Add(interval)))
}

// RunChecks snapshots due grades before executing any of them.
func RunChecks(ctx context.Context, projectDir, selection string, now time.Time) (CheckRunBatch, error) {
	batch := CheckRunBatch{Attempts: []CheckRunAttempt{}}
	if selection != "due" && checkGradeIndex(selection) < 0 {
		return batch, fmt.Errorf("unbekannter Grad %q", selection)
	}
	cfg, err := checkConfigForRun(projectDir)
	if err != nil {
		return batch, err
	}
	wanted := []string{selection}
	if selection == "due" {
		wanted = nil
		work, err := checksWork(projectDir, false)
		if err != nil && !os.IsNotExist(err) {
			return batch, err
		}
		runs, problems, err := scanCheckRuns(work, "")
		if err != nil {
			return batch, err
		}
		batch.Problems = problems
		stand := checkStand(runs)
		for _, grade := range checkGrades {
			gc := cfg.Grades[grade]
			if gc.Interval == 0 {
				continue
			}
			catalog, err := ListChecks(projectDir, grade)
			if err != nil {
				return batch, err
			}
			if checkDue(now, gc.Interval, stand[grade], len(catalog.Checks)) {
				wanted = append(wanted, grade)
			}
		}
		if len(wanted) == 0 {
			batch.NothingDue = true
			return batch, nil
		}
	}
	root, err := trustedChecks(projectDir)
	if err != nil {
		return batch, err
	}
	for _, grade := range wanted {
		if ctx.Err() != nil {
			break
		}
		run, problems, err := runCheckGrade(ctx, root, grade, cfg)
		for _, problem := range problems {
			if !slices.Contains(batch.Problems, problem) {
				batch.Problems = append(batch.Problems, problem)
			}
		}
		a := CheckRunAttempt{Grade: grade, Run: run}
		if err != nil {
			a.Error = err.Error()
		}
		batch.Attempts = append(batch.Attempts, a)
	}
	if len(batch.Attempts) == 0 && ctx.Err() != nil {
		return batch, ctx.Err()
	}
	return batch, nil
}

func runCheckGrade(ctx context.Context, projectDir, grade string, cfg ConfigChecks) (*CheckRun, []CheckRunProblem, error) {
	catalog, err := ListChecks(projectDir, grade)
	if err != nil {
		return nil, nil, err
	}
	if len(catalog.Problems) > 0 {
		var details []string
		for _, p := range catalog.Problems {
			details = append(details, p.Path+": "+p.Reason)
		}
		return nil, nil, fmt.Errorf("Katalogproblem: %s", strings.Join(details, "; "))
	}
	if len(catalog.Checks) == 0 {
		return nil, nil, fmt.Errorf("keine Checks für %s", grade)
	}
	if err := checkShellPlatform(runtime.GOOS, catalog.Checks); err != nil {
		return nil, nil, err
	}
	work, err := checksWork(projectDir, true)
	if err != nil {
		return nil, nil, err
	}
	shell, r, problems, err := startCheckRun(work, grade, catalog.Checks, cfg.Keep, readCheckRun)
	if shell != nil {
		defer shell.Close()
	}
	if err != nil {
		return nil, problems, err
	}
	for i := range r.Checks {
		if ctx.Err() != nil {
			return r, problems, nil
		}
		c := &r.Checks[i]
		if c.Kind != CheckShell {
			continue
		}
		if err := executeShellCheck(ctx, projectDir, filepath.Join(work, r.ID), i, c, cfg.Grades[c.Grade].Timeout); err != nil {
			return r, problems, err
		}
		if err := saveCheckRun(work, r); err != nil {
			return r, problems, err
		}
	}
	if ctx.Err() != nil {
		return r, problems, nil
	}
	lock, err := lockChecks(work, "state", false)
	if err != nil {
		return r, problems, err
	}
	defer lock.Close()
	r.ShellDone = true
	return r, problems, persistCheckUpdate(work, r, false)
}

func startCheckRun(work, grade string, checks []CheckDefinition, keep int, readRun func(string, string) (*CheckRun, error)) (*os.File, *CheckRun, []CheckRunProblem, error) {
	lock, err := lockChecks(work, "state", false)
	if err != nil {
		return nil, nil, nil, err
	}
	defer lock.Close()
	runs, problems, err := scanCheckRunsWithReader(work, grade, readRun, true)
	if err != nil {
		return nil, nil, problems, err
	}
	for _, r := range runs {
		if r.Completed == nil {
			return nil, nil, problems, fmt.Errorf("offener Lauf: %s", r.ID)
		}
	}
	shell, err := lockChecks(work, "shell-"+grade, true)
	if err != nil {
		return nil, nil, problems, err
	}
	r, err := createCheckRun(work, grade, checks, keep, runs)
	if err != nil {
		shell.Close()
		return nil, nil, problems, err
	}
	return shell, r, problems, nil
}

func createCheckRun(work, grade string, checks []CheckDefinition, keep int, runs []*CheckRun) (*CheckRun, error) {
	last := checkStand(runs)[grade]
	if err := pruneCheckRuns(work, runs, last.Directory, max(1, keep-1)); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(work, ".checks-start-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	now := time.Now()
	for idTime := now; ; idTime = idTime.Add(time.Second) {
		id := idTime.Format("2006-01-02-150405") + "-" + grade
		dir := filepath.Join(work, id)
		if _, err := os.Lstat(dir); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		r := &CheckRun{ID: id, Grade: grade, Started: now, Previous: last.Directory, Counts: map[string]int{}}
		for _, c := range checks {
			r.Checks = append(r.Checks, CheckResult{CheckDefinition: c})
		}
		if err := saveCheckRunAt(work, stage, r); err != nil {
			return nil, err
		}
		// Publish only after the initial signed result exists, under the state lock.
		if err := os.Rename(stage, dir); err != nil {
			return nil, err
		}
		return r, nil
	}
}

func pruneCheckRuns(work string, verified []*CheckRun, latest string, keep int) error {
	var runs []*CheckRun
	for _, r := range verified {
		if r.Completed != nil && r.ID != latest {
			runs = append(runs, r)
		}
	}
	if latest != "" {
		keep--
	}
	slices.SortFunc(runs, func(a, b *CheckRun) int { return b.Completed.Compare(*a.Completed) })
	if len(runs) > keep {
		for _, r := range runs[keep:] {
			if err := os.RemoveAll(filepath.Join(work, r.ID)); err != nil {
				return err
			}
		}
	}
	return nil
}

func persistCheckUpdate(work string, r *CheckRun, finish bool) error {
	if r.Completed == nil {
		for i := range r.Checks {
			c := &r.Checks[i]
			if c.Status == "" {
				if !finish {
					return saveCheckRun(work, r)
				}
				now := time.Now()
				c.Status, c.Summary, c.At = CheckUnknown, "kein Ergebnis gemeldet", &now
			}
		}
		old := map[string]string{}
		if r.Previous != "" {
			previous, err := readCheckRun(work, r.Previous)
			if err != nil {
				return err
			}
			for _, c := range previous.Checks {
				old[c.Path] = c.Status
			}
		}
		r.Counts = map[string]int{CheckOK: 0, CheckWarn: 0, CheckError: 0, CheckUnknown: 0}
		for i := range r.Checks {
			c := &r.Checks[i]
			r.Counts[c.Status]++
			prior := old[c.Path]
			switch {
			case c.Status != CheckOK && (prior == "" || prior == CheckOK):
				c.Change = "neu rot"
			case c.Status != CheckOK:
				c.Change = "weiterhin rot"
			case prior != "" && prior != CheckOK:
				c.Change = "wieder grün"
			default:
				c.Change = "unverändert"
			}
		}
		r.Status = CheckOK
		for _, s := range []string{CheckError, CheckUnknown, CheckWarn} {
			if r.Counts[s] > 0 {
				r.Status = s
				break
			}
		}
		now := time.Now()
		r.Completed = &now
		if err := saveCheckRun(work, r); err != nil {
			return err
		}
	}
	runs, _, err := scanCheckRuns(work, "")
	if err != nil {
		return err
	}
	return writeCheckJSON(filepath.Join(work, "stand.json"), checkStand(runs))
}

func ReportCheck(projectDir, id, check, status, text string) (*CheckRun, error) {
	if !slices.Contains(checkStatuses[:], status) || strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("gültiger Status und Meldetext sind Pflicht")
	}
	root, err := trustedChecks(projectDir)
	if err != nil {
		return nil, err
	}
	work, err := checksWork(root, false)
	if err != nil {
		return nil, err
	}
	lock, err := lockChecks(work, "state", false)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	r, err := readCheckRun(work, id)
	if err != nil {
		return nil, err
	}
	if r.Completed != nil || !r.ShellDone {
		return nil, fmt.Errorf("Lauf %s nimmt keine KI-Ergebnisse an", id)
	}
	for i := range r.Checks {
		c := &r.Checks[i]
		if c.Path != check || c.Kind != CheckAI {
			continue
		}
		if c.Status != "" {
			return nil, fmt.Errorf("für %s wurde bereits gemeldet", check)
		}
		now := time.Now()
		c.Status, c.Reported, c.Summary, c.At = status, text, strings.SplitN(strings.TrimSpace(text), "\n", 2)[0], &now
		c.DurationMS = now.Sub(r.Started).Milliseconds()
		return r, persistCheckUpdate(work, r, false)
	}
	return nil, fmt.Errorf("kein KI-Check mit Pfad %q in %s", check, id)
}

func FinishChecks(projectDir, id string) (*CheckRun, error) {
	if !validCheckID(id) {
		return nil, fmt.Errorf("ungültige Lauf-ID %q", id)
	}
	root, err := trustedChecks(projectDir)
	if err != nil {
		return nil, err
	}
	work, err := checksWork(root, false)
	if err != nil {
		return nil, err
	}
	// A stale snapshot needs no grade lock if the shell phase was committed.
	snapshot, err := readCheckRun(work, id)
	if err != nil {
		return nil, err
	}
	if !snapshot.ShellDone && snapshot.Completed == nil {
		shell, err := lockChecks(work, "shell-"+snapshot.Grade, true)
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return snapshot, nil
		}
		if err != nil {
			return nil, err
		}
		defer shell.Close()
	}
	lock, err := lockChecks(work, "state", false)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	r, err := readCheckRun(work, id)
	if err != nil {
		return nil, err
	}
	return r, persistCheckUpdate(work, r, true)
}

func ShowChecks(projectDir, selection string) (*CheckRun, []CheckRunProblem, error) {
	if selection != "" && checkGradeIndex(selection) < 0 && !validCheckID(selection) {
		return nil, nil, fmt.Errorf("unbekannter Grad oder ungültige Lauf-ID %q", selection)
	}
	work, err := checksWork(projectDir, false)
	if os.IsNotExist(err) && !validCheckID(selection) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if validCheckID(selection) {
		run, err := readCheckRun(work, selection)
		return run, nil, err
	}
	runs, problems, err := scanCheckRuns(work, selection)
	if err != nil {
		return nil, nil, err
	}
	var latest *CheckRun
	for _, r := range runs {
		if r.Completed != nil && (latest == nil || !r.Completed.Before(*latest.Completed)) {
			latest = r
		}
	}
	return latest, problems, nil
}
