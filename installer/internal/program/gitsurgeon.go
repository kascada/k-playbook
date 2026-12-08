package program

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/kascada/k-playbook/installer/internal/project"
	"github.com/kascada/k-playbook/installer/internal/release"
	"github.com/kascada/k-playbook/installer/internal/version"
)

// git-surgeon (github.com/raine/git-surgeon) ist ein fremdes Programm, das
// k-playbook für den Benutzer einrichtet: nicht-interaktives Stagen und
// Committen einzelner Hunks. Anders als bei Kephalaion (kephalaion.go) lädt
// k-playbook hier kein Installationsskript, sondern das Release-Archiv selbst
// — in einer festen Version, geprüft gegen eine Prüfsumme, die in diesem
// Programm steht.

// GitSurgeonVersion ist die feste Version von git-surgeon, die k-playbook
// einrichtet. Sie steigt nur zusammen mit gitSurgeonSums: Die Prüfsummen
// reisen so mit dem Git-Stand von k-playbook, das Archiv mit dem Release von
// git-surgeon, und ein ausgetauschtes Asset fällt auf. `git-surgeon update`
// kennt keine Versionswahl und wird nicht benutzt.
const GitSurgeonVersion = "0.1.17"

// GitSurgeonCommand ist der Name des Programms im PATH und am Ziel.
const GitSurgeonCommand = "git-surgeon"

// GitSurgeonSetupCommand ist der Aufruf, der den Schritt nachholt.
const GitSurgeonSetupCommand = project.InstalledCommandName + " " + GitSurgeonCommand

// gitSurgeonSums ist die erwartete sha256 des Release-Archivs je Plattform
// (GOOS-GOARCH) für GitSurgeonVersion. Die Werte stammen aus den
// .sha256-Assets des Releases v0.1.17 und sind am 2026-12-08 gegen die
// geladenen Archive nachgerechnet. Eine Variable, damit die Tests des Pakets
// ein eigenes Archiv hinstellen können.
var gitSurgeonSums = map[string]string{
	"linux-amd64":  "7bd03670ec02fd6e9e8c62e4cb69d9f85e3cb2d92976d8bc3077547bdf307db6",
	"linux-arm64":  "c0f902befcdd05b140fcd05360daeaa5fde3aed7d492ef4131676676fe7ca908",
	"darwin-amd64": "c514e05a3638e8fe69d3577719be1553645905a1713263498b1c381ceed1b2b7",
	"darwin-arm64": "d8b6e08465ceb3aebc322d52da71afd93fe1b6628488e7059e08056e55b2b787",
}

// gitSurgeonEnv schaltet bei jedem Aufruf von git-surgeon dessen eingebaute
// Update-Prüfung ab. Sie liefe ohnehin nur an einem Terminal; die Variable
// macht das vom Aufrufer unabhängig.
const gitSurgeonEnv = "GIT_SURGEON_NO_UPDATE_CHECK=1"

// gitSurgeonSkillFlags sind die Schalter für `git-surgeon install-skill`.
//
// Nur --claude: Der Skill liegt dann unter ~/.claude/skills/git-surgeon/, und
// OpenCode liest ~/.claude/skills/ auf Benutzerebene mit (gemessen 2026-12-08
// mit OpenCode v2.3.0 über GET /api/skill). --opencode legte denselben Skill
// ein zweites Mal ab, unter ~/.config/opencode/skills/; OpenCode nimmt bei
// gleichem Namen diese Fassung, und zwei Dateien liefen auseinander.
var gitSurgeonSkillFlags = []string{"--claude"}

// GitSurgeonSkillCommand ist der Aufruf, der den Skill einrichtet — das, was
// k-playbook über das verwaltete Binary selbst aufruft und was der Hinweis
// bei einer fremden Installation nennt.
func GitSurgeonSkillCommand() string {
	return GitSurgeonCommand + " install-skill " + strings.Join(gitSurgeonSkillFlags, " ")
}

// Die Orte des Skills unter dem Home-Verzeichnis. git-surgeon v0.1.17 schreibt
// genau dorthin; XDG_CONFIG_HOME und CLAUDE_CONFIG_DIR ändern das nicht
// (gemessen 2026-12-08).
var (
	// gitSurgeonSkillPaths sind die Dateien, die gitSurgeonSkillFlags
	// einrichten.
	gitSurgeonSkillPaths = []string{filepath.Join(".claude", "skills", GitSurgeonCommand, "SKILL.md")}
	// gitSurgeonSkillOther sind die Orte, die k-playbook nicht einrichtet, an
	// denen der Skill aber liegen kann — von Hand oder von einer früheren
	// Installation mit --opencode.
	gitSurgeonSkillOther = []string{filepath.Join(".config", "opencode", "skills", GitSurgeonCommand, "SKILL.md")}
)

// gitSurgeonSkillTimeout begrenzt `git-surgeon install-skill`: Es schreibt
// eine eingebettete Datei.
var gitSurgeonSkillTimeout = 30 * time.Second

// gitSurgeonMaxSize begrenzt die entpackte Datei. Das Binary von v0.1.17 hat
// rund 1,5 MB; die Grenze hält ein Archiv auf, das keines ist. Eine Variable,
// damit ein Test sie herabsetzen kann.
var gitSurgeonMaxSize int64 = 256 << 20

// Für Tests austauschbar: die Plattform, für die geladen wird, und die
// Kennung des Benutzers, dem das Ziel gehören muss.
var (
	gitSurgeonPlatform = func() string { return runtime.GOOS + "-" + runtime.GOARCH }
	gitSurgeonUID      = os.Getuid
)

// Zustände von GitSurgeonReport.State.
const (
	// GitSurgeonInstalled: am Ziel lag nichts, die feste Version ist jetzt
	// installiert.
	GitSurgeonInstalled = "installed"
	// GitSurgeonReplaced: am Ziel lag eine ältere oder nicht ausführbare
	// Datei; sie ist durch die feste Version ersetzt.
	GitSurgeonReplaced = "replaced"
	// GitSurgeonCurrent: am Ziel liegt die feste Version.
	GitSurgeonCurrent = "current"
	// GitSurgeonNewer: am Ziel liegt eine neuere Version. Sie bleibt;
	// zurückgestuft wird nie.
	GitSurgeonNewer = "newer"
	// GitSurgeonForeign: git-surgeon liegt an anderem Ort oder am Ziel liegt
	// ein Symlink. Nichts wird angefasst.
	GitSurgeonForeign = "foreign"
	// GitSurgeonSkipped: der Schritt war hier nicht möglich und hat nichts
	// versucht — ~/.local/bin nicht im PATH, Plattform ohne Asset, Quelle
	// abgeschaltet.
	GitSurgeonSkipped = "skipped"
	// GitSurgeonFailed: der Schritt hat es versucht und ist gescheitert.
	GitSurgeonFailed = "failed"
	// GitSurgeonMissing (nur mit Check): am Ziel liegt nichts; ein Lauf
	// installierte.
	GitSurgeonMissing = "missing"
	// GitSurgeonOutdated (nur mit Check): am Ziel liegt eine ältere oder
	// nicht ausführbare Datei; ein Lauf ersetzte sie.
	GitSurgeonOutdated = "outdated"
)

// GitSurgeonReport ist der Ausgang von EnsureGitSurgeon.
type GitSurgeonReport struct {
	// State ist einer der Zustände GitSurgeon….
	State string `json:"state"`
	// Check: der Aufruf hat nichts geschrieben und meldet, was ein Lauf täte.
	Check bool `json:"check"`
	// Target ist das Installationsziel, ~/.local/bin/git-surgeon.
	Target string `json:"target,omitempty"`
	// Path ist der Ort von git-surgeon, um den es geht: das Ziel, oder bei
	// einer fremden Installation deren Pfad.
	Path string `json:"path,omitempty"`
	// Found ist die Version, die dort vor dem Lauf lag; leer, wenn nichts
	// dort lag oder die Datei nicht auf --version antwortet.
	Found string `json:"found,omitempty"`
	// Expected ist die feste Version (GitSurgeonVersion).
	Expected string `json:"expected"`
	// URL und Sum nennen nach einer Installation, was geladen und geprüft
	// wurde.
	URL string `json:"url,omitempty"`
	Sum string `json:"sum,omitempty"`
	// ForeignPlatform nennt die fremde Plattform („macOS“ oder „Linux“), wenn
	// am Ziel ein Binary der anderen Plattform lag und ersetzt wurde.
	ForeignPlatform string `json:"foreignPlatform,omitempty"`
	// SourceNote nennt eine ersetzte oder abgeschaltete Release-Quelle, wenn
	// der Lauf sie gebraucht hat.
	SourceNote string `json:"sourceNote,omitempty"`
	// Skill ist der Skill von git-surgeon für die Assistenten; fehlt, wo
	// k-playbook git-surgeon nicht verwaltet (fremd, übersprungen,
	// gescheitert).
	Skill *GitSurgeonSkill `json:"skill,omitempty"`
	// Hint sagt, was der Nutzer tun kann; Error, woran der Schritt scheiterte.
	Hint  string `json:"hint,omitempty"`
	Error string `json:"error,omitempty"`
}

// GitSurgeonSkill ist der Stand des Skills von git-surgeon. Der Text ist ins
// Binary von git-surgeon eingebettet und gehört damit zur installierten
// Version; k-playbook schreibt ihn nie selbst, sondern ruft
// `git-surgeon install-skill` auf — der einzige Schreibzugriff von k-playbook
// auf die Benutzerkonfiguration der Assistenten.
type GitSurgeonSkill struct {
	// Installed: install-skill ist in diesem Lauf gelaufen.
	Installed bool `json:"installed,omitempty"`
	// Pending (nur mit Check): ein Lauf richtete den Skill ein.
	Pending bool `json:"pending,omitempty"`
	// Paths sind die Skill-Dateien, die k-playbook einrichtet.
	Paths []string `json:"paths,omitempty"`
	// Other nennt Skill-Dateien an Orten, die k-playbook nicht einrichtet.
	// k-playbook entfernt nichts aus der Benutzerkonfiguration; es meldet sie.
	Other []string `json:"other,omitempty"`
	// Error sagt, woran das Einrichten scheiterte.
	Error string `json:"error,omitempty"`
}

// Failed sagt, ob der Schritt etwas versucht hat und gescheitert ist — an
// git-surgeon selbst oder am Skill. Fremd, übersprungen und die Vorschau sind
// kein Scheitern.
func (r GitSurgeonReport) Failed() bool {
	return r.State == GitSurgeonFailed || (r.Skill != nil && r.Skill.Error != "")
}

// EnsureGitSurgeon sorgt dafür, dass unter ~/.local/bin/git-surgeon die feste
// Version von git-surgeon liegt. Mit check schreibt es nichts und meldet, was
// ein Lauf täte.
//
// Vier Lagen, in dieser Reihenfolge geprüft; die erste zutreffende
// entscheidet:
//
//  1. Fremde Installation: `git-surgeon` im PATH ist eine andere Datei als
//     das Ziel, oder am Ziel liegt ein Symlink. Nichts wird installiert,
//     ersetzt oder aufgerufen außer --version; der Bericht nennt Pfad,
//     gefundene und erwartete Version und die beiden Wege. Diese Prüfung
//     steht vorn, damit eine fremde Installation ihren Hinweis auch bekommt,
//     wenn ~/.local/bin nicht im PATH liegt.
//  2. ~/.local/bin liegt nicht im PATH: nur der Hinweis darauf, wie bei
//     k-playbook selbst — gleich, ob am Ziel schon etwas liegt.
//  3. Am Ziel liegt nichts: laden, prüfen, installieren.
//  4. Am Ziel liegt eine Datei: älter oder ohne Antwort auf --version wird
//     sie ersetzt, gleich bleibt sie, neuer bleibt sie und wird genannt.
//
// Der Symlink wird eigens geprüft, weil der Vergleich über os.SameFile dem
// Link folgt: Die Installation hinter dem Link gälte als dieselbe Datei, und
// das Ersetzen (rename ersetzt den Link, nicht sein Ziel) verdoppelte sie.
// Das weicht bewusst von k-playbook selbst ab, wo ein Ziel, das ein Symlink
// ist, in Ordnung ist (CheckPath).
//
// Geladen wird in eine temporäre Datei neben dem Ziel, geprüft gegen
// gitSurgeonSums, im Programm entpackt (ohne tar aufzurufen) und atomar
// umbenannt — kein sudo, kein Schreiben außerhalb von ~/.local/bin.
//
// Kein Ausgang ist ein Abbruch: Was nicht geht, steht als Zustand mit Hinweis
// oder Fehler im Bericht, und der Aufrufer läuft weiter.
//
// Der Skill (ensureGitSurgeonSkill) folgt der Installation: nach jedem
// Installieren und Ersetzen, sonst nur, wenn die Skill-Datei fehlt — und nur
// über das verwaltete Binary, nie über eine fremde Installation.
func EnsureGitSurgeon(ctx context.Context, check bool) GitSurgeonReport {
	report := ensureGitSurgeonBinary(ctx, check)
	switch report.State {
	case GitSurgeonInstalled, GitSurgeonReplaced:
		report.Skill = ensureGitSurgeonSkill(report.Target, check, true)
	case GitSurgeonCurrent, GitSurgeonNewer:
		report.Skill = ensureGitSurgeonSkill(report.Target, check, false)
	case GitSurgeonMissing, GitSurgeonOutdated:
		report.Skill = ensureGitSurgeonSkill(report.Target, check, true)
	}
	return report
}

// ensureGitSurgeonBinary ist EnsureGitSurgeon ohne den Skill.
func ensureGitSurgeonBinary(ctx context.Context, check bool) GitSurgeonReport {
	report := GitSurgeonReport{Check: check, Expected: GitSurgeonVersion}

	target, err := gitSurgeonTarget()
	if err != nil {
		report.State = GitSurgeonFailed
		report.Error = "das Installationsziel ist nicht bestimmbar: " + err.Error()
		return report
	}
	report.Target = target
	dir := filepath.Dir(target)

	if foreign, link := foreignGitSurgeon(target); foreign != "" {
		report.State = GitSurgeonForeign
		report.Path = foreign
		report.Found = readGitSurgeonVersion(foreign)
		report.Hint = foreignGitSurgeonHint(link)
		return report
	}

	if !release.DirInPath(dir) {
		report.State = GitSurgeonSkipped
		report.Hint = fmt.Sprintf("%s liegt nicht im PATH; ins Shell-Profil aufnehmen (export PATH=\"%s:$PATH\"), dann %s aufrufen",
			dir, dir, GitSurgeonSetupCommand)
		return report
	}

	report.Path = target
	info, statErr := os.Lstat(target)
	present := statErr == nil
	if present && info.IsDir() {
		report.State = GitSurgeonFailed
		report.Error = target + " ist ein Verzeichnis, keine Datei; nichts wurde ersetzt"
		return report
	}
	if present {
		report.Found = readGitSurgeonVersion(target)
		switch version.Compare(report.Found, GitSurgeonVersion) {
		case version.Equal:
			report.State = GitSurgeonCurrent
			return report
		case version.Newer:
			report.State = GitSurgeonNewer
			return report
		}
	}

	// Was einen Lauf aufhielte, bevor er lädt, gilt auch für die Vorschau:
	// Plattform ohne Asset, abgeschaltete Quelle, ein Ziel eines anderen
	// Benutzers.
	platform := gitSurgeonPlatform()
	expected, supported := gitSurgeonSums[platform]
	if !supported {
		report.State = GitSurgeonSkipped
		report.Hint = fmt.Sprintf("für die Plattform %s gibt es kein Release-Archiv von git-surgeon %s; selbst installieren, etwa mit cargo install git-surgeon",
			platform, GitSurgeonVersion)
		return report
	}
	source := release.CurrentSource()
	report.SourceNote = source.Note()
	if source.Off {
		report.State = GitSurgeonSkipped
		report.Hint = "geladen wird nichts, solange die Release-Quelle abgeschaltet ist"
		return report
	}
	if present {
		if err := ownedByUser(info); err != nil {
			report.State = GitSurgeonFailed
			report.Error = fmt.Sprintf("%s %s; nichts wurde ersetzt", target, err.Error())
			return report
		}
	}

	if check {
		report.State = GitSurgeonMissing
		if present {
			report.State = GitSurgeonOutdated
		}
		return report
	}
	if present {
		report.ForeignPlatform = release.ForeignPlatformKind(target)
	}

	ctx, cancel := context.WithTimeout(ctx, InstallTimeout)
	defer cancel()
	asset := GitSurgeonCommand + "-" + platform + ".tar.gz"
	report.URL = source.GitSurgeonAssetURL("v"+GitSurgeonVersion, asset)
	sum, err := installGitSurgeon(ctx, report.URL, asset, expected, target)
	if err != nil {
		report.State = GitSurgeonFailed
		report.ForeignPlatform = ""
		report.Error = err.Error()
		if ctx.Err() == context.DeadlineExceeded {
			report.Error = fmt.Sprintf("der Download von %s hat nach %s nicht geendet; nichts wurde ersetzt", report.URL, InstallTimeout)
		}
		return report
	}
	report.Sum = sum
	report.State = GitSurgeonInstalled
	if present {
		report.State = GitSurgeonReplaced
	}

	if got := readGitSurgeonVersion(target); got != GitSurgeonVersion {
		// Die Datei trägt die geprüfte Summe, läuft hier aber nicht: Das ist
		// kein Erfolg, auch wenn das Ersetzen gelang.
		report.State = GitSurgeonFailed
		answer := "nicht"
		if got != "" {
			answer = "mit " + got
		}
		report.Error = fmt.Sprintf("%s ist installiert und trägt die geprüfte Summe, antwortet auf --version aber %s statt mit %s",
			target, answer, GitSurgeonVersion)
	}
	return report
}

// gitSurgeonTarget ist das Installationsziel: neben k-playbook selbst.
func gitSurgeonTarget() (string, error) {
	own, err := project.InstallTargetPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(own), GitSurgeonCommand), nil
}

// foreignGitSurgeon nennt den Pfad einer fremden Installation, leer ohne
// eine. link ist das Ziel des Symlinks, wenn am Installationsziel einer liegt.
//
// Gelesen wird der PATH dieses Prozesses; eine Installation, die dort nicht
// steht, sieht der Schritt nicht.
func foreignGitSurgeon(target string) (foreign string, link string) {
	if info, err := os.Lstat(target); err == nil && info.Mode()&os.ModeSymlink != 0 {
		destination, err := os.Readlink(target)
		if err != nil {
			destination = "unlesbar"
		}
		return target, destination
	}
	found := gitSurgeonInPath()
	if found == "" || sameFile(found, target) {
		return "", ""
	}
	return found, ""
}

// gitSurgeonInPath nennt das erste ausführbare git-surgeon in den absoluten
// Einträgen des PATH, leer ohne eines.
//
// Einträge, die vom Arbeitsverzeichnis abhängen (`.`, ein leerer Eintrag, ein
// relativer Pfad), zählen nicht: Eine Datei git-surgeon, die zufällig dort
// liegt, wo der Aufruf steht, ist keine Installation, und exec führte sie
// auch nicht aus (exec.ErrDot) — die Meldung nennte eine fremde Installation
// „ohne Antwort auf --version“. exec.LookPath taugt dafür nicht: Es endet
// beim ersten Treffer, auch bei einem solchen, und verdeckte damit eine
// echte Installation weiter hinten im PATH.
func gitSurgeonInPath() string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, GitSurgeonCommand)
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			continue
		}
		return candidate
	}
	return ""
}

// foreignGitSurgeonHint nennt die beiden Wege bei einer fremden Installation.
func foreignGitSurgeonHint(link string) string {
	what := "git-surgeon ist außerhalb von k-playbook installiert und bleibt unangetastet"
	if link != "" {
		what = "am Installationsziel liegt ein Symlink auf " + link + "; die Installation dahinter bleibt unangetastet"
	}
	return what + ". Entweder dort selbst auf die erwartete Version bringen und den Skill mit " + GitSurgeonSkillCommand() +
		" einrichten, oder die Installation entfernen — dann übernimmt " + GitSurgeonSetupCommand + " beim nächsten Aufruf"
}

// ensureGitSurgeonSkill richtet den Skill über das verwaltete Binary ein:
// immer mit always (nach Installieren und Ersetzen — der Text gehört zur
// Version), sonst nur, wenn eine der Skill-Dateien fehlt. Mit check schreibt
// es nichts und sagt in Pending, ob ein Lauf einrichtete.
//
// Liegt der Skill auch an einem Ort, den k-playbook nicht einrichtet, nennt
// der Bericht ihn unter Other; entfernt wird nichts.
func ensureGitSurgeonSkill(binary string, check bool, always bool) *GitSurgeonSkill {
	skill := &GitSurgeonSkill{}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		skill.Error = "kein Home-Verzeichnis bekannt, der Ort des Skills ist nicht bestimmbar"
		return skill
	}
	missing := false
	for _, relative := range gitSurgeonSkillPaths {
		full := filepath.Join(home, relative)
		skill.Paths = append(skill.Paths, full)
		if info, err := os.Stat(full); err != nil || info.IsDir() {
			missing = true
		}
	}
	for _, relative := range gitSurgeonSkillOther {
		full := filepath.Join(home, relative)
		if _, err := os.Lstat(full); err == nil {
			skill.Other = append(skill.Other, full)
		}
	}
	if !always && !missing {
		return skill
	}
	if check {
		skill.Pending = true
		return skill
	}

	if _, err := runGitSurgeon(binary, gitSurgeonSkillTimeout, append([]string{"install-skill"}, gitSurgeonSkillFlags...)...); err != nil {
		skill.Error = err.Error()
		return skill
	}
	for _, full := range skill.Paths {
		if info, err := os.Stat(full); err != nil || info.IsDir() {
			skill.Error = fmt.Sprintf("%s endete ohne Fehler, aber %s fehlt", GitSurgeonSkillCommand(), full)
			return skill
		}
	}
	skill.Installed = true
	return skill
}

// gitSurgeonVersionOutput ist die Ausgabe von `git-surgeon --version`.
var gitSurgeonVersionOutput = regexp.MustCompile(`^git-surgeon ([0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?)$`)

// readGitSurgeonVersion liest die Version über `<path> --version`. Leer, wenn
// die Datei fehlt, sich nicht ausführen lässt, mit Fehler endet oder etwas
// anderes ausgibt als „git-surgeon X.Y.Z“ — etwa ein Binary der anderen
// Plattform bei geteiltem HOME.
func readGitSurgeonVersion(path string) string {
	output, err := runGitSurgeon(path, versionTimeout, "--version")
	if err != nil {
		return ""
	}
	match := gitSurgeonVersionOutput.FindStringSubmatch(strings.TrimSpace(output))
	if match == nil || !version.Valid(match[1]) {
		return ""
	}
	return match[1]
}

// runGitSurgeon ruft git-surgeon mit Zeitgrenze und ohne dessen
// Update-Prüfung auf und liefert stdout.
func runGitSurgeon(path string, timeout time.Duration, args ...string) (string, error) {
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return "", fmt.Errorf("%s ist keine Datei", path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(withoutServeMarker(os.Environ()), gitSurgeonEnv)
	// Ein Kindprozess, der die Ausgabe offen hält, soll den Aufruf nicht über
	// die Frist hinaus festhalten.
	cmd.WaitDelay = time.Second
	output, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return string(output), fmt.Errorf("%s %s hat nach %s nicht geendet", path, strings.Join(args, " "), timeout)
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			detail := strings.TrimSpace(string(exitErr.Stderr))
			if detail != "" {
				detail = ": " + detail
			}
			return string(output), fmt.Errorf("%s %s endete mit Exit-Code %d%s", path, strings.Join(args, " "), exitErr.ExitCode(), detail)
		}
		return string(output), fmt.Errorf("%s nicht ausführbar: %v", path, err)
	}
	return string(output), nil
}

// ownedByUser prüft, dass die Datei dem Benutzer gehört, unter dem das
// Programm läuft. Eine Datei eines anderen Benutzers unter ~/.local/bin hat
// jemand anderes dort abgelegt; ersetzt wird sie nicht.
func ownedByUser(info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if uid := gitSurgeonUID(); int(stat.Uid) != uid {
		return fmt.Errorf("gehört nicht diesem Benutzer (Besitzer %d, Benutzer %d)", stat.Uid, uid)
	}
	return nil
}

// installGitSurgeon lädt das Archiv unter url in eine temporäre Datei neben
// dem Ziel, prüft es gegen expected, entpackt daraus die Datei git-surgeon
// und benennt sie atomar auf target um. Rückgabe ist die geprüfte sha256 des
// Archivs. Bis zum Umbenennen bleibt das Ziel, wie es war; die temporären
// Dateien sind danach in jedem Fall wieder weg.
func installGitSurgeon(ctx context.Context, url string, asset string, expected string, target string) (string, error) {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("Zielverzeichnis nicht anlegbar: %w", err)
	}

	archive, err := os.CreateTemp(dir, "."+GitSurgeonCommand+".*")
	if err != nil {
		return "", fmt.Errorf("temporäre Datei neben dem Ziel nicht anlegbar — %s ist nicht beschreibbar: %w; nichts wurde ersetzt", dir, err)
	}
	defer func() {
		archive.Close()
		os.Remove(archive.Name())
	}()

	actual, err := downloadGitSurgeon(ctx, url, archive)
	if err != nil {
		return "", err
	}
	if actual != expected {
		return "", &release.ChecksumError{Asset: asset, Expected: expected, Actual: actual}
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("Archiv nicht lesbar: %w", err)
	}

	binary, err := os.CreateTemp(dir, "."+GitSurgeonCommand+".*")
	if err != nil {
		return "", fmt.Errorf("temporäre Datei neben dem Ziel nicht anlegbar: %w; nichts wurde ersetzt", err)
	}
	keep := false
	defer func() {
		binary.Close()
		if !keep {
			os.Remove(binary.Name())
		}
	}()

	if err := extractGitSurgeon(archive, binary, asset); err != nil {
		return "", err
	}
	if err := binary.Close(); err != nil {
		return "", fmt.Errorf("entpackte Datei nicht vollständig geschrieben: %w", err)
	}
	if err := os.Chmod(binary.Name(), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(binary.Name(), target); err != nil {
		return "", fmt.Errorf("Ziel nicht ersetzbar: %w", err)
	}
	keep = true
	return actual, nil
}

// downloadGitSurgeon lädt url nach file und liefert dessen sha256.
func downloadGitSurgeon(ctx context.Context, url string, file *os.File) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", project.InstalledCommandName)
	response, err := release.HTTPClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("%s nicht ladbar: %w; nichts wurde ersetzt", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s nicht ladbar: die Antwort ist %s; nichts wurde ersetzt", url, response.Status)
	}
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, hash), response.Body); err != nil {
		return "", fmt.Errorf("Download von %s abgebrochen: %w; nichts wurde ersetzt", url, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// extractGitSurgeon schreibt die Datei git-surgeon aus dem tar.gz nach out.
// Das Archiv von git-surgeon enthält genau diese eine Datei, ohne
// Unterverzeichnis; gelesen wird nur ein regulärer Eintrag dieses Namens auf
// oberster Ebene.
func extractGitSurgeon(archive io.Reader, out io.Writer, asset string) error {
	unzipped, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("%s ist kein gzip-Archiv: %w; nichts wurde ersetzt", asset, err)
	}
	defer unzipped.Close()

	entries := tar.NewReader(unzipped)
	for {
		header, err := entries.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s enthält keine Datei %s; nichts wurde ersetzt", asset, GitSurgeonCommand)
		}
		if err != nil {
			return fmt.Errorf("%s ist nicht lesbar: %w; nichts wurde ersetzt", asset, err)
		}
		if header.Typeflag != tar.TypeReg || strings.TrimPrefix(header.Name, "./") != GitSurgeonCommand {
			continue
		}
		written, err := io.Copy(out, io.LimitReader(entries, gitSurgeonMaxSize+1))
		if err != nil {
			return fmt.Errorf("%s ist nicht lesbar: %w; nichts wurde ersetzt", asset, err)
		}
		if written > gitSurgeonMaxSize {
			return fmt.Errorf("die Datei %s in %s ist größer als %d MB; nichts wurde ersetzt", GitSurgeonCommand, asset, gitSurgeonMaxSize>>20)
		}
		return nil
	}
}

// Lines formuliert den Bericht als Zeilen, wie `k-playbook git-surgeon` und
// `k-playbook upgrade` sie ausgeben.
func (r GitSurgeonReport) Lines() []string {
	const label = "git-surgeon: "
	lines := []string{}
	if r.SourceNote != "" {
		lines = append(lines, label+r.SourceNote+".")
	}

	found := r.Found
	if found == "" {
		found = "ohne Antwort auf --version"
	}
	switch r.State {
	case GitSurgeonInstalled:
		lines = append(lines, fmt.Sprintf("%s%s installiert nach %s.", label, r.Expected, r.Target))
	case GitSurgeonReplaced:
		lines = append(lines, fmt.Sprintf("%s%s installiert nach %s (vorher: %s).", label, r.Expected, r.Target, found))
	case GitSurgeonCurrent:
		lines = append(lines, fmt.Sprintf("%s%s ist aktuell (%s).", label, r.Expected, r.Target))
	case GitSurgeonNewer:
		lines = append(lines, fmt.Sprintf("%s%s trägt %s, neuer als die erwartete %s; die Datei bleibt, zurückgestuft wird nie.",
			label, r.Target, r.Found, r.Expected))
	case GitSurgeonForeign:
		lines = append(lines, fmt.Sprintf("%sfremde Installation %s (gefunden: %s, erwartet: %s) — %s.",
			label, r.Path, found, r.Expected, strings.TrimSuffix(r.Hint, ".")))
	case GitSurgeonSkipped:
		lines = append(lines, label+"nicht eingerichtet — "+strings.TrimSuffix(r.Hint, ".")+".")
	case GitSurgeonMissing:
		lines = append(lines, fmt.Sprintf("%sfehlt; ein Lauf installierte %s nach %s.", label, r.Expected, r.Target))
	case GitSurgeonOutdated:
		lines = append(lines, fmt.Sprintf("%s%s ist älter als die erwartete %s (gefunden: %s); ein Lauf ersetzte die Datei.",
			label, r.Target, r.Expected, found))
	default:
		lines = append(lines, label+"nicht eingerichtet — "+strings.TrimSuffix(r.Error, ".")+". Nachholen: "+GitSurgeonSetupCommand)
	}

	if r.State == GitSurgeonInstalled || r.State == GitSurgeonReplaced {
		lines = append(lines, "  Geladen: "+r.URL, "  Geprüft gegen die im Programm hinterlegte Prüfsumme: sha256 "+r.Sum)
	}
	if r.ForeignPlatform != "" {
		// Wie bei k-playbook selbst (release.Installed.ForeignNote): In der
		// anderen Umgebung liegt jetzt ein Binary, das dort nicht läuft.
		lines = append(lines, fmt.Sprintf("  Ersetzt wurde ein %s-Binary — offenbar teilen sich Host und Container dasselbe HOME. "+
			"In der anderen Umgebung läuft git-surgeon damit nicht mehr; dort erneut einrichten: %s", r.ForeignPlatform, GitSurgeonSetupCommand))
	}
	if r.Skill != nil {
		lines = append(lines, r.Skill.lines(label)...)
	}
	return lines
}

// lines formuliert den Stand des Skills. Ein vorhandener Skill, an dem nichts
// zu tun war, bekommt keine Zeile.
func (s GitSurgeonSkill) lines(label string) []string {
	lines := []string{}
	paths := strings.Join(s.Paths, ", ")
	switch {
	case s.Error != "":
		lines = append(lines, label+"Skill nicht eingerichtet — "+strings.TrimSuffix(s.Error, ".")+". Nachholen: "+GitSurgeonSetupCommand)
	case s.Installed:
		lines = append(lines, label+"Skill eingerichtet: "+paths+" ("+GitSurgeonSkillCommand()+"); Claude Code und OpenCode lesen ihn dort, in allen Projekten dieses Rechners.")
	case s.Pending:
		lines = append(lines, label+"ein Lauf richtete den Skill ein: "+paths+" ("+GitSurgeonSkillCommand()+").")
	}
	for _, other := range s.Other {
		lines = append(lines, fmt.Sprintf("%sder Skill liegt auch unter %s; OpenCode nimmt diese Fassung statt der eingerichteten. "+
			"k-playbook entfernt nichts aus der Benutzerkonfiguration — das Verzeichnis %s selbst entfernen.", label, other, filepath.Dir(other)))
	}
	return lines
}
