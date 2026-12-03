package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/project"
	"github.com/kascada/k-playbook/installer/internal/project/defaultstest"
)

// readProject legt ein Projekt mit beiden Ebenen unter instructions/ an und
// macht es zum Arbeitsverzeichnis.
func readProject(t *testing.T) string {
	t.Helper()

	root := todoProject(t)
	files := map[string]string{
		"test-defaults/instructions/always/010-a.md":               "---\ntitle: A\n---\n\n## A\n",
		"test-defaults/instructions/always/100-b.md":               "## B mitgeliefert\n",
		"test-defaults/instructions/always/200-c.md":               "## C\n",
		"test-defaults/instructions/on-demand/thema.md":            "---\ntitle: Thema\ndescription: D\n---\n\n## Thema\n",
		"test-collection/k-playbook/instructions/always/100-b.md":  "## B lokal\n\nText.\n",
		"test-collection/k-playbook/instructions/always/200-c.md":  "# Abgeschaltet\n",
		"test-collection/k-playbook/instructions/always/notiz.md":  "## Notiz\n\nText.\n",
		"test-collection/k-playbook/instructions/on-demand/aus.md": "",
		"test-defaults/instructions/on-demand/aus.md":              "## Aus\n",
		"k-playbook/commands/k-upgrade.md":                         "---\ndescription: Hülle\n---\n\n# k-upgrade\n\nHülle\n",
		"test-defaults/commands/k-upgrade.md":                      "# k-upgrade\n\nText aus defaults.\n",
		"test-defaults/commands/k-gui.md":                          "# k-gui\n\nText aus defaults.\n",
		".k-playbook/commands/k-gui.md":                            "# k-gui\n\nlokal\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("%s anlegen: %v", filepath.Dir(full), err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("%s schreiben: %v", rel, err)
		}
	}
	return root
}

// runReadCaptured führt das Subkommando aus und fängt stdout und stderr ab.
func runReadCaptured(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	dir := t.TempDir()
	stdoutFile, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatalf("Ausgabedatei: %v", err)
	}
	stderrFile, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatalf("Fehlerdatei: %v", err)
	}
	beforeOut, beforeErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = stdoutFile, stderrFile
	runErr := runRead(args)
	os.Stdout, os.Stderr = beforeOut, beforeErr
	stdoutFile.Close()
	stderrFile.Close()

	stdout, err := os.ReadFile(stdoutFile.Name())
	if err != nil {
		t.Fatalf("Ausgabe lesen: %v", err)
	}
	stderr, err := os.ReadFile(stderrFile.Name())
	if err != nil {
		t.Fatalf("Fehlerausgabe lesen: %v", err)
	}
	return string(stdout), string(stderr), runErr
}

func TestReadBautVerzeichnisZusammen(t *testing.T) {
	readProject(t)

	stdout, stderr, err := runReadCaptured(t, "k-playbook:/instructions/always/")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if stdout != "## A\n\n## B lokal\n\nText.\n" {
		t.Errorf("stdout: %q", stdout)
	}
	if !strings.Contains(stderr, "notiz.md") {
		t.Errorf("Datei ohne Ziffer nicht auf stderr gemeldet: %q", stderr)
	}
}

func TestReadAbgeschalteteDateiIstKeinFehler(t *testing.T) {
	readProject(t)

	stdout, stderr, err := runReadCaptured(t, "k-playbook:/instructions/on-demand/aus.md")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if stdout != "" {
		t.Errorf("stdout bei abgeschalteter Datei: %q", stdout)
	}
	if !strings.Contains(stderr, "abgeschaltet") {
		t.Errorf("Hinweis fehlt auf stderr: %q", stderr)
	}
}

func TestReadJSON(t *testing.T) {
	readProject(t)

	stdout, _, err := runReadCaptured(t, "k-playbook:/instructions/on-demand/thema.md", "--json")
	if err != nil {
		t.Fatalf("read --json: %v", err)
	}
	var result project.DocResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("kein JSON: %v — %s", err, stdout)
	}
	if result.Content != "---\ntitle: Thema\ndescription: D\n---\n\n## Thema\n" || result.Disabled || result.Directory {
		t.Errorf("Antwort: %+v", result)
	}
	if len(result.Parts) != 1 || result.Parts[0].Origin != "dist" || result.Parts[0].Location != "" {
		t.Errorf("parts: %+v", result.Parts)
	}

	// Projekteigene Teile nennen ihren Ort in der Collection — die
	// abgeschaltete Datei wie jeder Teil des zusammengebauten Verzeichnisses.
	stdout, _, err = runReadCaptured(t, "k-playbook:/instructions/on-demand/aus.md", "--json")
	if err != nil {
		t.Fatalf("read --json aus.md: %v", err)
	}
	result = project.DocResult{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("kein JSON: %v — %s", err, stdout)
	}
	if !result.Disabled || len(result.Parts) != 1 || result.Parts[0].Location != "keph:/k-playbook/instructions/on-demand/aus.md" ||
		!strings.Contains(stdout, `"location": "keph:/k-playbook/instructions/on-demand/aus.md"`) {
		t.Errorf("aus.md: %s", stdout)
	}
	stdout, _, err = runReadCaptured(t, "k-playbook:/instructions/always/", "--json")
	if err != nil {
		t.Fatalf("read --json always/: %v", err)
	}
	result = project.DocResult{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("kein JSON: %v — %s", err, stdout)
	}
	locations := map[string]string{}
	for _, part := range result.Parts {
		locations[part.Name] = part.Location
	}
	want := map[string]string{
		"010-a.md": "",
		"100-b.md": "keph:/k-playbook/instructions/always/100-b.md",
		"200-c.md": "keph:/k-playbook/instructions/always/200-c.md",
	}
	if !reflect.DeepEqual(locations, want) {
		t.Errorf("Orte der Teile: %v, erwartet %v", locations, want)
	}
}

func TestReadUnbekannterVerweisIstFehler(t *testing.T) {
	readProject(t)

	_, _, err := runReadCaptured(t, "k-playbook:/instructions/on-demand/fehlt.md")
	if err == nil || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("unbekannter Verweis: %v", err)
	}
	// Datei wie ein Verzeichnis behandelt: unbekannt, kein Systemfehler.
	_, _, err = runReadCaptured(t, "k-playbook:/instructions/always/010-a.md/x.md")
	if err == nil || !strings.Contains(err.Error(), "not_found") || strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("…/010-a.md/x.md: %v", err)
	}
	// Mit „/" am Ende fehlt der Dateiname — wie bei einem Verzeichnis, das
	// nicht zusammengebaut wird.
	for _, ref := range []string{
		"k-playbook:/instructions/always/010-a.md/",
		"k-playbook:/instructions/always/100-b.md/",
		"k-playbook:/instructions/on-demand/",
	} {
		_, _, err = runReadCaptured(t, ref)
		if err == nil || !strings.Contains(err.Error(), "(invalid_input)") || !strings.Contains(err.Error(), "Dateiname fehlt") {
			t.Fatalf("%s: %v", ref, err)
		}
	}
	// Ohne Anbindung ist die Collection nicht erreichbar; der Node wird nicht
	// gefragt.
	_, _, err = runReadCaptured(t, "keph:/manual/abc.md")
	if err == nil || !strings.Contains(err.Error(), "(kephalaion_unavailable)") {
		t.Fatalf("keph: %v", err)
	}
}

// Der Text eines Commands kommt aus defaults/commands/, nicht aus der Hülle
// oben in commands/; lokal ersetzt (Task 092).
func TestReadLiestCommandTextAusDefaults(t *testing.T) {
	readProject(t)

	stdout, stderr, err := runReadCaptured(t, "k-playbook:/commands/k-upgrade.md")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if stdout != "# k-upgrade\n\nText aus defaults.\n" || stderr != "" {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}
	stdout, _, err = runReadCaptured(t, "k-playbook:/commands/k-gui.md", "--json")
	if err != nil {
		t.Fatalf("read --json: %v", err)
	}
	var result project.DocResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("kein JSON: %v — %s", err, stdout)
	}
	if result.Content != "# k-gui\n\nlokal\n" || len(result.Parts) != 1 || result.Parts[0].Origin != "override" {
		t.Errorf("Antwort: %+v", result)
	}

	_, _, err = runReadCaptured(t, "k-playbook:/commands/")
	if err == nil || !strings.Contains(err.Error(), "(invalid_input)") || !strings.Contains(err.Error(), "Dateiname fehlt") {
		t.Fatalf("commands/ mit / am Ende: %v", err)
	}
	_, _, err = runReadCaptured(t, "k-playbook:/checks/check_x.sh")
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("checks: %v", err)
	}
}

// project: liest eine Datei des Projekts ab der Wurzel (dem Verzeichnis von
// K-PLAYBOOK.yaml), ohne Überlagerung.
func TestReadLiestProjektdatei(t *testing.T) {
	root := readProject(t)
	for rel, content := range map[string]string{
		"scripts/123.sh":         "#!/bin/sh\necho hallo\n",
		"notizen/docs/README.md": "# Doku\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	stdout, stderr, err := runReadCaptured(t, "project:/scripts/123.sh")
	if err != nil || stdout != "#!/bin/sh\necho hallo\n" || stderr != "" {
		t.Fatalf("read project: %v — stdout %q, stderr %q", err, stdout, stderr)
	}
	stdout, _, err = runReadCaptured(t, "project:/notizen/docs/README.md", "--json")
	if err != nil {
		t.Fatalf("read --json: %v", err)
	}
	var result project.DocResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("kein JSON: %v — %s", err, stdout)
	}
	if result.Content != "# Doku\n" || len(result.Parts) != 1 || result.Parts[0].Origin != "project" || result.Disabled {
		t.Errorf("Antwort: %+v", result)
	}

	_, _, err = runReadCaptured(t, "project:/scripts/fehlt.sh")
	if err == nil || !strings.Contains(err.Error(), "(not_found)") {
		t.Fatalf("fehlende Projektdatei: %v", err)
	}
	_, _, err = runReadCaptured(t, "project:/scripts/")
	if err == nil || !strings.Contains(err.Error(), "(invalid_input)") || !strings.Contains(err.Error(), "Dateiname fehlt") {
		t.Fatalf("project: mit / am Ende: %v", err)
	}
}

func TestReadHilfeIstFolgenlos(t *testing.T) {
	for _, args := range [][]string{{}, {"--help"}} {
		stdout, _, err := runReadCaptured(t, args...)
		if err != nil || !strings.Contains(stdout, "k-playbook read <verweis>") {
			t.Errorf("read %v: %v — %q", args, err, stdout)
		}
	}
}

// Includes: eingesetzt, mit --raw roh, Zyklus als Fehler mit Code, --json mit
// includes.
func TestReadSetztIncludesEin(t *testing.T) {
	root := readProject(t)
	for rel, content := range map[string]string{
		"test-defaults/includes/context.md":                             "---\ntitle: Kontext\n---\n\n## Kontext\n\nBaustein.\n",
		"test-defaults/commands/k-danke.md":                             "# k-danke\n\ninclude: k-playbook:/includes/context.md\n",
		"test-defaults/commands/verschachtelt.md":                       "# V\n\ninclude: k-danke.md\n",
		"test-defaults/commands/zyklus-a.md":                            "include: zyklus-b.md\n",
		"test-defaults/commands/zyklus-b.md":                            "include: zyklus-a.md\n",
		"test-collection/k-playbook/instructions/always/1000-kaputt.md": "## Kaputt\n\ninclude: fehlt.md\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	stdout, stderr, err := runReadCaptured(t, "k-playbook:/commands/verschachtelt.md")
	if err != nil || stdout != "# V\n\n# k-danke\n\n## Kontext\n\nBaustein.\n" || stderr != "" {
		t.Fatalf("verschachtelt: %v — stdout %q, stderr %q", err, stdout, stderr)
	}
	stdout, _, err = runReadCaptured(t, "k-playbook:/commands/verschachtelt.md", "--raw")
	if err != nil || stdout != "# V\n\ninclude: k-danke.md\n" {
		t.Fatalf("--raw: %v — %q", err, stdout)
	}
	_, _, err = runReadCaptured(t, "k-playbook:/commands/zyklus-a.md")
	if err == nil || !strings.Contains(err.Error(), "(include_cycle)") || !strings.Contains(err.Error(), "Include-Kette") {
		t.Fatalf("Zyklus: %v", err)
	}
	if _, _, err = runReadCaptured(t, "k-playbook:/commands/zyklus-a.md", "--raw"); err != nil {
		t.Fatalf("Zyklus roh: %v", err)
	}

	stdout, _, err = runReadCaptured(t, "k-playbook:/commands/verschachtelt.md", "--json")
	if err != nil {
		t.Fatalf("read --json: %v", err)
	}
	var result project.DocResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("kein JSON: %v — %s", err, stdout)
	}
	if len(result.Includes) != 2 || result.Includes[0].Ref != "k-playbook:/commands/k-danke.md" || result.Includes[0].Depth != 1 ||
		result.Includes[1].Ref != "k-playbook:/includes/context.md" || result.Includes[1].Depth != 2 || result.Includes[1].Origin != "dist" {
		t.Errorf("includes: %+v", result.Includes)
	}
	// Im zusammengebauten Verzeichnis fällt nur der kaputte Teil aus; der
	// Hinweis steht auf stderr, Exit 0.
	stdout, stderr, err = runReadCaptured(t, "k-playbook:/instructions/always/")
	if err != nil || stdout != "## A\n\n## B lokal\n\nText.\n" {
		t.Fatalf("Verzeichnis mit kaputtem Teil: %v — %q", err, stdout)
	}
	if !strings.Contains(stderr, "1000-kaputt.md") || !strings.Contains(stderr, "Include-Kette") {
		t.Errorf("Hinweis fehlt auf stderr: %q", stderr)
	}
	// Die Sorten includes/ und testdata/ stehen nicht in der Hilfe.
	stdout, _, _ = runReadCaptured(t, "--help")
	if strings.Contains(stdout, "includes/") || strings.Contains(stdout, "testdata/") {
		t.Errorf("Hilfe nennt Sorten für Leser, die keine sind: %q", stdout)
	}
	if !strings.Contains(stdout, "--raw") || !strings.Contains(stdout, "project:/") || !strings.Contains(stdout, "keph:/") {
		t.Errorf("Hilfe ohne --raw oder Präfixe: %q", stdout)
	}
}

// Der Arbeitsstand defaults/ des Repos als mitgelieferte Ebene eines
// Testprojekts: `k-playbook read` zeigt /k-upgrade mit eingesetztem Rumpf von
// _shared/erster-schritt.md, mit --raw die Include-Zeile (Task 094). Die
// Installation daneben trägt den vorigen Stand und taugt nicht als Abnahme.
func TestReadKUpgradeAusDefaultsMitInclude(t *testing.T) {
	// Den Repo-Pfad vor dem Wechsel ins Testprojekt auflösen.
	repoDefaults, err := filepath.Abs(filepath.Join("..", "..", "..", "defaults"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repoDefaults, "commands", "_shared", "erster-schritt.md")); err != nil {
		t.Fatalf("defaults/commands/_shared/erster-schritt.md im Repo nicht gefunden: %v", err)
	}
	root := todoProject(t)
	if err := os.Symlink(repoDefaults, filepath.Join(root, defaultstest.DefaultsDir)); err != nil {
		t.Skipf("Symlink nicht möglich: %v", err)
	}

	stdout, stderr, err := runReadCaptured(t, "k-playbook:/commands/k-upgrade.md")
	if err != nil || stderr != "" {
		t.Fatalf("read: %v — stderr %q", err, stderr)
	}
	for _, want := range []string{"# k-upgrade\n", "Liegt das Briefing in dieser Sitzung vor, nimm es.", "\n    K_PLAYBOOK_VIA_COMMAND=1 k-playbook upgrade\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("eingesetzter Text ohne %q:\n%s", want, stdout)
		}
	}
	for _, absent := range []string{"\ninclude: _shared/erster-schritt.md\n", "title: Erster Schritt", "k-playbook context"} {
		if strings.Contains(stdout, absent) {
			t.Errorf("eingesetzter Text enthält %q:\n%s", absent, stdout)
		}
	}

	raw, _, err := runReadCaptured(t, "k-playbook:/commands/k-upgrade.md", "--raw")
	if err != nil {
		t.Fatalf("read --raw: %v", err)
	}
	if !strings.Contains(raw, "\ninclude: _shared/erster-schritt.md\n") || strings.Contains(raw, "Liegt das Briefing") {
		t.Errorf("--raw zeigt nicht die Include-Zeile:\n%s", raw)
	}

	stdout, _, err = runReadCaptured(t, "k-playbook:/commands/k-upgrade.md", "--json")
	if err != nil {
		t.Fatalf("read --json: %v", err)
	}
	var result project.DocResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("kein JSON: %v — %s", err, stdout)
	}
	if len(result.Includes) != 1 || result.Includes[0].Ref != "k-playbook:/commands/_shared/erster-schritt.md" || result.Includes[0].Depth != 1 || result.Includes[0].Origin != "dist" {
		t.Errorf("includes: %+v", result.Includes)
	}
}

func TestReadZeilenUndAbschnitt(t *testing.T) {
	readProject(t)

	stdout, _, err := runReadCaptured(t, "k-playbook:/instructions/on-demand/thema.md", "--section", "## Thema")
	if err != nil || stdout != "## Thema\n" {
		t.Fatalf("--section: %q %v", stdout, err)
	}
	stdout, _, err = runReadCaptured(t, "k-playbook:/instructions/on-demand/thema.md", "--lines=2-3", "--json")
	var result project.DocResult
	if err != nil || json.Unmarshal([]byte(stdout), &result) != nil || result.Content != "title: Thema\ndescription: D\n" || result.TotalLines != 6 {
		t.Fatalf("--lines --json: %q %v", stdout, err)
	}
	_, _, err = runReadCaptured(t, "k-playbook:/instructions/on-demand/thema.md", "--section", "## Fehlt")
	if err == nil || !strings.HasSuffix(err.Error(), "(section_not_found)") {
		t.Fatalf("section_not_found: %v", err)
	}
	_, _, err = runReadCaptured(t, "k-playbook:/instructions/always/", "--lines", "1-2")
	if err == nil || !strings.HasSuffix(err.Error(), "(invalid_input)") {
		t.Fatalf("Verzeichnis: %v", err)
	}
	if _, _, err = runReadCaptured(t, "k-playbook:/instructions/on-demand/thema.md", "--lines"); err == nil {
		t.Fatal("--lines ohne Wert angenommen")
	}
}

// read löst die eigenen Anweisungen wie das Briefing auf (Task 206): eine
// eigene Datei ergänzt die Fassung darunter als Nachsatz, eine leere wird auf
// stderr gemeldet, im JSON mit Herkunft und Ort.
func TestReadNutzerEbene(t *testing.T) {
	readProject(t)
	stubUserInstructions(t, map[string]string{
		"on-demand/thema.md":   "---\ntitle: Ignoriert\n---\n\nMeine Ergänzung.\n",
		"always/2000-meins.md": "Meine Regel.\n",
		"always/300-leer.md":   "",
	})

	stdout, stderr, err := runReadCaptured(t, "k-playbook:/instructions/on-demand/thema.md")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if stdout != "---\ntitle: Thema\ndescription: D\n---\n\n## Thema\n\nMeine Ergänzung.\n" || stderr != "" {
		t.Errorf("thema.md:\n%s\nstderr: %s", stdout, stderr)
	}

	stdout, stderr, err = runReadCaptured(t, "k-playbook:/instructions/always/")
	if err != nil {
		t.Fatalf("read always/: %v", err)
	}
	if !strings.HasSuffix(stdout, "## B lokal\n\nText.\n\nMeine Regel.\n") ||
		!strings.Contains(stderr, "Hinweis: k-playbook:/instructions/always/300-leer.md (Nutzer keph:/user/kamran/instructions/always/300-leer.md): die eigene Datei ist leer") {
		t.Errorf("always/:\n%s\nstderr: %s", stdout, stderr)
	}

	stdout, _, err = runReadCaptured(t, "--json", "k-playbook:/instructions/on-demand/thema.md")
	if err != nil {
		t.Fatalf("read --json: %v", err)
	}
	var result project.DocResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	want := []project.DocPart{{Name: "thema.md", Origin: project.DocOriginDist},
		{Name: "thema.md", Origin: project.DocOriginUserPlus, Location: "keph:/user/kamran/instructions/on-demand/thema.md"}}
	if !reflect.DeepEqual(result.Parts, want) {
		t.Errorf("parts: %+v", result.Parts)
	}
}
