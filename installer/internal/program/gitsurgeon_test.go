package program

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/release"
	"github.com/kascada/k-playbook/installer/internal/release/releasetest"
)

// Die Tests hier stellen git-surgeon als Shell-Skript hin und lassen es von
// einer Ersatzquelle laden (releasetest.Serve, <basis>/git-surgeon/<tag>/…).
// Kein Test lädt das echte Release oder berührt ~/.local/bin dieses Rechners:
// isolate gibt jedem ein eigenes HOME und einen PATH, der nur dessen
// ~/.local/bin und die Systemverzeichnisse trägt.

// gitSurgeonScript ist ein git-surgeon, das auf --version mit version
// antwortet und bei `install-skill --claude` bzw. `--opencode` den Skill unter
// $HOME ablegt wie das echte (ohne Schalter: Exit 1). Der Skill trägt die
// Version und den Wert von GIT_SURGEON_NO_UPDATE_CHECK, mit dem der Aufruf
// kam. Jeder andere Aufruf endet mit 3.
func gitSurgeonScript(version string) string {
	return fmt.Sprintf(`#!/bin/sh
if [ "$1" = --version ]; then echo 'git-surgeon %[1]s'; exit 0; fi
if [ "$1" = install-skill ]; then
  shift
  [ $# -gt 0 ] || exit 1
  for flag in "$@"; do
    case "$flag" in
      --claude) dir="$HOME/.claude/skills/git-surgeon" ;;
      --opencode) dir="$HOME/.config/opencode/skills/git-surgeon" ;;
      *) exit 2 ;;
    esac
    mkdir -p "$dir" && printf 'Skill von %[1]s, update-check=%%s\n' "${GIT_SURGEON_NO_UPDATE_CHECK-unset}" > "$dir/SKILL.md"
  done
  exit 0
fi
exit 3
`, version)
}

// skillContent ist, was gitSurgeonScript(version) als Skill schreibt.
func skillContent(version string) string {
	return "Skill von " + version + ", update-check=1\n"
}

// tarGz packt eine Datei name mit content in ein tar.gz.
func tarGz(t *testing.T, name string, content string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	zipped := gzip.NewWriter(&buffer)
	archive := tar.NewWriter(zipped)
	if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// gitSurgeonAsset ist der Asset-Name dieser Plattform.
func gitSurgeonAsset() string {
	return GitSurgeonCommand + "-" + gitSurgeonPlatform() + ".tar.gz"
}

// expectGitSurgeonSum setzt die erwartete Prüfsumme dieser Plattform für den
// Test und stellt die alte danach wieder her.
func expectGitSurgeonSum(t *testing.T, sum string) {
	t.Helper()
	platform := gitSurgeonPlatform()
	before, had := gitSurgeonSums[platform]
	gitSurgeonSums[platform] = sum
	t.Cleanup(func() {
		if had {
			gitSurgeonSums[platform] = before
			return
		}
		delete(gitSurgeonSums, platform)
	})
}

// serveGitSurgeon stellt eine Ersatzquelle hin, die archive als Release-Archiv
// der festen Version ausliefert, und setzt dessen Summe als die erwartete.
func serveGitSurgeon(t *testing.T, archive []byte) *releasetest.Source {
	t.Helper()
	source := releasetest.Serve(t)
	source.AddGitSurgeon("v"+GitSurgeonVersion, gitSurgeonAsset(), archive)
	sum := sha256.Sum256(archive)
	expectGitSurgeonSum(t, hex.EncodeToString(sum[:]))
	return source
}

// gitSurgeonHome gibt dem Test ein eigenes HOME (isolate) und nennt das Ziel
// ~/.local/bin/git-surgeon darin.
func gitSurgeonHome(t *testing.T) (home string, target string) {
	t.Helper()
	home, own := isolate(t)
	return home, filepath.Join(filepath.Dir(own), GitSurgeonCommand)
}

// leftovers nennt, was im Verzeichnis des Ziels außer dem Ziel selbst liegt.
func leftovers(t *testing.T, target string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		if entry.Name() != filepath.Base(target) {
			names = append(names, entry.Name())
		}
	}
	return names
}

func fileContent(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(content)
}

// Lage: ~/.local/bin im PATH, git-surgeon nirgends — die feste Version wird
// geladen, gegen die hinterlegte Summe geprüft, entpackt und installiert.
func TestGitSurgeonWirdInstalliert(t *testing.T) {
	_, target := gitSurgeonHome(t)
	archive := tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion))
	source := serveGitSurgeon(t, archive)

	report := EnsureGitSurgeon(context.Background(), false)
	if report.State != GitSurgeonInstalled || report.Error != "" {
		t.Fatalf("Bericht = %+v", report)
	}
	if report.Target != target || report.Path != target || report.Expected != GitSurgeonVersion || report.Found != "" {
		t.Errorf("Bericht = %+v", report)
	}
	wantURL := source.URL() + "/git-surgeon/v" + GitSurgeonVersion + "/" + gitSurgeonAsset()
	sum := sha256.Sum256(archive)
	if report.URL != wantURL || report.Sum != hex.EncodeToString(sum[:]) {
		t.Errorf("URL = %q, Sum = %q", report.URL, report.Sum)
	}
	if got := fileContent(t, target); got != gitSurgeonScript(GitSurgeonVersion) {
		t.Errorf("am Ziel liegt %q", got)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("Rechte am Ziel: %v, %v", info, err)
	}
	if rest := leftovers(t, target); len(rest) != 0 {
		t.Errorf("neben dem Ziel blieb etwas liegen: %v", rest)
	}
	lines := strings.Join(report.Lines(), "\n")
	for _, want := range []string{"git-surgeon: " + GitSurgeonVersion + " installiert nach " + target, "Geladen: " + wantURL, "sha256 " + report.Sum, "Release-Quelle ersetzt"} {
		if !strings.Contains(lines, want) {
			t.Errorf("%q fehlt in:\n%s", want, lines)
		}
	}
}

// Lage: der Treffer im PATH ist die Datei am Ziel. Älter wird ersetzt, gleich
// bleibt ohne Abruf, neuer bleibt und wird genannt — zurückgestuft wird nie.
func TestGitSurgeonAmZiel(t *testing.T) {
	for _, fall := range []struct {
		name      string
		before    string
		state     string
		replaced  bool
		wantFound string
		wantLine  string
	}{
		{"älter wird ersetzt", gitSurgeonScript("0.1.3"), GitSurgeonReplaced, true, "0.1.3", "(vorher: 0.1.3)"},
		{"gleich bleibt", gitSurgeonScript(GitSurgeonVersion) + "# vorher\n", GitSurgeonCurrent, false, GitSurgeonVersion, "ist aktuell"},
		{"neuer bleibt", gitSurgeonScript("9.0.0"), GitSurgeonNewer, false, "9.0.0", "zurückgestuft wird nie"},
		{"ohne Antwort auf --version wird ersetzt", "#!/bin/sh\nexit 1\n", GitSurgeonReplaced, true, "", "(vorher: ohne Antwort auf --version)"},
	} {
		t.Run(fall.name, func(t *testing.T) {
			_, target := gitSurgeonHome(t)
			writeExecutable(t, target, fall.before)
			source := serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

			report := EnsureGitSurgeon(context.Background(), false)
			if report.State != fall.state || report.Found != fall.wantFound || report.Path != target {
				t.Fatalf("Bericht = %+v", report)
			}
			want := fall.before
			if fall.replaced {
				want = gitSurgeonScript(GitSurgeonVersion)
			}
			if got := fileContent(t, target); got != want {
				t.Errorf("am Ziel liegt %q", got)
			}
			if !fall.replaced && len(source.Requests()) != 0 {
				t.Errorf("ohne Ersetzen wurde geladen: %v", source.Requests())
			}
			if lines := strings.Join(report.Lines(), "\n"); !strings.Contains(lines, fall.wantLine) {
				t.Errorf("%q fehlt in:\n%s", fall.wantLine, lines)
			}
			if rest := leftovers(t, target); len(rest) != 0 {
				t.Errorf("neben dem Ziel blieb etwas liegen: %v", rest)
			}
		})
	}
}

// Teilen sich Host und DevContainer ein HOME, liegt am Ziel ein Binary der
// anderen Plattform. Es antwortet nicht auf --version und wird ersetzt; der
// Bericht nennt die andere Umgebung.
func TestGitSurgeonErsetztPlattformfremdeDatei(t *testing.T) {
	magic, kind := []byte{0xcf, 0xfa, 0xed, 0xfe}, "macOS"
	if runtime.GOOS == "darwin" {
		magic, kind = []byte{0x7f, 'E', 'L', 'F'}, "Linux"
	}
	_, target := gitSurgeonHome(t)
	writeExecutable(t, target, string(magic)+"kein Programm dieser Plattform")
	serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

	report := EnsureGitSurgeon(context.Background(), false)
	if report.State != GitSurgeonReplaced || report.ForeignPlatform != kind || report.Found != "" {
		t.Fatalf("Bericht = %+v", report)
	}
	if got := fileContent(t, target); got != gitSurgeonScript(GitSurgeonVersion) {
		t.Errorf("am Ziel liegt %q", got)
	}
	lines := strings.Join(report.Lines(), "\n")
	for _, want := range []string{"Ersetzt wurde ein " + kind + "-Binary", "dort erneut einrichten: " + GitSurgeonSetupCommand} {
		if !strings.Contains(lines, want) {
			t.Errorf("%q fehlt in:\n%s", want, lines)
		}
	}
}

// Lage: fremde Installation. Der Treffer im PATH ist eine andere Datei —
// nichts wird installiert, ersetzt oder geladen; der Bericht nennt Pfad,
// gefundene und erwartete Version. Das gilt auch, wenn ~/.local/bin nicht im
// PATH liegt: Die fremde Installation bekommt ihren Hinweis trotzdem.
func TestGitSurgeonFremdeInstallationBleibt(t *testing.T) {
	for _, fall := range []struct {
		name        string
		localInPath bool
	}{
		{"~/.local/bin im PATH", true},
		{"~/.local/bin nicht im PATH", false},
	} {
		t.Run(fall.name, func(t *testing.T) {
			_, target := gitSurgeonHome(t)
			other := filepath.Join(t.TempDir(), "anderswo")
			foreign := filepath.Join(other, GitSurgeonCommand)
			writeExecutable(t, foreign, gitSurgeonScript("0.1.3"))
			entries := []string{other}
			if fall.localInPath {
				entries = append(entries, filepath.Dir(target))
			}
			t.Setenv("PATH", strings.Join(append(entries, "/usr/bin", "/bin"), string(os.PathListSeparator)))
			source := serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

			report := EnsureGitSurgeon(context.Background(), false)
			if report.State != GitSurgeonForeign || report.Path != foreign || report.Found != "0.1.3" || report.Expected != GitSurgeonVersion {
				t.Fatalf("Bericht = %+v", report)
			}
			if _, err := os.Lstat(target); err == nil {
				t.Errorf("neben der fremden Installation wurde nach %s installiert", target)
			}
			if got := fileContent(t, foreign); got != gitSurgeonScript("0.1.3") {
				t.Errorf("die fremde Installation wurde angefasst: %q", got)
			}
			if len(source.Requests()) != 0 {
				t.Errorf("bei fremder Installation wurde geladen: %v", source.Requests())
			}
			lines := strings.Join(report.Lines(), "\n")
			for _, want := range []string{"fremde Installation " + foreign, "gefunden: 0.1.3", "erwartet: " + GitSurgeonVersion, "selbst auf die erwartete Version bringen", "entfernen"} {
				if !strings.Contains(lines, want) {
					t.Errorf("%q fehlt in:\n%s", want, lines)
				}
			}
		})
	}
}

// Ein Symlink am Ziel, der woandershin zeigt, gilt als fremd und bleibt: Der
// Vergleich über os.SameFile folgte dem Link, und das Ersetzen verdoppelte
// die Installation dahinter.
func TestGitSurgeonSymlinkAmZielGiltAlsFremd(t *testing.T) {
	_, target := gitSurgeonHome(t)
	elsewhere := filepath.Join(t.TempDir(), "cargo", "bin", GitSurgeonCommand)
	writeExecutable(t, elsewhere, gitSurgeonScript("0.1.3"))
	if err := os.Symlink(elsewhere, target); err != nil {
		t.Fatal(err)
	}
	source := serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

	report := EnsureGitSurgeon(context.Background(), false)
	if report.State != GitSurgeonForeign || report.Path != target || report.Found != "0.1.3" {
		t.Fatalf("Bericht = %+v", report)
	}
	if info, err := os.Lstat(target); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("der Symlink am Ziel wurde ersetzt: %v, %v", info, err)
	}
	if got := fileContent(t, elsewhere); got != gitSurgeonScript("0.1.3") {
		t.Errorf("die Installation hinter dem Link wurde angefasst: %q", got)
	}
	if len(source.Requests()) != 0 {
		t.Errorf("geladen wurde trotzdem: %v", source.Requests())
	}
	if lines := strings.Join(report.Lines(), "\n"); !strings.Contains(lines, "Symlink auf "+elsewhere) {
		t.Errorf("der Hinweis nennt den Symlink nicht:\n%s", lines)
	}
}

// Lage: ~/.local/bin liegt nicht im PATH. Wie bei k-playbook selbst kommt nur
// der Hinweis auf den PATH — keine Installation, kein Ersetzen, gleich ob am
// Ziel schon etwas liegt.
func TestGitSurgeonOhneLocalBinImPath(t *testing.T) {
	for _, fall := range []struct {
		name   string
		before string
	}{
		{"Datei fehlt", ""},
		{"ältere Datei liegt dort", gitSurgeonScript("0.1.3")},
	} {
		t.Run(fall.name, func(t *testing.T) {
			_, target := gitSurgeonHome(t)
			if fall.before != "" {
				writeExecutable(t, target, fall.before)
			}
			t.Setenv("PATH", "/usr/bin"+string(os.PathListSeparator)+"/bin")
			source := serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

			report := EnsureGitSurgeon(context.Background(), false)
			if report.State != GitSurgeonSkipped || !strings.Contains(report.Hint, "liegt nicht im PATH") {
				t.Fatalf("Bericht = %+v", report)
			}
			if got := fileContent(t, target); got != fall.before {
				t.Errorf("am Ziel liegt %q, erwartet unverändert %q", got, fall.before)
			}
			if len(source.Requests()) != 0 {
				t.Errorf("geladen wurde trotzdem: %v", source.Requests())
			}
			if lines := strings.Join(report.Lines(), "\n"); !strings.Contains(lines, "nicht eingerichtet — "+filepath.Dir(target)+" liegt nicht im PATH") {
				t.Errorf("Zeilen:\n%s", lines)
			}
		})
	}
}

// Was scheitert, ist ein Zustand mit Meldung und kein Abbruch; die Datei am
// Ziel bleibt, wie sie war, und neben ihr bleibt nichts liegen.
func TestGitSurgeonScheitertOhneZuErsetzen(t *testing.T) {
	good := gitSurgeonScript(GitSurgeonVersion)
	for _, fall := range []struct {
		name    string
		prepare func(t *testing.T, target string)
		state   string
		want    string
	}{
		{
			name: "falsche Prüfsumme",
			prepare: func(t *testing.T, _ string) {
				serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, good))
				expectGitSurgeonSum(t, strings.Repeat("0", 64))
			},
			state: GitSurgeonFailed,
			want:  "Prüfsumme weicht ab",
		},
		{
			name: "Archiv ohne die erwartete Datei",
			prepare: func(t *testing.T, _ string) {
				serveGitSurgeon(t, tarGz(t, "etwas-anderes", good))
			},
			state: GitSurgeonFailed,
			want:  "enthält keine Datei " + GitSurgeonCommand,
		},
		{
			name: "die Datei liegt im Archiv in einem Unterverzeichnis",
			prepare: func(t *testing.T, _ string) {
				serveGitSurgeon(t, tarGz(t, "bin/"+GitSurgeonCommand, good))
			},
			state: GitSurgeonFailed,
			want:  "enthält keine Datei " + GitSurgeonCommand,
		},
		{
			name: "kein gzip-Archiv",
			prepare: func(t *testing.T, _ string) {
				serveGitSurgeon(t, []byte("kein Archiv"))
			},
			state: GitSurgeonFailed,
			want:  "kein gzip-Archiv",
		},
		{
			name: "Asset fehlt in der Quelle",
			prepare: func(t *testing.T, _ string) {
				releasetest.Serve(t)
			},
			state: GitSurgeonFailed,
			want:  "404",
		},
		{
			name: "fehlendes Netz",
			prepare: func(t *testing.T, _ string) {
				// Eine Quelle, die keine Verbindung annimmt: Der Port war
				// eben noch belegt und ist wieder geschlossen.
				listener, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				address := listener.Addr().String()
				listener.Close()
				t.Setenv(release.EnvSource, "http://"+address)
			},
			state: GitSurgeonFailed,
			want:  "nicht ladbar",
		},
		{
			name: "Ziel nicht beschreibbar",
			prepare: func(t *testing.T, target string) {
				if os.Getuid() == 0 {
					t.Skip("root schreibt auch in ein Verzeichnis ohne Schreibrecht")
				}
				serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, good))
				dir := filepath.Dir(target)
				if err := os.Chmod(dir, 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(dir, 0o755) })
			},
			state: GitSurgeonFailed,
			want:  "nicht beschreibbar",
		},
		{
			name: "Ziel gehört nicht dem Benutzer",
			prepare: func(t *testing.T, _ string) {
				serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, good))
				before := gitSurgeonUID
				gitSurgeonUID = func() int { return os.Getuid() + 1 }
				t.Cleanup(func() { gitSurgeonUID = before })
			},
			state: GitSurgeonFailed,
			want:  "gehört nicht diesem Benutzer",
		},
		{
			name: "die Datei im Archiv ist größer als die Grenze",
			prepare: func(t *testing.T, _ string) {
				before := gitSurgeonMaxSize
				gitSurgeonMaxSize = 1 << 20
				t.Cleanup(func() { gitSurgeonMaxSize = before })
				serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, good+strings.Repeat("#", 1<<20)))
			},
			state: GitSurgeonFailed,
			want:  "ist größer als 1 MB",
		},
		{
			name: "der Download endet nicht",
			prepare: func(t *testing.T, _ string) {
				source := serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, good))
				source.StallDownloads()
				shortenInstallTimeout(t, 400*time.Millisecond)
			},
			state: GitSurgeonFailed,
			want:  "hat nach 400ms nicht geendet; nichts wurde ersetzt",
		},
		{
			name: "Quelle abgeschaltet",
			prepare: func(t *testing.T, _ string) {
				releasetest.Off(t)
			},
			state: GitSurgeonSkipped,
			want:  "Release-Quelle abgeschaltet",
		},
		{
			name: "nicht unterstützte Plattform",
			prepare: func(t *testing.T, _ string) {
				serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, good))
				before := gitSurgeonPlatform
				gitSurgeonPlatform = func() string { return "plan9-mips" }
				t.Cleanup(func() { gitSurgeonPlatform = before })
			},
			state: GitSurgeonSkipped,
			want:  "für die Plattform plan9-mips gibt es kein Release-Archiv",
		},
	} {
		t.Run(fall.name, func(t *testing.T) {
			_, target := gitSurgeonHome(t)
			before := gitSurgeonScript("0.1.3")
			writeExecutable(t, target, before)
			fall.prepare(t, target)

			report := EnsureGitSurgeon(context.Background(), false)
			if report.State != fall.state {
				t.Fatalf("Zustand = %q, erwartet %q: %+v", report.State, fall.state, report)
			}
			lines := strings.Join(report.Lines(), "\n")
			if !strings.Contains(lines, fall.want) {
				t.Errorf("%q fehlt in:\n%s", fall.want, lines)
			}
			if fall.state == GitSurgeonFailed && !strings.Contains(lines, "Nachholen: "+GitSurgeonSetupCommand) {
				t.Errorf("der Weg zum Nachholen fehlt in:\n%s", lines)
			}
			if got := fileContent(t, target); got != before {
				t.Errorf("am Ziel liegt %q, die Datei wurde ersetzt", got)
			}
			if rest := leftovers(t, target); len(rest) != 0 {
				t.Errorf("neben dem Ziel blieb etwas liegen: %v", rest)
			}
			if report.ForeignPlatform != "" || report.Sum != "" {
				t.Errorf("Bericht nennt ein Ersetzen, das nicht stattfand: %+v", report)
			}
		})
	}
}

// Liegt am Ziel ein Verzeichnis, ist das „gescheitert“ mit Grund — im Lauf wie
// in der Vorschau: Daran scheiterte der Lauf, bevor er lädt. Geladen wird
// nichts, und das Verzeichnis bleibt.
func TestGitSurgeonVerzeichnisAmZiel(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(fmt.Sprintf("check=%v", check), func(t *testing.T) {
			_, target := gitSurgeonHome(t)
			if err := os.Mkdir(target, 0o755); err != nil {
				t.Fatal(err)
			}
			source := serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

			report := EnsureGitSurgeon(context.Background(), check)
			if report.State != GitSurgeonFailed || !report.Failed() || report.Check != check {
				t.Fatalf("Bericht = %+v", report)
			}
			if want := target + " ist ein Verzeichnis, keine Datei"; !strings.Contains(report.Error, want) {
				t.Errorf("%q fehlt in: %s", want, report.Error)
			}
			if report.Skill != nil {
				t.Errorf("ohne verwaltetes Binary wurde der Skill angefasst: %+v", report.Skill)
			}
			if info, err := os.Lstat(target); err != nil || !info.IsDir() {
				t.Errorf("das Verzeichnis am Ziel wurde ersetzt: %v, %v", info, err)
			}
			if len(source.Requests()) != 0 {
				t.Errorf("geladen wurde trotzdem: %v", source.Requests())
			}
			if rest := leftovers(t, target); len(rest) != 0 {
				t.Errorf("neben dem Ziel blieb etwas liegen: %v", rest)
			}
		})
	}
}

// Ein PATH-Eintrag, der vom Arbeitsverzeichnis abhängt (`.` oder ein leerer
// Eintrag), macht eine Datei git-surgeon im Arbeitsverzeichnis nicht zur
// fremden Installation: Der Schritt installiert wie sonst. Eine echte fremde
// Installation weiter hinten im PATH bekommt ihren Hinweis trotzdem, mit
// ihrem absoluten Pfad und ihrer Version.
func TestGitSurgeonPunktImPathIstKeineInstallation(t *testing.T) {
	inCwd := gitSurgeonScript("0.1.3")
	for _, fall := range []struct {
		name    string
		entry   string
		foreign bool
	}{
		{"Punkt vorn", ".", false},
		{"leerer Eintrag vorn", "", false},
		{"Punkt vorn, fremde Installation dahinter", ".", true},
	} {
		t.Run(fall.name, func(t *testing.T) {
			_, target := gitSurgeonHome(t)
			cwd := t.TempDir()
			writeExecutable(t, filepath.Join(cwd, GitSurgeonCommand), inCwd)
			t.Chdir(cwd)

			entries := []string{fall.entry}
			foreign := ""
			if fall.foreign {
				foreign = filepath.Join(t.TempDir(), "anderswo", GitSurgeonCommand)
				writeExecutable(t, foreign, gitSurgeonScript("0.1.5"))
				entries = append(entries, filepath.Dir(foreign))
			}
			entries = append(entries, filepath.Dir(target), "/usr/bin", "/bin")
			t.Setenv("PATH", strings.Join(entries, string(os.PathListSeparator)))
			source := serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

			report := EnsureGitSurgeon(context.Background(), false)
			if got := fileContent(t, filepath.Join(cwd, GitSurgeonCommand)); got != inCwd {
				t.Errorf("die Datei im Arbeitsverzeichnis wurde angefasst: %q", got)
			}
			if fall.foreign {
				if report.State != GitSurgeonForeign || report.Path != foreign || report.Found != "0.1.5" {
					t.Fatalf("Bericht = %+v", report)
				}
				if len(source.Requests()) != 0 {
					t.Errorf("bei fremder Installation wurde geladen: %v", source.Requests())
				}
				return
			}
			if report.State != GitSurgeonInstalled || report.Path != target {
				t.Fatalf("Bericht = %+v", report)
			}
			if got := fileContent(t, target); got != gitSurgeonScript(GitSurgeonVersion) {
				t.Errorf("am Ziel liegt %q", got)
			}
		})
	}
}

// Die installierte Datei trägt die geprüfte Summe, läuft hier aber nicht: Das
// ist „gescheitert“ mit Grund, kein stiller Erfolg.
func TestGitSurgeonInstalliertAberNichtLauffaehig(t *testing.T) {
	_, target := gitSurgeonHome(t)
	serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, "#!/bin/sh\nexit 1\n"))

	report := EnsureGitSurgeon(context.Background(), false)
	if report.State != GitSurgeonFailed || !strings.Contains(report.Error, "antwortet auf --version aber nicht") {
		t.Fatalf("Bericht = %+v", report)
	}
	if got := fileContent(t, target); got != "#!/bin/sh\nexit 1\n" {
		t.Errorf("am Ziel liegt %q", got)
	}
}

// Mit check wird nichts geschrieben und nichts geladen; der Bericht sagt, was
// ein Lauf täte.
func TestGitSurgeonCheckSchreibtNichts(t *testing.T) {
	for _, fall := range []struct {
		name   string
		before string
		state  string
		want   string
	}{
		{"fehlt", "", GitSurgeonMissing, "fehlt; ein Lauf installierte " + GitSurgeonVersion},
		{"älter", gitSurgeonScript("0.1.3"), GitSurgeonOutdated, "ein Lauf ersetzte die Datei"},
		{"gleich", gitSurgeonScript(GitSurgeonVersion), GitSurgeonCurrent, "ist aktuell"},
	} {
		t.Run(fall.name, func(t *testing.T) {
			_, target := gitSurgeonHome(t)
			if fall.before != "" {
				writeExecutable(t, target, fall.before)
			}
			source := serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

			report := EnsureGitSurgeon(context.Background(), true)
			if report.State != fall.state || !report.Check {
				t.Fatalf("Bericht = %+v", report)
			}
			if got := fileContent(t, target); got != fall.before {
				t.Errorf("am Ziel liegt %q, erwartet unverändert %q", got, fall.before)
			}
			if len(source.Requests()) != 0 {
				t.Errorf("mit check wurde geladen: %v", source.Requests())
			}
			if lines := strings.Join(report.Lines(), "\n"); !strings.Contains(lines, fall.want) {
				t.Errorf("%q fehlt in:\n%s", fall.want, lines)
			}
		})
	}
}

// Die vier hinterlegten Prüfsummen haben die Form einer sha256, und jede
// Release-Plattform von k-playbook hat eine.
func TestGitSurgeonPruefsummenJePlattform(t *testing.T) {
	for _, platform := range []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"} {
		sum := gitSurgeonSums[platform]
		if len(sum) != 64 || strings.Trim(sum, "0123456789abcdef") != "" {
			t.Errorf("Prüfsumme für %s: %q", platform, sum)
		}
	}
	if len(gitSurgeonSums) != 4 {
		t.Errorf("erwartet vier Plattformen, hinterlegt sind %d", len(gitSurgeonSums))
	}
}

// Nach dem Installieren richtet der Schritt den Skill über das verwaltete
// Binary ein: `install-skill --claude`, mit abgeschalteter Update-Prüfung. Der
// Skill liegt danach unter ~/.claude/skills/git-surgeon/ und nur dort.
func TestGitSurgeonSkillNachInstallation(t *testing.T) {
	home, _ := gitSurgeonHome(t)
	serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

	report := EnsureGitSurgeon(context.Background(), false)
	if report.State != GitSurgeonInstalled || report.Skill == nil || !report.Skill.Installed || report.Failed() {
		t.Fatalf("Bericht = %+v, Skill = %+v", report, report.Skill)
	}
	skill := filepath.Join(home, ".claude", "skills", GitSurgeonCommand, "SKILL.md")
	if len(report.Skill.Paths) != 1 || report.Skill.Paths[0] != skill {
		t.Errorf("Pfade = %v", report.Skill.Paths)
	}
	if got := fileContent(t, skill); got != skillContent(GitSurgeonVersion) {
		t.Errorf("Skill = %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "opencode", "skills")); err == nil {
		t.Errorf("der Skill wurde auch für OpenCode abgelegt — er läge dort doppelt")
	}
	lines := strings.Join(report.Lines(), "\n")
	for _, want := range []string{"Skill eingerichtet: " + skill, "git-surgeon install-skill --claude"} {
		if !strings.Contains(lines, want) {
			t.Errorf("%q fehlt in:\n%s", want, lines)
		}
	}
}

// Ohne Ersetzen wird der Skill nur eingerichtet, wenn die Skill-Datei fehlt;
// nach einem Ersetzen immer, weil der Text zur Version gehört.
func TestGitSurgeonSkillFolgtDerInstallation(t *testing.T) {
	const old = "alter Skill\n"
	for _, fall := range []struct {
		name        string
		binary      string
		skillBefore string
		state       string
		installed   bool
		skillAfter  string
	}{
		{"gleich, Skill vorhanden: bleibt", gitSurgeonScript(GitSurgeonVersion), old, GitSurgeonCurrent, false, old},
		{"gleich, Skill fehlt: eingerichtet", gitSurgeonScript(GitSurgeonVersion), "", GitSurgeonCurrent, true, skillContent(GitSurgeonVersion)},
		{"neuer, Skill vorhanden: bleibt", gitSurgeonScript("9.0.0"), old, GitSurgeonNewer, false, old},
		{"neuer, Skill fehlt: eingerichtet vom neueren Binary", gitSurgeonScript("9.0.0"), "", GitSurgeonNewer, true, skillContent("9.0.0")},
		{"älter, Skill vorhanden: ersetzt und neu eingerichtet", gitSurgeonScript("0.1.3"), old, GitSurgeonReplaced, true, skillContent(GitSurgeonVersion)},
	} {
		t.Run(fall.name, func(t *testing.T) {
			home, target := gitSurgeonHome(t)
			writeExecutable(t, target, fall.binary)
			skill := filepath.Join(home, ".claude", "skills", GitSurgeonCommand, "SKILL.md")
			if fall.skillBefore != "" {
				writeExecutable(t, skill, fall.skillBefore)
			}
			serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

			report := EnsureGitSurgeon(context.Background(), false)
			if report.State != fall.state || report.Skill == nil || report.Skill.Installed != fall.installed || report.Failed() {
				t.Fatalf("Bericht = %+v, Skill = %+v", report, report.Skill)
			}
			if got := fileContent(t, skill); got != fall.skillAfter {
				t.Errorf("Skill = %q, erwartet %q", got, fall.skillAfter)
			}
			if lines := strings.Join(report.Lines(), "\n"); strings.Contains(lines, "Skill eingerichtet") != fall.installed {
				t.Errorf("Zeilen:\n%s", lines)
			}
		})
	}
}

// Bei einer fremden Installation ruft k-playbook install-skill nicht auf; der
// Hinweis nennt den Aufruf mit denselben Schaltern. Ohne ~/.local/bin im PATH
// gibt es ebenfalls keinen Skill.
func TestGitSurgeonKeinSkillOhneVerwaltetesBinary(t *testing.T) {
	t.Run("fremde Installation", func(t *testing.T) {
		home, target := gitSurgeonHome(t)
		other := filepath.Join(t.TempDir(), "anderswo")
		writeExecutable(t, filepath.Join(other, GitSurgeonCommand), gitSurgeonScript("0.1.3"))
		t.Setenv("PATH", strings.Join([]string{other, filepath.Dir(target), "/usr/bin", "/bin"}, string(os.PathListSeparator)))

		report := EnsureGitSurgeon(context.Background(), false)
		if report.State != GitSurgeonForeign || report.Skill != nil || report.Failed() {
			t.Fatalf("Bericht = %+v, Skill = %+v", report, report.Skill)
		}
		if _, err := os.Stat(filepath.Join(home, ".claude")); err == nil {
			t.Errorf("install-skill wurde über die fremde Installation aufgerufen")
		}
		if lines := strings.Join(report.Lines(), "\n"); !strings.Contains(lines, "den Skill mit git-surgeon install-skill --claude einrichten") {
			t.Errorf("der Hinweis nennt install-skill nicht mit den Schaltern:\n%s", lines)
		}
	})

	t.Run("~/.local/bin nicht im PATH", func(t *testing.T) {
		home, target := gitSurgeonHome(t)
		writeExecutable(t, target, gitSurgeonScript(GitSurgeonVersion))
		t.Setenv("PATH", "/usr/bin"+string(os.PathListSeparator)+"/bin")

		report := EnsureGitSurgeon(context.Background(), false)
		if report.State != GitSurgeonSkipped || report.Skill != nil {
			t.Fatalf("Bericht = %+v, Skill = %+v", report, report.Skill)
		}
		if _, err := os.Stat(filepath.Join(home, ".claude")); err == nil {
			t.Errorf("der Skill wurde trotzdem eingerichtet")
		}
	})
}

// Liegt der Skill auch an dem Ort, den k-playbook nicht einrichtet, bleibt er
// dort: Der Bericht nennt ihn mit Pfad und dem Weg.
func TestGitSurgeonSkillAmAnderenOrtWirdGemeldet(t *testing.T) {
	home, target := gitSurgeonHome(t)
	writeExecutable(t, target, gitSurgeonScript(GitSurgeonVersion))
	other := filepath.Join(home, ".config", "opencode", "skills", GitSurgeonCommand, "SKILL.md")
	writeExecutable(t, other, "von Hand\n")

	report := EnsureGitSurgeon(context.Background(), false)
	if report.Skill == nil || len(report.Skill.Other) != 1 || report.Skill.Other[0] != other || report.Failed() {
		t.Fatalf("Skill = %+v", report.Skill)
	}
	if got := fileContent(t, other); got != "von Hand\n" {
		t.Errorf("der Skill am anderen Ort wurde angefasst: %q", got)
	}
	lines := strings.Join(report.Lines(), "\n")
	for _, want := range []string{"der Skill liegt auch unter " + other, "das Verzeichnis " + filepath.Dir(other) + " selbst entfernen"} {
		if !strings.Contains(lines, want) {
			t.Errorf("%q fehlt in:\n%s", want, lines)
		}
	}
}

// Scheitert install-skill, bleibt die Installation stehen, und der Bericht
// gilt als gescheitert und nennt den Grund.
func TestGitSurgeonSkillScheitert(t *testing.T) {
	_, target := gitSurgeonHome(t)
	broken := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'git-surgeon " + GitSurgeonVersion + "'; exit 0; fi\necho 'kein Platz' >&2\nexit 1\n"
	writeExecutable(t, target, broken)

	report := EnsureGitSurgeon(context.Background(), false)
	if report.State != GitSurgeonCurrent || report.Skill == nil || report.Skill.Installed || !report.Failed() {
		t.Fatalf("Bericht = %+v, Skill = %+v", report, report.Skill)
	}
	lines := strings.Join(report.Lines(), "\n")
	for _, want := range []string{"Skill nicht eingerichtet", "Exit-Code 1", "kein Platz", "Nachholen: " + GitSurgeonSetupCommand} {
		if !strings.Contains(lines, want) {
			t.Errorf("%q fehlt in:\n%s", want, lines)
		}
	}
}

// Mit check wird auch der Skill nicht geschrieben; der Bericht sagt, ob ein
// Lauf ihn einrichtete.
func TestGitSurgeonCheckSkill(t *testing.T) {
	for _, fall := range []struct {
		name    string
		binary  string
		skill   bool
		pending bool
	}{
		{"git-surgeon fehlt", "", false, true},
		{"aktuell, Skill fehlt", gitSurgeonScript(GitSurgeonVersion), false, true},
		{"aktuell, Skill vorhanden", gitSurgeonScript(GitSurgeonVersion), true, false},
		{"älter, Skill vorhanden", gitSurgeonScript("0.1.3"), true, true},
	} {
		t.Run(fall.name, func(t *testing.T) {
			home, target := gitSurgeonHome(t)
			if fall.binary != "" {
				writeExecutable(t, target, fall.binary)
			}
			skill := filepath.Join(home, ".claude", "skills", GitSurgeonCommand, "SKILL.md")
			if fall.skill {
				writeExecutable(t, skill, "vorher\n")
			}
			serveGitSurgeon(t, tarGz(t, GitSurgeonCommand, gitSurgeonScript(GitSurgeonVersion)))

			report := EnsureGitSurgeon(context.Background(), true)
			if report.Skill == nil || report.Skill.Pending != fall.pending || report.Skill.Installed {
				t.Fatalf("Bericht = %+v, Skill = %+v", report, report.Skill)
			}
			want := ""
			if fall.skill {
				want = "vorher\n"
			}
			if got := fileContent(t, skill); got != want {
				t.Errorf("Skill = %q, mit check wurde geschrieben", got)
			}
			if lines := strings.Join(report.Lines(), "\n"); strings.Contains(lines, "ein Lauf richtete den Skill ein") != fall.pending {
				t.Errorf("Zeilen:\n%s", lines)
			}
		})
	}
}
