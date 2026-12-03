package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
	"github.com/kascada/k-playbook/installer/internal/project"
)

// newDocProject legt ein Projekt mit beiden Ebenen unter instructions/ an:
// mitgeliefert in test-defaults/, projekteigen in test-collection/k-playbook/.
func newDocProject(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	if err := project.CreateConfig(root, "."); err != nil {
		t.Fatalf("Konfiguration anlegen: %v", err)
	}
	files := map[string]string{
		"test-defaults/instructions/always/010-a.md":                  "---\ntitle: A\n---\n\n## A\n",
		"test-defaults/instructions/always/100-b.md":                  "## B mitgeliefert\n",
		"test-defaults/instructions/always/200-c.md":                  "## C\n",
		"test-defaults/instructions/always/README.md":                 "# Liesmich\n\nText.\n",
		"test-defaults/instructions/on-demand/thema.md":               "---\ntitle: Thema\ndescription: D\n---\n\n## Thema\n",
		"test-defaults/instructions/on-demand/aus.md":                 "## Aus\n",
		"test-collection/k-playbook/instructions/always/100-b.md":     "## B lokal\n\nText.\n",
		"test-collection/k-playbook/instructions/always/200-c.md":     "# Abgeschaltet\n",
		"test-collection/k-playbook/instructions/always/notiz.md":     "## Notiz\n\nText.\n",
		"test-collection/k-playbook/instructions/always/1000-eins.md": "## Eigen\n\nText.\n",
		"test-collection/k-playbook/instructions/on-demand/aus.md":    "",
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

func callDocRead(t *testing.T, projectDir string, ref string) (docEnvelope, *mcp.CallToolResult) {
	t.Helper()

	result, _, err := docReadTool(context.Background(), nil, docReadInput{ProjectDir: projectDir, Ref: ref})
	if err != nil {
		t.Fatalf("doc_read: %v", err)
	}
	if len(result.Content) != 1 {
		t.Fatalf("erwartet genau einen Inhaltsblock, bekommen %d", len(result.Content))
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("Inhalt ist kein Text: %#v", result.Content[0])
	}
	envelope := docEnvelope{}
	if err := json.Unmarshal([]byte(text.Text), &envelope); err != nil {
		t.Fatalf("Antwort ist kein JSON: %v — %s", err, text.Text)
	}
	return envelope, result
}

func TestDocReadBautVerzeichnisZusammen(t *testing.T) {
	root := newDocProject(t)

	envelope, result := callDocRead(t, root, "k-playbook:/instructions/always/")
	if result.IsError || !envelope.OK || envelope.Tool != docToolRead || envelope.ProjectDir != root {
		t.Fatalf("Umschlag: %#v", envelope)
	}
	if envelope.Directory == nil || !*envelope.Directory {
		t.Errorf("directory fehlt: %#v", envelope)
	}
	if envelope.Content == nil || *envelope.Content != "## A\n\n## B lokal\n\nText.\n\n## Eigen\n\nText.\n" {
		t.Errorf("content: %q", deref(envelope.Content))
	}
	if envelope.Disabled == nil || *envelope.Disabled {
		t.Errorf("disabled beim Verzeichnis: %v", envelope.Disabled)
	}
	want := []project.DocPart{
		{Name: "010-a.md", Origin: "dist"},
		{Name: "100-b.md", Origin: "override", Location: "keph:/k-playbook/instructions/always/100-b.md"},
		{Name: "200-c.md", Origin: "override", Location: "keph:/k-playbook/instructions/always/200-c.md", Disabled: true},
		{Name: "1000-eins.md", Origin: "local", Location: "keph:/k-playbook/instructions/always/1000-eins.md"},
	}
	if envelope.Parts == nil || !reflect.DeepEqual(*envelope.Parts, want) {
		t.Errorf("parts: %+v", envelope.Parts)
	}
	if envelope.Problems == nil || len(*envelope.Problems) != 1 || !strings.Contains((*envelope.Problems)[0], "notiz.md") {
		t.Errorf("problems: %v", envelope.Problems)
	}
}

func TestDocReadEinzeldatei(t *testing.T) {
	root := newDocProject(t)

	envelope, _ := callDocRead(t, root, "k-playbook:/instructions/on-demand/thema.md")
	if !envelope.OK || deref(envelope.Content) != "---\ntitle: Thema\ndescription: D\n---\n\n## Thema\n" {
		t.Fatalf("Einzeldatei: %#v", envelope)
	}
	if envelope.Directory == nil || *envelope.Directory {
		t.Errorf("directory bei Einzeldatei: %v", envelope.Directory)
	}

	// Abgeschaltet: kein Fehler, leerer Inhalt, disabled mit Hinweis.
	envelope, result := callDocRead(t, root, "k-playbook:/instructions/on-demand/aus.md")
	if result.IsError || !envelope.OK {
		t.Fatalf("abgeschaltete Datei als Fehler: %#v", envelope)
	}
	if envelope.Content == nil || *envelope.Content != "" || envelope.Disabled == nil || !*envelope.Disabled || envelope.Hint == "" {
		t.Errorf("abgeschaltete Datei: %#v", envelope)
	}
	// Die abgeschaltete Datei nennt den Ort ihres leeren Eintrags in der
	// Collection des Projekts.
	wantParts := []project.DocPart{{Name: "aus.md", Origin: "override", Location: "keph:/k-playbook/instructions/on-demand/aus.md", Disabled: true}}
	if envelope.Parts == nil || !reflect.DeepEqual(*envelope.Parts, wantParts) {
		t.Errorf("parts der abgeschalteten Datei: %+v", envelope.Parts)
	}
	if !strings.Contains(envelope.Hint, "keph:/k-playbook/instructions/on-demand/aus.md") {
		t.Errorf("Hinweis ohne Ort: %q", envelope.Hint)
	}
}

func TestDocReadFehlercodes(t *testing.T) {
	root := newDocProject(t)

	for ref, code := range map[string]string{
		"k-playbook:/instructions/on-demand/fehlt.md": project.DocCodeNotFound,
		// Datei wie ein Verzeichnis behandelt, mitgeliefert und lokal.
		"k-playbook:/instructions/always/010-a.md/x.md": project.DocCodeNotFound,
		"k-playbook:/instructions/always/100-b.md/x.md": project.DocCodeNotFound,
		// Mit „/" am Ende fehlt der Dateiname: nicht in der Liste der
		// zusammengebauten Verzeichnisse.
		"k-playbook:/instructions/always/010-a.md/":     project.DocCodeInvalidInput,
		"k-playbook:/instructions/always/1000-eins.md/": project.DocCodeInvalidInput,
		"k-playbook:/instructions/on-demand/":           project.DocCodeInvalidInput,
		"project:/scripts/123.sh":                       project.DocCodeNotFound,
		"project:/k-playbook/":                          project.DocCodeInvalidInput,
		// Ohne Anbindung des Projekts; der Node wird nicht gefragt.
		"keph:/manual/abc.md":                      project.DocCodeKephalaionUnavailable,
		"keph:/manual/":                            project.DocCodeInvalidInput,
		"k-playbook:/checks/check_x.sh":            project.DocCodeUnsupported,
		"k-playbook:/rules/":                       project.DocCodeUnsupported,
		"k-playbook:/rules/fehlt.md":               project.DocCodeUnsupported,
		"k-playbook:/reviews/":                     project.DocCodeInvalidInput,
		"k-playbook:/reviews/review-fehlt.md":      project.DocCodeNotFound,
		"k-playbook:/instructions/../reviews/x.md": project.DocCodeInvalidInput,
		"instructions/always/":                     project.DocCodeInvalidInput,
		"":                                         project.DocCodeInvalidInput,
	} {
		envelope, result := callDocRead(t, root, ref)
		if !result.IsError || envelope.OK || envelope.Error == nil || envelope.Error.Code != code {
			t.Errorf("%q: erwartet %s, bekommen %#v", ref, code, envelope)
			continue
		}
		if envelope.Content != nil || envelope.Parts != nil {
			t.Errorf("%q: Fehlerantwort trägt Inhalt: %#v", ref, envelope)
		}
	}

	envelope, _ := callDocRead(t, root, "k-playbook:/instructions/on-demand/")
	if envelope.Error == nil || !strings.Contains(envelope.Error.Message, "Dateiname fehlt") {
		t.Errorf("on-demand/: Meldung ohne „Dateiname fehlt“: %#v", envelope.Error)
	}

	envelope, _ = callDocRead(t, "", "k-playbook:/instructions/always/")
	if envelope.Error == nil || envelope.Error.Code != "invalid_input" {
		t.Errorf("ohne projectDir: %#v", envelope)
	}
	envelope, _ = callDocRead(t, t.TempDir(), "k-playbook:/instructions/always/")
	if envelope.Error == nil || envelope.Error.Code != "project_not_found" {
		t.Errorf("ohne Projekt: %#v", envelope)
	}
}

func deref(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return *value
}

// memDocStore ist ein Kephalaion im Speicher für die Hüllen-Tests.
type memDocStore struct {
	docs map[string]string
	// writeFail lässt create, write und rename mit diesem Fehler scheitern.
	writeFail error
	// content und revs tragen Inhalt und Revision je Dokument, rev die
	// letzte vergebene Revision.
	content map[string]string
	revs    map[string]int64
	rev     int64
}

func (s *memDocStore) Read(_ context.Context, name string) (kephalaion.ReadResult, error) {
	by, ok := s.docs[name]
	if !ok {
		return kephalaion.ReadResult{Kind: kephalaion.ReadKindNone, Name: name}, nil
	}
	content := s.content[name]
	return kephalaion.ReadResult{Kind: kephalaion.ReadKindDocument, Name: name, Revision: s.revision(name), Content: &content,
		Updated: &kephalaion.Stamp{At: "2026-10-14T11:00:00.000Z", By: by}}, nil
}

func (s *memDocStore) Write(_ context.Context, name, content string, base int64) (kephalaion.Document, error) {
	if s.writeFail != nil {
		return kephalaion.Document{}, s.writeFail
	}
	if _, ok := s.docs[name]; !ok {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "write", Code: kephalaion.CodeNotFound, Message: "fehlt"}
	}
	if base > 0 && base != s.revision(name) {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "write", Code: kephalaion.CodeStaleRevision, Message: "veraltet"}
	}
	s.content[name] = content
	return kephalaion.Document{Name: name, Revision: s.bump(name)}, nil
}

// revision ist die Revision eines Dokuments; eines ohne eigene bekommt
// beim ersten Blick eine.
func (s *memDocStore) revision(name string) int64 {
	if s.revs[name] == 0 {
		s.bump(name)
	}
	return s.revs[name]
}

func (s *memDocStore) bump(name string) int64 {
	s.rev++
	s.revs[name] = s.rev
	return s.rev
}

func (s *memDocStore) List(_ context.Context, req kephalaion.ListRequest) ([]kephalaion.Entry, error) {
	var out []kephalaion.Entry
	for name, by := range s.docs {
		if strings.HasPrefix(name, req.Path+"/") {
			out = append(out, kephalaion.Entry{Kind: "document", Name: name,
				Created: &kephalaion.Stamp{At: "2026-10-14T10:00:00.000Z", By: by}})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *memDocStore) Create(_ context.Context, name, content string) (kephalaion.Document, error) {
	if s.writeFail != nil {
		return kephalaion.Document{}, s.writeFail
	}
	if _, ok := s.docs[name]; ok {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "create", Code: kephalaion.CodeNameTaken, Message: "belegt"}
	}
	s.docs[name] = "kamran"
	s.content[name] = content
	return kephalaion.Document{Name: name, Revision: s.bump(name)}, nil
}

func (s *memDocStore) Rename(_ context.Context, name, newName string) (kephalaion.Document, error) {
	if s.writeFail != nil {
		return kephalaion.Document{}, s.writeFail
	}
	by, ok := s.docs[name]
	if !ok {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "rename", Code: kephalaion.CodeNotFound, Message: "fehlt"}
	}
	if _, ok := s.docs[newName]; ok {
		return kephalaion.Document{}, &kephalaion.ToolError{Tool: "rename", Code: kephalaion.CodeNameTaken, Message: "belegt"}
	}
	delete(s.docs, name)
	s.docs[newName] = by
	s.content[newName] = s.content[name]
	delete(s.content, name)
	delete(s.revs, name)
	return kephalaion.Document{Name: newName, Revision: s.bump(newName)}, nil
}

// useMemDocs ersetzt den Zugang zu Kephalaion durch einen im Speicher.
func useMemDocs(t *testing.T, names ...string) *memDocStore {
	t.Helper()
	store := &memDocStore{docs: map[string]string{}, content: map[string]string{}, revs: map[string]int64{}}
	for _, name := range names {
		store.docs[name] = "anna"
	}
	original := openUserDocs
	openUserDocs = func(string) (*project.UserDocs, error) {
		return project.NewUserDocs(project.DocKinds, store, "kamran")
	}
	t.Cleanup(func() { openUserDocs = original })
	return store
}

func decodeEnvelope(t *testing.T, result *mcp.CallToolResult, target any) {
	t.Helper()
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("Inhalt ist kein Text: %#v", result.Content[0])
	}
	if err := json.Unmarshal([]byte(text.Text), target); err != nil {
		t.Fatalf("Antwort ist kein JSON: %v — %s", err, text.Text)
	}
}

func TestDocCreateListDoneReopenUeberHuellen(t *testing.T) {
	root := newDocProject(t)
	useMemDocs(t, "user/anna/tasks/104-fremd.md", "queue/findings/007-alt.md")
	ctx := context.Background()

	result, _, _ := docCreateTool(ctx, nil, docCreateInput{ProjectDir: root, Kind: "tasks", Name: "Neue Aufgabe"})
	var created struct {
		OK     bool   `json:"ok"`
		Tool   string `json:"tool"`
		Ref    string `json:"ref"`
		Number int    `json:"number"`
		User   string `json:"user"`
	}
	decodeEnvelope(t, result, &created)
	if result.IsError || !created.OK || created.Tool != docToolCreate || created.Ref != "keph:/user/kamran/tasks/105-neue-aufgabe.md" ||
		created.Number != 105 || created.User != "kamran" {
		t.Fatalf("create: %+v", created)
	}

	result, _, _ = docListTool(ctx, nil, docListInput{ProjectDir: root, Kind: "tasks", User: "*"})
	var list struct {
		OK    bool                  `json:"ok"`
		User  string                `json:"user"`
		Items []project.DocListItem `json:"items"`
	}
	decodeEnvelope(t, result, &list)
	if !list.OK || list.User != "*" || len(list.Items) != 2 {
		t.Fatalf("list: %+v", list)
	}

	result, _, _ = docListTool(ctx, nil, docListInput{ProjectDir: root, Kind: "findings"})
	decodeEnvelope(t, result, &list)
	if len(list.Items) != 1 || list.Items[0].User != "anna" {
		t.Fatalf("findings: %+v", list)
	}

	result, _, _ = docDoneTool(ctx, nil, docMoveInput{ProjectDir: root, Ref: "keph:/user/~/tasks/105-neue-aufgabe.md"})
	var moved struct {
		OK   bool   `json:"ok"`
		Tool string `json:"tool"`
		Ref  string `json:"ref"`
		From string `json:"from"`
	}
	decodeEnvelope(t, result, &moved)
	if result.IsError || moved.Tool != docToolDone || moved.Ref != "keph:/user/kamran/tasks/done/105-neue-aufgabe.md" {
		t.Fatalf("done: %+v", moved)
	}
	result, _, _ = docReopenTool(ctx, nil, docMoveInput{ProjectDir: root, Ref: moved.Ref})
	decodeEnvelope(t, result, &moved)
	if result.IsError || moved.Tool != docToolReopen || moved.Ref != "keph:/user/kamran/tasks/105-neue-aufgabe.md" {
		t.Fatalf("reopen: %+v", moved)
	}
}

func TestDocHuellenFehlercodes(t *testing.T) {
	root := newDocProject(t)
	useMemDocs(t, "user/anna/tasks/104-fremd.md", "queue/findings/007-alt.md")
	ctx := context.Background()

	cases := []struct {
		name   string
		result func() *mcp.CallToolResult
		code   string
	}{
		{"fremder User", func() *mcp.CallToolResult {
			r, _, _ := docDoneTool(ctx, nil, docMoveInput{ProjectDir: root, Ref: "keph:/user/anna/tasks/104-fremd.md"})
			return r
		}, project.DocCodeForeignUser},
		{"ohne done/", func() *mcp.CallToolResult {
			r, _, _ := docDoneTool(ctx, nil, docMoveInput{ProjectDir: root, Ref: "keph:/queue/findings/007-alt.md"})
			return r
		}, project.DocCodeDoneUnsupported},
		{"reopen außerhalb done/", func() *mcp.CallToolResult {
			r, _, _ := docReopenTool(ctx, nil, docMoveInput{ProjectDir: root, Ref: "keph:/user/~/tasks/100-x.md"})
			return r
		}, project.DocCodeWrongDir},
		{"ungültiger Name", func() *mcp.CallToolResult {
			r, _, _ := docCreateTool(ctx, nil, docCreateInput{ProjectDir: root, Kind: "tasks", Name: "!!"})
			return r
		}, project.DocCodeInvalidInput},
		{"ohne projectDir", func() *mcp.CallToolResult {
			r, _, _ := docListTool(ctx, nil, docListInput{Kind: "tasks"})
			return r
		}, "invalid_input"},
	}
	for _, c := range cases {
		result := c.result()
		var envelope struct {
			OK    bool           `json:"ok"`
			Ref   string         `json:"ref"`
			Error *errorEnvelope `json:"error"`
		}
		decodeEnvelope(t, result, &envelope)
		if !result.IsError || envelope.OK || envelope.Error == nil || envelope.Error.Code != c.code || envelope.Ref != "" {
			t.Errorf("%s: erwartet %s, bekommen %+v", c.name, c.code, envelope)
		}
	}
}

func TestDocHuellenOffenerAusgangUndNodeCodes(t *testing.T) {
	root := newDocProject(t)
	store := useMemDocs(t, "user/kamran/tasks/100-a.md")
	ctx := context.Background()
	cases := map[string]string{
		kephalaion.CodeOutcomeUnknown:  project.DocCodeOutcomeUnknown,
		kephalaion.CodeUnreachable:     project.DocCodeKephalaionUnavailable,
		kephalaion.CodeUnsupported:     project.DocCodeKephalaionUnavailable,
		kephalaion.CodeInternal:        project.DocCodeKephalaionUnavailable,
		kephalaion.CodeNodeUnreachable: project.DocCodeKephalaionUnavailable,
	}
	for code, want := range cases {
		store.writeFail = &kephalaion.ToolError{Tool: "create", Code: code, Message: "Meldung"}
		r1, _, _ := docCreateTool(ctx, nil, docCreateInput{ProjectDir: root, Kind: "tasks", Name: "b"})
		r2, _, _ := docDoneTool(ctx, nil, docMoveInput{ProjectDir: root, Ref: "keph:/user/~/tasks/100-a.md"})
		for i, result := range []*mcp.CallToolResult{r1, r2} {
			var envelope struct {
				OK    bool           `json:"ok"`
				Error *errorEnvelope `json:"error"`
			}
			decodeEnvelope(t, result, &envelope)
			if !result.IsError || envelope.OK || envelope.Error == nil || envelope.Error.Code != want {
				t.Errorf("%s, Aufruf %d: erwartet %s, bekommen %+v", code, i, want, envelope.Error)
				continue
			}
			if want == project.DocCodeOutcomeUnknown && !strings.Contains(envelope.Error.Message, "k_playbook_doc_list") {
				t.Errorf("%s: Hinweis zum Nachsehen fehlt: %s", code, envelope.Error.Message)
			}
		}
	}
}

func TestDocHuellenOhneKephalaion(t *testing.T) {
	// Ein Projekt ohne Anbindung: der echte Zugang, kein Node wird gefragt.
	root := newDocProject(t)
	ctx := context.Background()
	results := []*mcp.CallToolResult{}
	r, _, _ := docCreateTool(ctx, nil, docCreateInput{ProjectDir: root, Kind: "tasks", Name: "a"})
	results = append(results, r)
	r, _, _ = docListTool(ctx, nil, docListInput{ProjectDir: root, Kind: "tasks"})
	results = append(results, r)
	r, _, _ = docDoneTool(ctx, nil, docMoveInput{ProjectDir: root, Ref: "keph:/user/~/tasks/100-a.md"})
	results = append(results, r)
	r, _, _ = docReopenTool(ctx, nil, docMoveInput{ProjectDir: root, Ref: "keph:/user/~/tasks/done/100-a.md"})
	results = append(results, r)
	for i, result := range results {
		var envelope struct {
			Error *errorEnvelope `json:"error"`
		}
		decodeEnvelope(t, result, &envelope)
		if !result.IsError || envelope.Error == nil || envelope.Error.Code != project.DocCodeKephalaionUnavailable {
			t.Errorf("Aufruf %d: %+v", i, envelope.Error)
		}
	}
}

func TestDocKindSchemaAusDerTabelle(t *testing.T) {
	for _, schema := range []*jsonschema.Schema{docKindSchema[docCreateInput](), docKindSchema[docListInput](), docKindSchema[docGrepInput]()} {
		var got []string
		for _, value := range schema.Properties["kind"].Enum {
			got = append(got, value.(string))
		}
		if !reflect.DeepEqual(got, project.DocKindNames(project.DocKinds)) {
			t.Fatalf("enum %v", got)
		}
		for _, name := range got {
			if name == project.TodoKindName {
				t.Fatalf("todos steht im enum der doc-Werkzeuge: %v", got)
			}
		}
	}
	if _, ok := docKindSchema[docMoveInput]().Properties["kind"]; ok {
		t.Fatal("done/reopen haben kein kind")
	}
	// Die Änderungswerkzeuge haben kein kind, aber ref und since_revision
	// mit Beschreibung.
	for _, schema := range []*jsonschema.Schema{docEditSchema[docAppendInput](docEditRefAreaSchema),
		docEditSchema[docReplaceInput](docEditRefAreaSchema), docEditSchema[docSetFieldInput](docEditRefNoAreaSchema)} {
		if _, ok := schema.Properties["kind"]; ok {
			t.Fatal("Änderungswerkzeug mit kind")
		}
		if schema.Properties["ref"].Description == "" || schema.Properties["since_revision"].Description == "" {
			t.Fatalf("ref/since_revision ohne Beschreibung: %+v", schema.Properties)
		}
	}
	// append und replace nennen die Handdoku als Ziel, set_field schließt sie aus.
	if ref := docEditSchema[docReplaceInput](docEditRefAreaSchema).Properties["ref"].Description; !strings.Contains(ref, "keph:/docs/manual/") {
		t.Fatalf("replace nennt die Handdoku nicht: %s", ref)
	}
	if ref := docEditSchema[docSetFieldInput](docEditRefNoAreaSchema).Properties["ref"].Description; !strings.Contains(ref, "erreicht set_field nicht") {
		t.Fatalf("set_field schließt die Handdoku nicht aus: %s", ref)
	}
	if grep := docKindSchema[docGrepInput](); !slicesContain(grep.Required, "pattern") || slicesContain(grep.Required, "kind") {
		t.Fatalf("grep: required %v", grep.Required)
	}
}

// Includes über die Hülle: eingesetzt, mit includes: false roh, Fehler mit
// Code und Kette, includes in der Antwort.
func TestDocReadIncludes(t *testing.T) {
	root := newDocProject(t)
	for rel, content := range map[string]string{
		"test-defaults/includes/context.md":          "## Kontext\n\nBaustein.\n",
		"test-defaults/commands/k-danke.md":          "# k-danke\n\ninclude: k-playbook:/includes/context.md\n",
		"test-defaults/commands/zyklus.md":           "include: zyklus.md\n",
		"test-defaults/instructions/always/300-d.md": "## D\n\ninclude: k-playbook:/includes/context.md\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	call := func(ref string, includes *bool) docEnvelope {
		t.Helper()
		result, _, err := docReadTool(context.Background(), nil, docReadInput{ProjectDir: root, Ref: ref, Includes: includes})
		if err != nil {
			t.Fatalf("doc_read: %v", err)
		}
		var envelope docEnvelope
		decodeEnvelope(t, result, &envelope)
		return envelope
	}
	no := false
	yes := true

	envelope := call("k-playbook:/commands/k-danke.md", nil)
	if !envelope.OK || deref(envelope.Content) != "# k-danke\n\n## Kontext\n\nBaustein.\n" {
		t.Fatalf("eingesetzt: %#v", envelope)
	}
	if envelope.Includes == nil || !reflect.DeepEqual(*envelope.Includes, []project.DocInclude{{Ref: "k-playbook:/includes/context.md", Origin: "dist", Depth: 1}}) {
		t.Errorf("includes: %+v", envelope.Includes)
	}
	if e := call("k-playbook:/commands/k-danke.md", &yes); deref(e.Content) != deref(envelope.Content) {
		t.Errorf("includes: true weicht vom Standard ab: %q", deref(e.Content))
	}
	rawEnvelope := call("k-playbook:/commands/k-danke.md", &no)
	if deref(rawEnvelope.Content) != "# k-danke\n\ninclude: k-playbook:/includes/context.md\n" || rawEnvelope.Includes == nil || len(*rawEnvelope.Includes) != 0 {
		t.Errorf("includes: false: %#v", rawEnvelope)
	}
	// Ohne Include ist includes [] — immer da.
	if e := call("k-playbook:/instructions/on-demand/thema.md", nil); e.Includes == nil || len(*e.Includes) != 0 {
		t.Errorf("includes ohne Include: %#v", e.Includes)
	}
	// Das Verzeichnis setzt je Teil ein.
	if e := call("k-playbook:/instructions/always/", nil); !strings.Contains(deref(e.Content), "## D\n\n## Kontext\n\nBaustein.\n") || len(*e.Includes) != 1 {
		t.Errorf("Verzeichnis: %#v", e)
	}
	errEnvelope := call("k-playbook:/commands/zyklus.md", nil)
	if errEnvelope.OK || errEnvelope.Error == nil || errEnvelope.Error.Code != project.DocCodeIncludeCycle ||
		!strings.Contains(errEnvelope.Error.Message, "Include-Kette: k-playbook:/commands/zyklus.md → k-playbook:/commands/zyklus.md") {
		t.Errorf("Zyklus: %#v", errEnvelope.Error)
	}
	if errEnvelope.Includes != nil || errEnvelope.Content != nil {
		t.Errorf("Fehlerantwort trägt Inhalt: %#v", errEnvelope)
	}
	if e := call("k-playbook:/commands/zyklus.md", &no); !e.OK {
		t.Errorf("Zyklus roh: %#v", e.Error)
	}
	// Die Sorten includes/ und testdata/ erscheinen nicht in der Beschreibung.
	for _, text := range []string{docReadSchemaText(t), docReadDescription} {
		if strings.Contains(text, "includes/") || strings.Contains(text, "testdata/") {
			t.Errorf("Lesersorten in der Werkzeugbeschreibung: %q", text)
		}
		if strings.Contains(text, "unsupported gemeldet") {
			t.Errorf("Beschreibung nennt project:/keph: noch als unsupported: %q", text)
		}
	}
}

func TestDocReadBeschreibungGrenztCommandTexteAb(t *testing.T) {
	for _, want := range []string{
		"Nicht jeder Slash-Command hat einen Text unter commands/:",
		"Manche Assistenten-Dateien enthalten die vollständige Anweisung.",
		"Leite keinen k-playbook:-Verweis allein aus einem Command-Namen ab; verwende den ausdrücklich genannten Verweis.",
		"Ein unbekannter Verweis ist ein Fehler (not_found) — dann nicht selbst auf der Platte suchen",
	} {
		if !strings.Contains(docReadDescription, want) {
			t.Errorf("Werkzeugbeschreibung ohne %q", want)
		}
	}
}

func docReadSchemaText(t *testing.T) string {
	t.Helper()
	schema, err := jsonschema.For[docReadInput](nil)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, prop := range schema.Properties {
		text.WriteString(prop.Description)
		text.WriteString("\n")
	}
	if _, ok := schema.Properties["includes"]; !ok {
		t.Error("Schema ohne includes")
	}
	return text.String()
}

// TestDocListSeitenFilterUeberHuelle prüft den Standard-limit an der
// Außenkante, number, name, after und compact (Task 181).
func TestDocListSeitenFilterUeberHuelle(t *testing.T) {
	root := newDocProject(t)
	var names []string
	for i := 1; i <= 60; i++ {
		names = append(names, fmt.Sprintf("queue/findings/%03d-befund.md", i))
	}
	useMemDocs(t, names...)
	ctx := context.Background()

	var list struct {
		OK        bool                  `json:"ok"`
		Total     int                   `json:"total"`
		Truncated bool                  `json:"truncated"`
		Next      *project.DocListNext  `json:"next"`
		Items     []project.DocListItem `json:"items"`
		Error     struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	result, _, _ := docListTool(ctx, nil, docListInput{ProjectDir: root, Kind: "findings"})
	decodeEnvelope(t, result, &list)
	if !list.OK || len(list.Items) != 50 || list.Total != 60 || !list.Truncated || list.Next == nil {
		t.Fatalf("Standard-limit: %d Einträge, total %d, next %+v", len(list.Items), list.Total, list.Next)
	}
	after := list.Next.After
	list.Items, list.Truncated, list.Next = nil, false, nil
	result, _, _ = docListTool(ctx, nil, docListInput{ProjectDir: root, Kind: "findings", After: after})
	decodeEnvelope(t, result, &list)
	if len(list.Items) != 10 || list.Truncated || list.Next != nil {
		t.Fatalf("zweite Seite: %d Einträge", len(list.Items))
	}
	list.Items = nil
	result, _, _ = docListTool(ctx, nil, docListInput{ProjectDir: root, Kind: "findings", Number: 7})
	decodeEnvelope(t, result, &list)
	if len(list.Items) != 1 || list.Total != 1 {
		t.Fatalf("number: %+v", list)
	}
	result, _, _ = docListTool(ctx, nil, docListInput{ProjectDir: root, Kind: "findings", Limit: 100})
	decodeEnvelope(t, result, &list)
	if !result.IsError || list.Error.Code != "invalid_input" {
		t.Fatalf("limit 100 ohne compact: %+v", list)
	}
	result, _, _ = docListTool(ctx, nil, docListInput{ProjectDir: root, Kind: "findings", Limit: 100, Compact: true})
	text := result.Content[0].(*mcp.TextContent).Text
	if result.IsError || strings.Contains(text, `"updated"`) || strings.Contains(text, `"created"`) {
		t.Fatalf("compact: %s", text)
	}
}

// k_playbook_doc_read löst die eigenen Anweisungen des Users auf wie
// `k-playbook read` (Task 206): eine eigene Datei ergänzt die abgeschaltete
// Fassung darunter nicht, sie steht allein (user); im Verzeichnis always/ steht
// ein eigener Teil mit Herkunft und Ort.
func TestDocReadNutzerEbene(t *testing.T) {
	root := newDocProject(t)
	store := kephtest.New()
	store.Put("user/kamran/instructions/on-demand/aus.md", "Meine Fassung.\n")
	store.Put("user/kamran/instructions/always/2000-meins.md", "Meine Regel.\n")
	original := project.OpenDocLayersKeph
	project.OpenDocLayersKeph = func(string) (project.KephDocs, error) {
		return project.KephDocs{Store: store, User: "kamran"}, nil
	}
	t.Cleanup(func() { project.OpenDocLayersKeph = original })

	envelope, result := callDocRead(t, root, "k-playbook:/instructions/on-demand/aus.md")
	if result.IsError || !envelope.OK || deref(envelope.Content) != "Meine Fassung.\n" || (envelope.Disabled != nil && *envelope.Disabled) {
		t.Fatalf("aus.md: %#v", envelope)
	}
	parts := *envelope.Parts
	if last := parts[len(parts)-1]; last.Origin != project.DocOriginUser || last.Location != "keph:/user/kamran/instructions/on-demand/aus.md" {
		t.Errorf("parts: %+v", parts)
	}

	envelope, _ = callDocRead(t, root, "k-playbook:/instructions/always/")
	if !strings.HasSuffix(deref(envelope.Content), "## Eigen\n\nText.\n\nMeine Regel.\n") {
		t.Errorf("always/: %q", deref(envelope.Content))
	}
}
