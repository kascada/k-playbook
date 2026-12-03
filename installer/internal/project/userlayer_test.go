package project

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
)

// userLayerStore baut die Collection mit eigenen Anweisungen des Users kamran
// im Speicher: die übergebenen Dateien unter user/kamran/instructions/, dazu
// Dokumente daneben, die die Nutzer-Ebene nie sehen darf — eigene Tasks,
// eigene Reviews und Bausteine außerhalb von instructions/ und die
// Anweisungen eines anderen Users.
func userLayerStore(files map[string]string) *kephtest.Store {
	store := kephtest.New()
	store.Put("user/kamran/tasks/001-a.md", "# Task\n")
	store.Put("user/kamran/reviews/review-code.md", "# Eigenes Review\n")
	store.Put("user/kamran/includes/baustein.md", "Eigener Baustein.\n")
	store.Put("user/anna/instructions/always/2000-anna.md", "## Anna\n")
	store.Put("user/anna/instructions/on-demand/muster.md", "Anna ergänzt.\n")
	for rel, content := range files {
		store.Put("user/kamran/instructions/"+rel, content)
	}
	return store
}

// userLayers sind die drei Ebenen im Speicher: Mitgeliefertes aus dist, die
// projekteigene Ebene aus project, die Nutzer-Ebene über den Zugang open.
func userLayers(t *testing.T, dist map[string]string, project map[string]string, open func() (KephDocs, error)) DocLayers {
	t.Helper()
	layers, _ := projectLayers(t, defaultsStore(dist), projectLayerStore(project))
	layers.User = NewKephUserDocSource(open)
	return layers
}

// openUserStore ist ein Zugang zur Collection mit dem User kamran.
func openUserStore(store KephDocStore) func() (KephDocs, error) {
	return func() (KephDocs, error) { return KephDocs{Store: store, User: "kamran"}, nil }
}

// always/ über drei Ebenen: ein neuer Name kommt hinzu (user), ein gleicher
// Name steht als eigener Teil unmittelbar hinter dem anderen (user+), hinter
// einem abgeschalteten steht er allein (user). Numerisch sortiert über alle
// Ebenen; eine leere eigene Datei und eine ohne Ziffer vorn sind Probleme.
func TestUserLayerAlways(t *testing.T) {
	dist := map[string]string{
		"instructions/always/010-a.md": "A.\n",
		"instructions/always/100-b.md": "B.\n",
		"instructions/always/300-c.md": "C.\n",
	}
	project := map[string]string{
		"instructions/always/1000-p.md": "P.\n",
		"instructions/always/300-c.md":  "",
	}
	user := userLayerStore(map[string]string{
		"always/2000-eigen.md": "---\ntitle: Eigen\n---\n\nEigen.\n",
		"always/100-b.md":      "B eigen.\n",
		"always/300-c.md":      "C eigen.\n",
		"always/050-leer.md":   "# nur Überschrift\n",
		"always/notiz.md":      "Notiz.\n",
		"always/README.md":     "# Liesmich\n",
	})
	layers := userLayers(t, dist, project, openUserStore(user))

	result := mustResolveDoc(t, layers, "k-playbook:/instructions/always/")
	want := []DocPart{
		{Name: "010-a.md", Origin: DocOriginDist},
		{Name: "100-b.md", Origin: DocOriginDist},
		{Name: "100-b.md", Origin: DocOriginUserPlus, Location: "keph:/user/kamran/instructions/always/100-b.md"},
		{Name: "300-c.md", Origin: DocOriginOverride, Location: "keph:/k-playbook/instructions/always/300-c.md", Disabled: true},
		{Name: "300-c.md", Origin: DocOriginUser, Location: "keph:/user/kamran/instructions/always/300-c.md"},
		{Name: "1000-p.md", Origin: DocOriginLocal, Location: "keph:/k-playbook/instructions/always/1000-p.md"},
		{Name: "2000-eigen.md", Origin: DocOriginUser, Location: "keph:/user/kamran/instructions/always/2000-eigen.md"},
	}
	if !reflect.DeepEqual(result.Parts, want) {
		t.Errorf("Teile:\n%+v\nerwartet\n%+v", result.Parts, want)
	}
	if result.Content != "A.\n\nB.\n\nB eigen.\n\nC eigen.\n\nP.\n\nEigen.\n" {
		t.Errorf("Inhalt:\n%s", result.Content)
	}
	if len(result.Problems) != 2 ||
		!strings.Contains(result.Problems[0], "050-leer.md (Nutzer keph:/user/kamran/instructions/always/050-leer.md): die eigene Datei ist leer") ||
		!strings.Contains(result.Problems[1], "notiz.md (Nutzer): der Name beginnt nicht mit einer Ziffer") {
		t.Errorf("Probleme: %q", result.Problems)
	}
	for _, foreign := range []string{"Anna", "Liesmich"} {
		if strings.Contains(result.Content, foreign) {
			t.Errorf("Inhalt enthält %q:\n%s", foreign, result.Content)
		}
	}

	// Dasselbe als Teile mit Inhalt, wie das Briefing sie liest.
	parts, _, problems, _, err := assembleDocDir(context.Background(), layers, "instructions/always", DocReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != len(want) || len(problems) != 2 {
		t.Errorf("assembleDocDir: %d Teile, %d Probleme", len(parts), len(problems))
	}

	// Eine Einzeldatei aus always/ mit gleichem Namen: der Text darunter, die
	// eigene als Nachsatz.
	single := mustResolveDoc(t, layers, "k-playbook:/instructions/always/100-b.md")
	if single.Content != "B.\n\nB eigen.\n" || len(single.Parts) != 2 || single.Parts[1].Origin != DocOriginUserPlus {
		t.Errorf("Einzeldatei 100-b.md: %+v", single)
	}
}

// on-demand/ über drei Ebenen: eine eigene Datei mit gleichem Namen ergänzt
// die wirksame Fassung darunter (user+, ihr Frontmatter fällt weg, Includes
// eingesetzt), steht hinter einer abgeschalteten allein (user), kommt mit
// neuem Namen hinzu (user); eine leere wird übergangen und gemeldet.
func TestUserLayerOnDemand(t *testing.T) {
	dist := map[string]string{
		"instructions/on-demand/muster.md":  "---\ntitle: Muster\ndescription: Zeigt den Aufbau.\n---\n\n## Muster\n",
		"instructions/on-demand/aus.md":     "## Aus mitgeliefert\n",
		"instructions/on-demand/release.md": "## Release\n",
		"includes/baustein.md":              "Baustein mitgeliefert.\n",
	}
	project := map[string]string{
		"instructions/on-demand/aus.md": "",
	}
	user := userLayerStore(map[string]string{
		"on-demand/muster.md":  "---\ntitle: Mein Muster\n---\n\nMeine Ergänzung.\n\ninclude: k-playbook:/includes/baustein.md\n",
		"on-demand/aus.md":     "---\ntitle: Aus eigen\n---\n\n## Aus eigen\n",
		"on-demand/eigen.md":   "---\ntitle: Eigen\ndescription: Nur meins.\n---\n\n## Eigen\n",
		"on-demand/release.md": "\n\n",
		"on-demand/leer.md":    "",
	})
	layers := userLayers(t, dist, project, openUserStore(user))

	muster := mustResolveDoc(t, layers, "k-playbook:/instructions/on-demand/muster.md")
	if muster.Content != "---\ntitle: Muster\ndescription: Zeigt den Aufbau.\n---\n\n## Muster\n\nMeine Ergänzung.\n\nBaustein mitgeliefert.\n" {
		t.Errorf("muster.md:\n%s", muster.Content)
	}
	wantParts := []DocPart{
		{Name: "muster.md", Origin: DocOriginDist},
		{Name: "muster.md", Origin: DocOriginUserPlus, Location: "keph:/user/kamran/instructions/on-demand/muster.md"},
	}
	if !reflect.DeepEqual(muster.Parts, wantParts) || muster.Disabled {
		t.Errorf("muster.md Teile: %+v", muster.Parts)
	}
	raw, err := ResolveDocRefWith(context.Background(), layers, "k-playbook:/instructions/on-demand/muster.md", DocReadOptions{Raw: true})
	if err != nil || !strings.HasSuffix(raw.Content, "Meine Ergänzung.\n\ninclude: k-playbook:/includes/baustein.md\n") {
		t.Errorf("muster.md roh: %v\n%s", err, raw.Content)
	}

	aus := mustResolveDoc(t, layers, "k-playbook:/instructions/on-demand/aus.md")
	if aus.Disabled || aus.Hint != "" || aus.Content != "---\ntitle: Aus eigen\n---\n\n## Aus eigen\n" ||
		aus.Parts[len(aus.Parts)-1].Origin != DocOriginUser || !aus.Parts[0].Disabled {
		t.Errorf("aus.md: %+v", aus)
	}

	eigen := mustResolveDoc(t, layers, "k-playbook:/instructions/on-demand/eigen.md")
	if eigen.Content != "---\ntitle: Eigen\ndescription: Nur meins.\n---\n\n## Eigen\n" ||
		!reflect.DeepEqual(eigen.Parts, []DocPart{{Name: "eigen.md", Origin: DocOriginUser, Location: "keph:/user/kamran/instructions/on-demand/eigen.md"}}) {
		t.Errorf("eigen.md: %+v", eigen)
	}

	release := mustResolveDoc(t, layers, "k-playbook:/instructions/on-demand/release.md")
	if release.Content != "## Release\n" || len(release.Parts) != 1 || len(release.Problems) != 1 ||
		!strings.Contains(release.Problems[0], "die eigene Datei ist leer — sie schaltet nichts ab") {
		t.Errorf("release.md: %+v", release)
	}
	err = expectDocError(t, layers, "k-playbook:/instructions/on-demand/leer.md", DocCodeNotFound)
	if err != nil && !strings.Contains(err.Error(), "keph:/user/kamran/instructions/on-demand/leer.md") {
		t.Errorf("leer.md: Meldung nennt die eigene Datei nicht: %v", err)
	}

	// Die Einträge, wie das Briefing sie listet: Titel und Beschreibung von
	// der Fassung darunter, Herkunft und Ort von der eigenen Datei.
	entries, problems, err := briefingEntries(layers, catalogKind{name: "on-demand", dirName: briefingOnDemandDir, suffix: ".md"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]BriefingEntry{}
	for _, entry := range entries {
		got[strings.TrimPrefix(entry.Ref, "k-playbook:/instructions/on-demand/")] = entry
	}
	wantEntries := map[string]BriefingEntry{
		"aus.md": {Ref: "k-playbook:/instructions/on-demand/aus.md", Title: "Aus eigen", Origin: DocOriginUser,
			Location: "keph:/user/kamran/instructions/on-demand/aus.md"},
		"eigen.md": {Ref: "k-playbook:/instructions/on-demand/eigen.md", Title: "Eigen", Description: "Nur meins.", Origin: DocOriginUser,
			Location: "keph:/user/kamran/instructions/on-demand/eigen.md"},
		"muster.md": {Ref: "k-playbook:/instructions/on-demand/muster.md", Title: "Muster", Description: "Zeigt den Aufbau.",
			Origin: DocOriginUserPlus, Location: "keph:/user/kamran/instructions/on-demand/muster.md"},
		"release.md": {Ref: "k-playbook:/instructions/on-demand/release.md", Title: "Release", Origin: DocOriginDist},
	}
	if !reflect.DeepEqual(got, wantEntries) {
		t.Errorf("Einträge:\n%+v\nerwartet\n%+v", got, wantEntries)
	}
	if len(problems) != 2 || !strings.Contains(strings.Join(problems, "\n"), "leer.md") ||
		!strings.Contains(strings.Join(problems, "\n"), "release.md") {
		t.Errorf("Probleme: %q", problems)
	}
}

// Ohne Zugang, ohne gültigen User, ohne Liste im Store oder ohne eigene
// Anweisungen bleibt alles wie ohne Nutzer-Ebene, ohne Problem.
func TestUserLayerOhneZugangUnveraendert(t *testing.T) {
	dist := map[string]string{
		"instructions/always/010-a.md":     "## A\n",
		"instructions/on-demand/muster.md": "## Muster\n",
	}
	project := map[string]string{"instructions/always/1000-p.md": "P.\n"}
	baseline, _ := projectLayers(t, defaultsStore(dist), projectLayerStore(project))
	refs := []string{"k-playbook:/instructions/always/", "k-playbook:/instructions/on-demand/muster.md"}
	expected := map[string]DocResult{}
	for _, ref := range refs {
		expected[ref] = mustResolveDoc(t, baseline, ref)
	}

	withOther := userLayerStore(nil)
	for name, open := range map[string]func() (KephDocs, error){
		"ohne Kephalaion": func() (KephDocs, error) {
			return KephDocs{}, docRefErrorf(DocCodeKephalaionUnavailable, "Kephalaion ist für dieses Projekt nicht bereit")
		},
		"ohne User":         func() (KephDocs, error) { return KephDocs{Store: userLayerStore(nil), User: ""}, nil },
		"ohne Liste":        func() (KephDocs, error) { return KephDocs{Store: &fakeKephStore{}, User: "kamran"}, nil },
		"ohne Verzeichnis":  openUserStore(withOther),
		"anderer User leer": func() (KephDocs, error) { return KephDocs{Store: withOther, User: "berta"}, nil },
	} {
		layers := userLayers(t, dist, project, open)
		for _, ref := range refs {
			result := mustResolveDoc(t, layers, ref)
			if !reflect.DeepEqual(result, expected[ref]) {
				t.Errorf("%s, %s:\n%+v\nerwartet\n%+v", name, ref, result, expected[ref])
			}
		}
		entries, problems, err := briefingEntries(layers, catalogKind{name: "on-demand", dirName: briefingOnDemandDir, suffix: ".md"})
		if err != nil || len(problems) != 0 || len(entries) != 1 || entries[0].Origin != DocOriginDist {
			t.Errorf("%s: Einträge %+v, Probleme %q, Fehler %v", name, entries, problems, err)
		}
	}
	// Ohne Nutzer-Ebene eine nicht vorhandene Datei: weiter not_found.
	layers := userLayers(t, dist, project, openUserStore(withOther))
	expectDocError(t, layers, "k-playbook:/instructions/on-demand/gibtsnicht.md", DocCodeNotFound)
}

// Scheitert das Auflisten oder Lesen der Nutzer-Ebene bei erreichbarer
// Collection, steht das unter problems; Briefing und Lesewege brechen nicht
// ab, die anderen Ebenen kommen unverändert.
func TestUserLayerLesefehlerIstProblem(t *testing.T) {
	dist := map[string]string{
		"instructions/always/010-a.md":     "## A\n",
		"instructions/on-demand/muster.md": "## Muster\n",
	}
	files := map[string]string{"always/2000-eigen.md": "Eigen.\n", "on-demand/muster.md": "Ergänzung.\n"}

	listFails := userLayerStore(files)
	listFails.Fail["list"] = &kephalaion.ToolError{Tool: "list", Message: "keine Rechte"}
	readFails := userLayerStore(files)
	readFails.Fail["read"] = &kephalaion.ToolError{Tool: "read", Message: "kaputt"}

	for name, store := range map[string]*kephtest.Store{"auflisten": listFails, "lesen": readFails} {
		layers := userLayers(t, dist, nil, openUserStore(store))

		always := mustResolveDoc(t, layers, "k-playbook:/instructions/always/")
		if always.Content != "## A\n" || len(always.Problems) != 1 || !strings.Contains(always.Problems[0], "(Nutzer keph:/user/kamran/instructions/") {
			t.Errorf("%s, always/: %q, Probleme %q", name, always.Content, always.Problems)
		}
		muster := mustResolveDoc(t, layers, "k-playbook:/instructions/on-demand/muster.md")
		if muster.Content != "## Muster\n" || len(muster.Problems) != 1 || !strings.Contains(muster.Problems[0], "nicht lesbar") {
			t.Errorf("%s, muster.md: %q, Probleme %q", name, muster.Content, muster.Problems)
		}
		entries, problems, err := briefingEntries(layers, catalogKind{name: "on-demand", dirName: briefingOnDemandDir, suffix: ".md"})
		if err != nil || len(entries) != 1 || entries[0].Origin != DocOriginDist || len(problems) != 1 {
			t.Errorf("%s, Einträge: %+v, Probleme %q, Fehler %v", name, entries, problems, err)
		}
	}
}

// catchAllDocSource liefert für jeden Pfad eine Datei und für jedes
// Verzeichnis einen Eintrag — eine Nutzer-Ebene, die überall etwas hätte.
type catchAllDocSource struct{}

func (catchAllDocSource) List(dir string) ([]DocSourceEntry, error) {
	return []DocSourceEntry{{Name: "review-code.md"}, {Name: "betrieb.md"}, {Name: "baustein.md"}, {Name: "k-x.md"}}, nil
}

func (catchAllDocSource) Read(file string) ([]byte, error) {
	if strings.HasPrefix(file, "instructions/") {
		return nil, &fs.PathError{Op: "open", Path: file, Err: fs.ErrNotExist}
	}
	return []byte("# Nutzer-Ebene\n"), nil
}

// Die Nutzer-Ebene gilt nur für instructions/always/ und
// instructions/on-demand/: Reviews, Guidelines, Includes und Commands bleiben
// unverändert, auch wenn die Quelle der Nutzer-Ebene dort etwas hätte — die
// Beschränkung sitzt in der Überlagerung selbst. Ebenso die Kataloge der
// Kontextausgabe.
func TestUserLayerNurAnweisungen(t *testing.T) {
	dist := map[string]string{
		"instructions/always/010-a.md":     "## A\n",
		"instructions/on-demand/muster.md": "---\ntitle: Muster\n---\n\ninclude: k-playbook:/includes/baustein.md\n",
		"reviews/review-code.md":           "# Code\n",
		"guidelines/betrieb.md":            "# Betrieb\n",
		"includes/baustein.md":             "Baustein mitgeliefert.\n",
	}
	baseline, _ := projectLayers(t, defaultsStore(dist), projectLayerStore(nil))
	for _, user := range []DocSource{catchAllDocSource{}, NewKephUserDocSource(openUserStore(userLayerStore(nil)))} {
		layers := baseline
		layers.User = user
		for _, ref := range []string{"k-playbook:/reviews/review-code.md", "k-playbook:/guidelines/betrieb.md",
			"k-playbook:/includes/baustein.md", "k-playbook:/instructions/on-demand/muster.md"} {
			if got, want := mustResolveDoc(t, layers, ref), mustResolveDoc(t, baseline, ref); !reflect.DeepEqual(got, want) {
				t.Errorf("%T, %s:\n%+v\nerwartet\n%+v", user, ref, got, want)
			}
		}
		for _, kind := range []catalogKind{catalogKindNamed("reviews"), guidelinesKind} {
			got, problems, err := briefingEntries(layers, kind)
			want, _, _ := briefingEntries(baseline, kind)
			if err != nil || len(problems) != 0 || !reflect.DeepEqual(got, want) {
				t.Errorf("%T, %s: %+v, Probleme %q, Fehler %v", user, kind.name, got, problems, err)
			}
		}
		entries, problems, found, err := overlayDocDir(layers, "commands", nil)
		if err != nil || found || len(entries) != 0 || len(problems) != 0 {
			t.Errorf("%T, commands: %+v %q %v %v", user, entries, problems, found, err)
		}
	}
}

// Die Nutzer-Ebene öffnet keinen eigenen Zugang: Sie fragt den gemerkten der
// keph:-Verweise, höchstens einmal je Auflösung.
func TestUserLayerNutztGemerktenZugang(t *testing.T) {
	calls := 0
	store := userLayerStore(map[string]string{"always/2000-eigen.md": "Eigen.\n"})
	keph := memoKephDocs(func() (KephDocs, error) {
		calls++
		return KephDocs{Store: store, User: "kamran"}, nil
	})
	layers := userLayers(t, map[string]string{"instructions/always/010-a.md": "## A\n"}, nil, keph)
	layers.Keph = keph
	if got := mustResolveDoc(t, layers, "k-playbook:/instructions/always/"); got.Content != "## A\n\nEigen.\n" {
		t.Errorf("always/: %q", got.Content)
	}
	if _, err := ResolveDocRef(layers, "keph:/user/~/tasks/001-a.md"); err != nil {
		t.Errorf("keph: %v", err)
	}
	if calls != 1 {
		t.Errorf("Zugang %d-mal geöffnet, erwartet einmal", calls)
	}
}

// ProjectDocLayers baut die Nutzer-Ebene über OpenDocLayersKeph; ohne
// bereites Kephalaion ist sie leer, ohne Fehler.
func TestProjectDocLayersNutzerEbene(t *testing.T) {
	root := newBriefingProject(t)
	stubDocLayersKeph(t, func(string) (KephDocs, error) {
		return KephDocs{Store: userLayerStore(map[string]string{"on-demand/muster.md": "Meine Ergänzung.\n"}), User: "kamran"}, nil
	})
	result := mustResolveDoc(t, ProjectDocLayers(root), "k-playbook:/instructions/on-demand/muster.md")
	if !strings.HasSuffix(result.Content, "## Muster\n\nMeine Ergänzung.\n") || result.Parts[len(result.Parts)-1].Origin != DocOriginUserPlus {
		t.Errorf("muster.md: %+v", result)
	}

	stubDocLayersKeph(t, func(string) (KephDocs, error) {
		return KephDocs{}, errors.New("nicht bereit")
	})
	result = mustResolveDoc(t, ProjectDocLayers(root), "k-playbook:/instructions/on-demand/muster.md")
	if strings.Contains(result.Content, "Meine Ergänzung") || len(result.Parts) != 1 || len(result.Problems) != 0 {
		t.Errorf("ohne Kephalaion: %+v", result)
	}
}

// stubDocLayersKeph setzt für einen Test den Zugang hinter ProjectDocLayers.
func stubDocLayersKeph(t *testing.T, open func(string) (KephDocs, error)) {
	t.Helper()
	original := OpenDocLayersKeph
	OpenDocLayersKeph = open
	t.Cleanup(func() { OpenDocLayersKeph = original })
}

// Das Briefing trägt die Nutzer-Ebene: Teile von always/ und Einträge von
// on-demand/ mit Herkunft user bzw. user+ und dem keph:-Ort der eigenen Datei,
// übergangene eigene Dateien unter documents.always.problems — derselbe Text
// wie `k-playbook read`. Ohne Kephalaion ist es dasselbe Briefing wie ohne
// Nutzer-Ebene.
func TestBriefingNutzerEbene(t *testing.T) {
	root := newBriefingProject(t)
	stubBriefingDocs(t, unavailableDocs)
	stubDocLayersKeph(t, func(string) (KephDocs, error) {
		return KephDocs{}, errors.New("nicht bereit")
	})
	baseline, err := BuildBriefing(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}

	stubDocLayersKeph(t, func(string) (KephDocs, error) {
		return KephDocs{Store: userLayerStore(map[string]string{
			"always/2000-eigen.md": "---\ntitle: Meine Regel\n---\n\n## Meine Regel\n\nText.\n",
			"always/100-wissen.md": "Mein Zusatz.\n",
			"on-demand/muster.md":  "---\ntitle: Mein Muster\n---\n\nMeine Ergänzung.\n",
			"on-demand/release.md": "---\ntitle: Mein Release\n---\n\n## Release\n\nSo mache ich es.\n",
			"on-demand/zusatz.md":  "---\ntitle: Zusatz\ndescription: Nur für mich.\n---\n\n## Zusatz\n\nText.\n",
			"on-demand/leer.md":    "",
			"always/3000-ohne.md":  "# nur Überschrift\n",
			"on-demand/notiz.txt":  "kein Markdown\n",
		}), User: "kamran"}, nil
	})
	briefing, err := BuildBriefing(context.Background(), root)
	if err != nil {
		t.Fatalf("BuildBriefing: %v", err)
	}
	always := briefing.Documents.Always
	wantAlways := append(append([]BriefingEntry{}, baseline.Documents.Always.Parts[:2]...),
		BriefingEntry{Ref: "k-playbook:/instructions/always/100-wissen.md", Title: "100-wissen.md", Origin: DocOriginUserPlus,
			Location: "keph:/user/kamran/instructions/always/100-wissen.md"})
	wantAlways = append(wantAlways, baseline.Documents.Always.Parts[2:]...)
	wantAlways = append(wantAlways, BriefingEntry{Ref: "k-playbook:/instructions/always/2000-eigen.md", Title: "Meine Regel",
		Origin: DocOriginUser, Location: "keph:/user/kamran/instructions/always/2000-eigen.md"})
	if !reflect.DeepEqual(always.Parts, wantAlways) {
		t.Errorf("always.parts:\n%+v\nerwartet\n%+v", always.Parts, wantAlways)
	}
	wantContent := "## Verweise\n\nText.\n\n## Projektwissen lokal\n\nText.\n\nMein Zusatz.\n\n## Eigene Anweisung\n\nText.\n\n## Meine Regel\n\nText.\n"
	if always.Content != wantContent {
		t.Errorf("always.content:\n%q\nerwartet\n%q", always.Content, wantContent)
	}
	problems := strings.Join(always.Problems, "\n")
	for _, want := range []string{"notiz.md", "3000-ohne.md (Nutzer keph:/user/kamran/instructions/always/3000-ohne.md): die eigene Datei ist leer",
		"leer.md (Nutzer keph:/user/kamran/instructions/on-demand/leer.md): die eigene Datei ist leer"} {
		if !strings.Contains(problems, want) {
			t.Errorf("always.problems nennt %q nicht: %q", want, always.Problems)
		}
	}
	if len(always.Problems) != 3 {
		t.Errorf("always.problems: %q", always.Problems)
	}
	read, err := ResolveDocRef(ProjectDocLayers(root), always.Ref)
	if err != nil || read.Content != always.Content {
		t.Errorf("Briefing und read liefern verschiedene Texte: %v\n%q\n%q", err, always.Content, read.Content)
	}

	wantOnDemand := []BriefingEntry{
		{Ref: "k-playbook:/instructions/on-demand/eigen.md", Title: "Eigen auf Abruf", Origin: DocOriginLocal,
			Location: "keph:/k-playbook/instructions/on-demand/eigen.md"},
		{Ref: "k-playbook:/instructions/on-demand/muster.md", Title: "Muster", Description: "Zeigt den Aufbau.", Origin: DocOriginUserPlus,
			Location: "keph:/user/kamran/instructions/on-demand/muster.md"},
		{Ref: "k-playbook:/instructions/on-demand/release.md", Title: "Mein Release", Origin: DocOriginUser,
			Location: "keph:/user/kamran/instructions/on-demand/release.md"},
		{Ref: "k-playbook:/instructions/on-demand/zusatz.md", Title: "Zusatz", Description: "Nur für mich.", Origin: DocOriginUser,
			Location: "keph:/user/kamran/instructions/on-demand/zusatz.md"},
	}
	if !reflect.DeepEqual(briefing.Documents.OnDemand, wantOnDemand) {
		t.Errorf("onDemand:\n%+v\nerwartet\n%+v", briefing.Documents.OnDemand, wantOnDemand)
	}
	if !reflect.DeepEqual(briefing.Documents.Reviews, baseline.Documents.Reviews) ||
		!reflect.DeepEqual(briefing.Documents.Guidelines, baseline.Documents.Guidelines) {
		t.Errorf("Reviews oder Leitlinien verändert:\n%+v\n%+v", briefing.Documents.Reviews, briefing.Documents.Guidelines)
	}
}
