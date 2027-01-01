package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kascada/k-playbook/installer/internal/githubaccess/accesstest"
	"github.com/kascada/k-playbook/installer/internal/guiproc"
	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
	"github.com/kascada/k-playbook/installer/internal/modelconfig/modeltest"
	"github.com/kascada/k-playbook/installer/internal/procgroup"
	"github.com/kascada/k-playbook/installer/internal/project"
	"github.com/kascada/k-playbook/installer/internal/project/defaultstest"
	"github.com/kascada/k-playbook/installer/internal/release/releasetest"
	"github.com/kascada/k-playbook/installer/internal/review"
	"github.com/kascada/k-playbook/installer/internal/sharedir/sharetest"
)

// childEnv schaltet das Test-Binary in den Serverbetrieb. Der Server muss als
// eigener Prozess laufen: run() schreibt direkt nach os.Stdout, und genau diese
// Ausgabe ist der Prüfgegenstand — in-process ließe sie sich nicht sauber
// abgreifen.
const childEnv = "K_PLAYBOOK_TEST_MCP_CHILD"

// mainArgsEnv schaltet das Test-Binary in den Betrieb als k-playbook mit den
// Argumenten aus dieser Variablen (ein JSON-Feld von Zeichenketten).
const mainArgsEnv = "K_PLAYBOOK_TEST_MAIN_ARGS"

func TestMain(m *testing.M) {
	// Auch CLI-Kindprozesse dürfen keine echten Assistenten aktualisieren.
	assistantFind = func(string) (string, error) { return "", os.ErrNotExist }
	// Kein Prozess dieses Tests fragt den Node dieses Rechners nach der
	// öffentlichen Collection k-playbook — auch nicht die abgekoppelten
	// Server und Kindprozesse unten, darum vor allen Zweigen.
	cleanupDefaults := defaultstest.Isolate()
	// Ebenso fragt keiner das echte kephalaion dieses Rechners (Task 138);
	// der Prozess endet mit os.Exit, ein Aufräumen braucht es nicht.
	kephtest.IsolateBinary()
	// Der abgekoppelte Server: spawnServer startet das eigene Binary — im
	// Test dieses hier — mit der Servermarke. run() nimmt denselben Weg wie im
	// Betrieb.
	if guiproc.ServeMode() {
		if err := run(nil); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv(childEnv) == "1" {
		if err := run([]string{"mcp"}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	// Das Test-Binary als k-playbook mit den Argumenten aus mainArgsEnv, mit
	// derselben Fehlerausgabe und demselben Exit-Code wie main — für
	// Prüfungen, die einen eigenen Prozess brauchen (github run: Exit-Code,
	// stderr, Signale).
	if raw, ok := os.LookupEnv(mainArgsEnv); ok {
		os.Unsetenv(mainArgsEnv)
		var args []string
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		err := run(args)
		procgroup.HoldIfEnding()
		if err != nil {
			if err.Error() != "" {
				fmt.Fprintf(os.Stderr, "Fehler: %v\n", err)
			}
			os.Exit(exitCodeOf(err))
		}
		os.Exit(0)
	}
	// Kein Test liest das ~/.local/share/k-playbook dieses Rechners; wer
	// mitgelieferte Commands braucht, legt sie mit sharetest.Dir an. Und
	// keiner die persönliche GitHub-Zugangsdatei: health, briefing und der
	// MCP-Kindprozess erreichen deren Leser, der sonst am echten Ort die
	// Vorlage anlegte; der Kindprozess erbt den Override.
	cleanup, err := sharetest.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cleanupGitHub, err := accesstest.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cleanupModels, err := modeltest.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Kein Test fragt das echte GitHub nach dem neuesten Release-Tag oder
	// lädt ein Release-Binary (Task 149): Tests mit eigener Version
	// (setOwnVersion) erreichten sonst über Umgebungsprüfung, Programm-Stand
	// und upgrade die Release-Quelle. Wer sie braucht, stellt mit
	// releasetest.Serve eine Ersatzquelle hin. Erst hier, nach den Zweigen
	// für Kindprozesse oben: Die erben die Umgebung des Tests — abgeschaltet
	// oder die Ersatzquelle —, und ein Abschalten dort überschriebe sie.
	cleanupRelease := releasetest.Isolate()
	// Kein Test von upgrade richtet git-surgeon auf diesem Rechner ein oder
	// ruft das dort installierte auf (Task 212): Der Schritt ist für alle
	// Tests durch einen Bericht „aktuell“ ersetzt. Wer ihn prüft, setzt
	// gitSurgeonEnsure selbst (stubGitSurgeon) oder nimmt mit eigenem HOME
	// den echten.
	gitSurgeonEnsure = stubbedGitSurgeonCurrent
	code := m.Run()
	cleanupModels()
	cleanupRelease()
	cleanupDefaults()
	cleanupGitHub()
	cleanup()
	os.Exit(code)
}

// newProject legt ein minimales Projekt mit K-PLAYBOOK.yaml an.
func newProject(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	for _, dir := range []string{
		filepath.Join(root, defaultstest.DefaultsDir, "reviews"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("%s anlegen: %v", dir, err)
		}
	}
	mustWriteMCPFile(t, project.ConfigPath(root), "schema_version: 3\n\nproject:\n  repo_root: .\n  vcs: git\n")
	return root
}

// speak startet den Server, schickt ihm die Zeilen und gibt alles zurück, was
// auf stdout ankam.
//
// stdin bleibt offen, bis die erwarteten Antworten da sind — genau wie bei einem
// echten Client. Ein Reader, der sofort EOF liefert, beendet die Verbindung,
// während die Anfragen noch in Arbeit sind.
//
// wantResponses zählt die Anfragen mit id; Benachrichtigungen bleiben unbeantwortet.
func speak(t *testing.T, workdir string, wantResponses int, lines ...string) string {
	t.Helper()

	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), childEnv+"=1")
	cmd.Dir = workdir

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin anlegen: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout anlegen: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("Server starten: %v", err)
	}

	if _, err := io.WriteString(stdin, strings.Join(lines, "\n")+"\n"); err != nil {
		t.Fatalf("Anfragen schreiben: %v", err)
	}

	// Erst die erwarteten Antworten einsammeln, dann stdin schließen und den
	// Rest lesen. Was danach noch kommt, gehört nicht auf stdout und fällt beim
	// Zeilenvergleich auf.
	collected := &bytes.Buffer{}
	reader := bufio.NewReader(stdout)
	for range wantResponses {
		line, err := reader.ReadString('\n')
		collected.WriteString(line)
		if err != nil {
			t.Fatalf("Antwort lesen: %v\nbisher:\n%s\nstderr:\n%s", err, collected, stderr.String())
		}
	}

	if err := stdin.Close(); err != nil {
		t.Fatalf("stdin schließen: %v", err)
	}
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("stdout leerlesen: %v", err)
	}
	collected.Write(rest)

	if err := cmd.Wait(); err != nil {
		t.Fatalf("Server beendete sich mit Fehler: %v\nstderr:\n%s", err, stderr.String())
	}
	return collected.String()
}

func initialize(id int) string {
	// Protokollversion 2025-11-25 mit initialize-Handshake: das ist, was die
	// Clients heute sprechen. Das SDK bedient daneben auch das zustandslose
	// Modell aus 2026-07-28.
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"k-playbook-test","version":"0"}}}`, id)
}

const initialized = `{"jsonrpc":"2.0","method":"notifications/initialized"}`

// decodeResponses zerlegt stdout in JSON-RPC-Antworten und schlägt fehl, sobald
// eine Zeile etwas anderes ist.
//
// Das ist der Kern des Tests: auf stdout läuft der Protokollstrom, und dort darf
// nichts sonst erscheinen. Ein `fmt.Print` in einem transitiv genutzten Paket
// macht die Verbindung unbrauchbar, ohne dass irgendwo ein Fehler auftaucht —
// eine Handprüfung würde das nur zufällig bemerken.
//
// Verglichen wird der Rahmen, nicht der vollständige Antwortinhalt: die Felder,
// die das SDK in eine initialize-Antwort schreibt, gehören ihm und dürfen sich
// mit einer neuen SDK-Fassung ändern, ohne dass hier etwas kaputt ist.
func decodeResponses(t *testing.T, stdout string, wantIDs ...int) []map[string]any {
	t.Helper()

	if stdout == "" {
		t.Fatal("stdout ist leer — es kam keine einzige Antwort")
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != len(wantIDs) {
		t.Fatalf("stdout hat %d Zeilen, erwartet %d — Fremdausgabe auf stdout?\n%s",
			len(lines), len(wantIDs), stdout)
	}

	responses := make([]map[string]any, 0, len(lines))
	byID := map[float64]map[string]any{}
	for i, line := range lines {
		var response map[string]any
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatalf("Zeile %d ist kein JSON: %v\n%q", i+1, err, line)
		}
		if response["jsonrpc"] != "2.0" {
			t.Errorf("Zeile %d ist kein JSON-RPC 2.0: %q", i+1, line)
		}
		id, ok := response["id"].(float64)
		if !ok {
			t.Errorf("Zeile %d hat keine numerische id: %q", i+1, line)
		}
		if errField, isError := response["error"]; isError {
			t.Errorf("Zeile %d ist eine Fehlerantwort: %v", i+1, errField)
		}
		byID[id] = response
	}
	for _, wantID := range wantIDs {
		response, ok := byID[float64(wantID)]
		if !ok {
			t.Errorf("Antwort mit id %d fehlt in %v", wantID, lines)
			continue
		}
		responses = append(responses, response)
	}
	return responses
}

// result holt das result-Objekt aus einer Antwort.
func result(t *testing.T, response map[string]any) map[string]any {
	t.Helper()

	value, ok := response["result"].(map[string]any)
	if !ok {
		t.Fatalf("Antwort hat kein result-Objekt: %v", response)
	}
	return value
}

// callEnvironment ruft den Teilabruf environment des Briefings auf — ein
// Werkzeug, das eigenen Code laufen lässt und ohne Collection antwortet.
func callEnvironment(id int, dir string) string {
	return callTool(id, "k_playbook_briefing", map[string]any{"projectDir": dir, "part": "environment"})
}

func callTool(id int, name string, arguments map[string]any) string {
	encoded, _ := json.Marshal(arguments)
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, name, encoded)
}

// toolText holt den Text aus einem Werkzeugergebnis.
func toolText(t *testing.T, response map[string]any) string {
	t.Helper()

	content, ok := result(t, response)["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("Werkzeugergebnis ohne content: %v", response)
	}
	first, ok := content[0].(map[string]any)
	if !ok {
		t.Fatalf("content[0] ist kein Objekt: %v", content[0])
	}
	text, ok := first["text"].(string)
	if !ok {
		t.Fatalf("content[0] hat kein Textfeld: %v", first)
	}
	return text
}

// TestStdoutTraegtNurProtokoll ist die Kernprüfung: initialize, tools/list und
// tools/call — und auf stdout nichts als die drei Antworten. tools/call ist
// dabei der wichtigste Aufruf, weil dort eigener Code läuft.
func TestStdoutTraegtNurProtokoll(t *testing.T) {
	root := newProject(t)

	stdout := speak(t, root, 3,
		initialize(1),
		initialized,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		callEnvironment(3, root),
	)

	responses := decodeResponses(t, stdout, 1, 2, 3)

	tools, ok := result(t, responses[1])["tools"].([]any)
	if !ok || len(tools) != 57 {
		t.Fatalf("tools/list meldet nicht genau 57 Werkzeuge: %v", responses[1])
	}
	found := map[string]bool{}
	for _, item := range tools {
		tool, _ := item.(map[string]any)
		name, _ := tool["name"].(string)
		found[name] = true
	}
	// Das Werkzeug der Kontextausgabe ist mit Task 188 entfernt.
	if found["k_playbook_context"] {
		t.Error("tools/list meldet k_playbook_context noch")
	}
	for _, name := range []string{
		"k_playbook_review_status",
		"k_playbook_review_create",
		"k_playbook_review_scan",
		"k_playbook_review_merge",
		"k_playbook_review_write_ai_entry",
		"k_playbook_review_workdir",
		"k_playbook_review_merge_dir",
		"k_playbook_todo_list",
		"k_playbook_todo_add",
		"k_playbook_todo_update",
		"k_playbook_todo_delete",
		"k_playbook_feedback_create",
		"k_playbook_feedback_list",
		"k_playbook_feedback_update",
		"k_playbook_post_send",
		"k_playbook_post_list",
		"k_playbook_post_read",
		"k_playbook_post_done",
		"k_playbook_post_delete",
		"k_playbook_doc_read",
		"k_playbook_doc_create",
		"k_playbook_task_create",
		"k_playbook_task_split",
		"k_playbook_split_validate",
		"k_playbook_split_status",
		"k_playbook_split_event",
		"k_playbook_doc_list",
		"k_playbook_doc_done",
		"k_playbook_doc_reopen",
		"k_playbook_doc_append",
		"k_playbook_doc_replace",
		"k_playbook_doc_set_field",
		"k_playbook_doc_grep",
		"k_playbook_docs_checkout",
		"k_playbook_docs_publish",
		"k_playbook_docs_readme",
		"k_playbook_docs_exclude_add",
		"k_playbook_docs_include_add",
		"k_playbook_docs_scope",
		"k_playbook_docs_orders",
		"k_playbook_docs_order_add",
		"k_playbook_docs_orders_split",
		"k_playbook_briefing",
		"k_playbook_health",
		"k_playbook_github_test",
		"k_playbook_gui_status",
		"k_playbook_notify",
		"k_playbook_findings_check",
		"k_playbook_lock",
		"k_playbook_refine_lease",
		"k_playbook_maintain",
	} {
		if !found[name] {
			t.Errorf("tools/list meldet %s nicht: %v", name, found)
		}
	}

	var envelope struct {
		OK          bool           `json:"ok"`
		ProjectDir  string         `json:"projectDir"`
		Environment map[string]any `json:"environment"`
	}
	if err := json.Unmarshal([]byte(toolText(t, responses[2])), &envelope); err != nil {
		t.Fatalf("Werkzeug lieferte kein JSON: %v", err)
	}
	if !envelope.OK || envelope.ProjectDir != root || envelope.Environment["available"] != true {
		t.Errorf("Teilabruf environment beschreibt nicht %s: %s", root, toolText(t, responses[2]))
	}
}

// Die Review-Werkzeuge über das Protokoll, so wie ein Client sie zurzeit
// bekommt (Task 147): Alle fünf antworten mit reviews_paused, als Fehler
// markiert — und am vorhandenen Lauf ändert sich nichts, auch ein Lauf für
// einen neuen Tag entsteht nicht.
func TestReviewWerkzeugeUeberMCPProtokoll(t *testing.T) {
	root := newMCPReviewProject(t)
	runDir := mustCreateMCPRun(t, root)
	mustWriteMCPFile(t, filepath.Join(runDir, "review-tech.md"), "# Ergebnis\n")

	stdout := speak(t, root, 2,
		initialize(1),
		initialized,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
	)
	responses := decodeResponses(t, stdout, 1, 2)

	tools, ok := result(t, responses[1])["tools"].([]any)
	if !ok || len(tools) != 57 {
		t.Fatalf("tools/list meldet nicht genau 57 Werkzeuge: %v", responses[1])
	}

	resultsDir := mcpReviewResultsDir(root)
	before := listTree(t, root)

	for id, call := range []struct {
		name string
		args map[string]any
	}{
		{name: "k_playbook_review_status", args: map[string]any{"projectDir": root}},
		{name: "k_playbook_review_status", args: map[string]any{"projectDir": root, "run": "2026-08-19"}},
		{name: "k_playbook_review_create", args: map[string]any{"projectDir": root, "day": "2026-08-20"}},
		{name: "k_playbook_review_scan", args: map[string]any{"projectDir": root, "run": "2026-08-19"}},
		{name: "k_playbook_review_write_ai_entry", args: map[string]any{"projectDir": root, "run": "2026-08-19", "entry": "tech", "state": "done", "result": "review-tech.md"}},
		{name: "k_playbook_review_merge", args: map[string]any{"projectDir": root, "run": "2026-08-19"}},
	} {
		initID := 10 + id*2
		callID := initID + 1
		stdout := speak(t, root, 2, initialize(initID), initialized, callTool(callID, call.name, call.args))
		responses := decodeResponses(t, stdout, initID, callID)
		var envelope toolEnvelope
		if err := json.Unmarshal([]byte(toolText(t, responses[1])), &envelope); err != nil {
			t.Fatalf("%s Antwort ist kein Envelope-JSON: %v", call.name, err)
		}
		if isError := result(t, responses[1])["isError"]; isError != true {
			t.Errorf("%s: Ergebnis nicht als Fehler markiert: %v", call.name, responses[1])
		}
		if envelope.OK || envelope.Error == nil || envelope.Error.Code != review.PausedCode {
			t.Errorf("%s: erwartet %s, bekommen %s", call.name, review.PausedCode, toolText(t, responses[1]))
			continue
		}
		if envelope.Error.Message != review.PausedMessage {
			t.Errorf("%s: Meldung = %q", call.name, envelope.Error.Message)
		}
	}

	if after := listTree(t, root); !slices.Equal(before, after) {
		t.Errorf("die gesperrten Werkzeuge haben %s verändert:\nvorher:  %v\nnachher: %v", root, before, after)
	}
	if _, err := os.Stat(filepath.Join(resultsDir, "2026-08-20")); !os.IsNotExist(err) {
		t.Errorf("ein Lauf für den neuen Tag ist entstanden (Stat: %v)", err)
	}
}

// listTree nennt jeden Pfad unter root mit Größe, sortiert — genug, um zu
// sehen, ob eine Datei entstanden, verschwunden oder gewachsen ist.
func listTree(t *testing.T, root string) []string {
	t.Helper()

	entries := []string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			entries = append(entries, relative+"/")
			return nil
		}
		entries = append(entries, fmt.Sprintf("%s (%d)", relative, info.Size()))
		return nil
	})
	if err != nil {
		t.Fatalf("%s durchlaufen: %v", root, err)
	}
	slices.Sort(entries)
	return entries
}

// scan und merge sind gesperrt wie die MCP-Werkzeuge (Task 147): Sie enden vor
// jedem Lesen mit der Sperre und einem Exit-Code ungleich 0 — mit und ohne
// Argumente, mit einem vorhandenen Lauf und in einem Projekt ohne
// Ergebnisverzeichnis, in dem dabei nichts entsteht.
func TestScanUndMergeSindGesperrt(t *testing.T) {
	root := newMCPReviewProject(t)
	mustCreateMCPRun(t, root)
	before := listTree(t, root)

	bare := newProject(t)
	bareBefore := listTree(t, bare)

	for _, dir := range []string{root, bare} {
		t.Chdir(dir)
		for _, args := range [][]string{
			{"scan", "2026-08-19"},
			{"scan"},
			{"merge", "2026-08-19"},
			{"merge"},
		} {
			err := run(args)
			if !errors.Is(err, review.ErrPaused) {
				t.Errorf("%v in %s: Fehler = %v, erwartet die Sperre", args, dir, err)
				continue
			}
			if exitCodeOf(err) == 0 {
				t.Errorf("%v: Exit-Code 0", args)
			}
		}
	}

	if after := listTree(t, root); !slices.Equal(before, after) {
		t.Errorf("scan oder merge haben %s verändert:\nvorher:  %v\nnachher: %v", root, before, after)
	}
	if after := listTree(t, bare); !slices.Equal(bareBefore, after) {
		t.Errorf("scan oder merge haben %s verändert:\nvorher:  %v\nnachher: %v", bare, bareBefore, after)
	}
}

// TestProjectDirIstImSchemaOptional prüft, was ein Client über tools/list
// sieht: projectDir ist bei keinem Werkzeug Pflichtfeld im Schema, sonst weist
// die Schemaprüfung des SDK einen Aufruf ohne projectDir ab, bevor die Hülle
// antworten kann. Pflicht im Vertrag bleibt es — das sagt die Beschreibung.
func TestProjectDirIstImSchemaOptional(t *testing.T) {
	root := newProject(t)

	stdout := speak(t, root, 2,
		initialize(1),
		initialized,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
	)
	responses := decodeResponses(t, stdout, 1, 2)

	tools, ok := result(t, responses[1])["tools"].([]any)
	if !ok {
		t.Fatalf("tools/list ohne Werkzeugliste: %v", responses[1])
	}
	withProjectDir := 0
	for _, item := range tools {
		tool, _ := item.(map[string]any)
		name, _ := tool["name"].(string)
		schema, _ := tool["inputSchema"].(map[string]any)
		properties, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)
		for _, field := range required {
			if field == "projectDir" {
				t.Errorf("%s führt projectDir als Pflichtfeld im Schema", name)
			}
		}
		property, has := properties["projectDir"].(map[string]any)
		if !has {
			t.Errorf("%s führt projectDir nicht in properties", name)
			continue
		}
		withProjectDir++
		if description, _ := property["description"].(string); !strings.HasPrefix(description, "Pflicht.") {
			t.Errorf("%s: Beschreibung von projectDir beginnt nicht mit „Pflicht.“: %q", name, description)
		}
	}
	if withProjectDir != 57 {
		t.Errorf("%d Werkzeuge mit projectDir, erwartet 57", withProjectDir)
	}
}

// toolEnvelope ist der Teil des Antwortumschlags, der in allen drei
// Werkzeugfamilien gleich aussieht.
type toolEnvelope struct {
	OK    bool   `json:"ok"`
	Tool  string `json:"tool"`
	Error *struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details"`
	} `json:"error"`
}

// withProjectDir ergänzt Argumente um projectDir. Der Wert nil lässt den
// Schlüssel ganz weg — das ist der Fall, um den es geht.
func withProjectDir(arguments map[string]any, projectDir any) map[string]any {
	merged := map[string]any{}
	for key, value := range arguments {
		merged[key] = value
	}
	if projectDir != nil {
		merged["projectDir"] = projectDir
	}
	return merged
}

// projectDirCalls sind je Familie ein lesendes und ein schreibendes Werkzeug,
// mit Argumenten, die bis auf projectDir dem Schema genügen. Die Familie der
// Review-Werkzeuge fehlt: Alle fünf sind gesperrt und antworten vor jeder
// Prüfung von projectDir mit reviews_paused
// (TestReviewWerkzeugeUeberMCPProtokoll).
var projectDirCalls = []struct {
	name string
	args map[string]any
}{
	{name: "k_playbook_health", args: map[string]any{}},
	{name: "k_playbook_docs_exclude_add", args: map[string]any{"patterns": []any{"ohne-projectdir/"}}},
	{name: "k_playbook_todo_list", args: map[string]any{}},
	{name: "k_playbook_todo_add", args: map[string]any{"title": "Ohne projectDir"}},
	{name: "k_playbook_feedback_list", args: map[string]any{}},
	{name: "k_playbook_feedback_create", args: map[string]any{"ziel": "vm:test", "title": "T", "art": "fehler",
		"dringlichkeit": "hoch", "body": "Text", "sitzung": "s", "modell": "m"}},
	{name: "k_playbook_post_list", args: map[string]any{}},
	{name: "k_playbook_post_send", args: map[string]any{"sorte": "nachricht", "an": "kamran", "title": "T",
		"body": "Text", "sitzung": "s", "modell": "m"}},
	{name: "k_playbook_doc_read", args: map[string]any{"ref": "k-playbook:/instructions/always/"}},
	{name: "k_playbook_doc_create", args: map[string]any{"kind": "tasks", "name": "ohne-projectdir"}},
	{name: "k_playbook_task_create", args: map[string]any{"title": "T", "name": "ohne-projectdir", "body": "Ein Satz.\n"}},
	{name: "k_playbook_task_split", args: map[string]any{"mode": "check", "dryRun": true}},
	{name: "k_playbook_split_validate", args: map[string]any{"ref": "keph:/user/~/tasks/001-parent.md", "token": "test-token", "since_revision": 1}},
	{name: "k_playbook_split_status", args: map[string]any{"ref": "keph:/user/~/tasks/001-parent.md"}},
	{name: "k_playbook_split_event", args: map[string]any{"ref": "keph:/user/~/tasks/001-parent.md", "token": "test-token", "since_revision": 1, "event": map[string]any{"type": "decision"}}},
	{name: "k_playbook_findings_check", args: map[string]any{}},
	{name: "k_playbook_lock", args: map[string]any{"action": "status"}},
	{name: "k_playbook_refine_lease", args: map[string]any{"action": "status"}},
	{name: "k_playbook_maintain", args: map[string]any{}},
}

// TestFehlendesProjectDirIstEingabefehler prüft über das Protokoll, dass ein
// fehlendes, leeres oder nur aus Leerraum bestehendes projectDir in allen
// Familien den Umschlag mit invalid_input bekommt — und nicht den nackten Text
// der Schemaprüfung des SDK.
//
// Der Server läuft dabei in einem gültigen Projekt. Nur so beweist die
// Nachprüfung, dass nichts geschrieben wurde: ein Rückfall auf das
// Arbeitsverzeichnis hätte hier ein Ziel gehabt.
func TestFehlendesProjectDirIstEingabefehler(t *testing.T) {
	root := newMCPReviewProject(t)

	lines := []string{initialize(1), initialized}
	type expectation struct {
		id    int
		label string
	}
	var expected []expectation
	id := 2
	for _, call := range projectDirCalls {
		for _, variant := range []struct {
			label string
			value any
		}{
			{label: "ohne projectDir", value: nil},
			{label: "leeres projectDir", value: ""},
			{label: "projectDir aus Leerraum", value: "  "},
		} {
			lines = append(lines, callTool(id, call.name, withProjectDir(call.args, variant.value)))
			expected = append(expected, expectation{id: id, label: call.name + " " + variant.label})
			id++
		}
	}

	ids := []int{1}
	for _, item := range expected {
		ids = append(ids, item.id)
	}
	responses := decodeResponses(t, speak(t, root, len(ids), lines...), ids...)

	for i, item := range expected {
		response := responses[i+1]
		if isError := result(t, response)["isError"]; isError != true {
			t.Errorf("%s: Ergebnis nicht als Fehler markiert: %v", item.label, response)
			continue
		}
		var envelope toolEnvelope
		if err := json.Unmarshal([]byte(toolText(t, response)), &envelope); err != nil {
			t.Errorf("%s: kein Umschlag: %v — %s", item.label, err, toolText(t, response))
			continue
		}
		if envelope.OK || envelope.Error == nil || envelope.Error.Code != "invalid_input" {
			t.Errorf("%s: erwartet invalid_input, bekommen %+v", item.label, envelope)
			continue
		}
		if !strings.Contains(envelope.Error.Message, "nichts ausgeführt") {
			t.Errorf("%s: Meldung sagt nicht, dass nichts ausgeführt wurde: %q", item.label, envelope.Error.Message)
		}
	}

	excludeWritten := func() bool {
		data, err := os.ReadFile(project.ConfigPath(root))
		if err != nil {
			t.Fatalf("Konfiguration lesen: %v", err)
		}
		return strings.Contains(string(data), "ohne-projectdir/")
	}
	if excludeWritten() {
		t.Errorf("docs_exclude_add ohne projectDir hat geschrieben: %s", project.ConfigPath(root))
	}
	// Gegenprobe: mit projectDir schreibt derselbe Aufruf im selben Projekt.
	// Sonst bewiese das Fehlen des Musters oben nichts. todo_add kommt mit
	// projectDir bis zur Collection — das Projekt hat keine Anbindung, also
	// kephalaion_unavailable statt invalid_input.
	stdout := speak(t, root, 3,
		initialize(1),
		initialized,
		callTool(2, "k_playbook_docs_exclude_add", withProjectDir(projectDirCalls[1].args, root)),
		callTool(3, "k_playbook_todo_add", withProjectDir(projectDirCalls[3].args, root)),
	)
	responses = decodeResponses(t, stdout, 1, 2, 3)
	if isError := result(t, responses[1])["isError"]; isError == true {
		t.Fatalf("Gegenprobe mit projectDir schlug fehl: %s", toolText(t, responses[1]))
	}
	if !excludeWritten() {
		t.Errorf("Gegenprobe: Muster fehlt in %s", project.ConfigPath(root))
	}
	var todoEnvelope toolEnvelope
	if err := json.Unmarshal([]byte(toolText(t, responses[2])), &todoEnvelope); err != nil ||
		todoEnvelope.Error == nil || todoEnvelope.Error.Code != project.DocCodeKephalaionUnavailable {
		t.Errorf("Gegenprobe todo_add: erwartet %s, bekommen %s", project.DocCodeKephalaionUnavailable, toolText(t, responses[2]))
	}
}

// TestProjectDirOhneProjektBleibtProjectNotFound grenzt ab: ein angegebener
// Pfad, der zu keinem Projekt führt, ist kein Eingabefehler.
func TestProjectDirOhneProjektBleibtProjectNotFound(t *testing.T) {
	root := newMCPReviewProject(t)
	missing := filepath.Join(t.TempDir(), "gibt-es-nicht")

	lines := []string{initialize(1), initialized}
	ids := []int{1}
	for i, call := range projectDirCalls {
		lines = append(lines, callTool(i+2, call.name, withProjectDir(call.args, missing)))
		ids = append(ids, i+2)
	}
	responses := decodeResponses(t, speak(t, root, len(ids), lines...), ids...)

	for i, call := range projectDirCalls {
		var envelope toolEnvelope
		if err := json.Unmarshal([]byte(toolText(t, responses[i+1])), &envelope); err != nil {
			t.Errorf("%s: kein Umschlag: %v", call.name, err)
			continue
		}
		if envelope.OK || envelope.Error == nil || envelope.Error.Code != "project_not_found" {
			t.Errorf("%s: erwartet project_not_found, bekommen %+v", call.name, envelope)
		}
	}
}

// TestFehlerBleibenWerkzeugfehler prüft drei Fehlerfälle eines Werkzeugs mit
// eigenem Code. Keiner darf den Server beenden: er muss für den nächsten
// Aufruf ansprechbar bleiben.
func TestFehlerBleibenWerkzeugfehler(t *testing.T) {
	tests := []struct {
		name string
		call func(t *testing.T, id int) string
	}{
		{
			name: "Verzeichnis existiert nicht",
			call: func(t *testing.T, id int) string {
				return callEnvironment(id, filepath.Join(t.TempDir(), "gibt-es-nicht"))
			},
		},
		{
			name: "keine K-PLAYBOOK.yaml",
			call: func(t *testing.T, id int) string {
				// t.TempDir() liegt unter /tmp, dort findet die Aufwärtssuche
				// keine Konfiguration.
				return callEnvironment(id, t.TempDir())
			},
		},
		{
			name: "unbekannter Teil",
			call: func(t *testing.T, id int) string {
				return callTool(id, "k_playbook_briefing", map[string]any{"projectDir": newProject(t), "part": "gibt-es-nicht"})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			healthy := newProject(t)

			// Der fehlerhafte Aufruf steht zwischen zwei gesunden: der zweite
			// zeigt, dass der Server weiterlebt.
			stdout := speak(t, healthy, 3,
				initialize(1),
				initialized,
				test.call(t, 2),
				callEnvironment(3, healthy),
			)

			responses := decodeResponses(t, stdout, 1, 2, 3)
			failed := responses[1]
			// Werkzeugfehler, nicht Protokollfehler: das Ergebnis trägt isError,
			// die Antwort selbst kein error-Feld.
			if _, isProtocolError := failed["error"]; isProtocolError {
				t.Errorf("Fehler kam als Protokollfehler statt als Werkzeugfehler: %v", failed)
			}
			if isError := result(t, failed)["isError"]; isError != true {
				t.Errorf("Werkzeugergebnis ist nicht als Fehler markiert: %v", failed)
			}

			recovered := responses[2]
			if isError := result(t, recovered)["isError"]; isError == true {
				t.Errorf("Der Aufruf nach dem Fehler schlug ebenfalls fehl: %v", recovered)
			}
		})
	}
}

// mcpReviewResultsDir ist das Ergebnisverzeichnis eines Testprojekts. Das
// Programm kennt keinen Ort der Review-Ergebnisse; die Tests legen Läufe
// direkt dort an.
func mcpReviewResultsDir(root string) string {
	return filepath.Join(root, "ergebnisse")
}

func newMCPReviewProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{
		filepath.Join(sharetest.Dir(t), "scripts"),
		filepath.Join(root, defaultstest.DefaultsDir, "reviews"),
		mcpReviewResultsDir(root),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("%s anlegen: %v", dir, err)
		}
	}
	mustWriteMCPFile(t, project.ConfigPath(root), "schema_version: 3\n\nproject:\n  repo_root: .\n  vcs: none\n  languages:\n    - go\n")
	mustWriteMCPFile(t, filepath.Join(root, defaultstest.DefaultsDir, "reviews", "review-tech.md"), "---\ntitle: Technischer Review\naudit:\n  enabled: true\n  resultRequired: true\n  defaultResult: review-tech.md\n  scope:\n    tools: [mockscan]\nreview:\n  enabled: true\n---\n# Fallback\n")
	mustWriteMCPFile(t, filepath.Join(sharetest.Dir(t), "scripts", "severity.tsv"), "tool\trule_prefix\tseverity\tnotes\n")
	mustWriteMCPFile(t, filepath.Join(sharetest.Dir(t), "scripts", "scanners.tsv"), "job\ttool\tlanguages\tcandidates\tsarif\toutput\ttimeout\tsoft_skip\tworkdir\targs\nmockscan\tmockscan\tgo\tsource\tnative\tstdout\t5s\t\ttarget\t--sarif\n")
	mustWriteMCPFile(t, filepath.Join(sharetest.Dir(t), "scripts", "install-security-tools.sh"), `#!/usr/bin/env bash
root="$(cd "$(dirname "$0")/../.." && pwd)"
cat <<JSON
{"languages":"go","tools":[{"name":"mockscan","languages":"go","status":"ok","path":"$root/mockscan","role":"Mock-Scanner"}]}
JSON
`)
	if err := os.Chmod(filepath.Join(sharetest.Dir(t), "scripts", "install-security-tools.sh"), 0o755); err != nil {
		t.Fatalf("Preflight chmod: %v", err)
	}
	mustWriteMCPFile(t, filepath.Join(root, "mockscan"), "#!/usr/bin/env bash\nprintf '%s' '{\"version\":\"2.1.0\",\"runs\":[{\"tool\":{\"driver\":{\"name\":\"mockscan\",\"rules\":[{\"id\":\"R1\",\"name\":\"Regel\"}]}},\"results\":[{\"ruleId\":\"R1\",\"level\":\"warning\",\"message\":{\"text\":\"Fund\"},\"locations\":[{\"physicalLocation\":{\"artifactLocation\":{\"uri\":\"main.go\"},\"region\":{\"startLine\":1}}}]}]}]}'\n")
	if err := os.Chmod(filepath.Join(root, "mockscan"), 0o755); err != nil {
		t.Fatalf("mockscan chmod: %v", err)
	}
	mustWriteMCPFile(t, filepath.Join(root, "main.go"), "package main\n")
	return root
}

func mustCreateMCPRun(t *testing.T, root string) string {
	t.Helper()
	required := true
	runDir, err := review.CreateRun(mcpReviewResultsDir(root), time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC), []string{"go"}, []review.Entry{
		{Name: "mockscan", Kind: review.KindTool},
		{Name: "tech", Kind: review.KindAI, RecipeKey: "tech", RecipePath: filepath.Join(root, defaultstest.DefaultsDir, "reviews", "review-tech.md"), RecipeOrigin: "dist", Title: "Technischer Review", ResultRequired: &required, DefaultResult: "review-tech.md", Scope: &review.Scope{Tools: []string{"mockscan"}}},
	})
	if err != nil {
		t.Fatalf("Lauf anlegen: %v", err)
	}
	return runDir
}

func mustWriteMCPFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("%s Verzeichnis anlegen: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("%s schreiben: %v", path, err)
	}
}
