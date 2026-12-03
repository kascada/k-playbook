package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

// Die Nutzer-Ebene (Task 206): eigene Anweisungen je Nutzer unter
// user/<kephalaion.user>/instructions/always/ und …/on-demand/ in der
// Collection des Projekts — die dritte Ebene hinter k-playbook:, über dem
// Mitgelieferten und dem Projekteigenen, nur für den Nutzer, dessen User
// Kephalaion nennt.
//
// Die Nutzer-Ebene ist rein ergänzend: Sie ersetzt nichts und schaltet nichts
// ab. Ein neuer Name kommt hinzu (Herkunft user). Ein gleicher Name ergänzt
// den wirksamen Eintrag darunter (user+): in einem zusammengebauten
// Verzeichnis (always/) als eigener Teil unmittelbar hinter dem anderen, bei
// einer Einzeldatei (on-demand/) als Nachsatz hinter ihrem Text, ohne das
// Frontmatter der eigenen Datei. Ist der Eintrag darunter abgeschaltet, steht
// die eigene Datei allein (user). Eine leere eigene Datei schaltet nichts ab:
// Sie wird übergangen und als Problem gemeldet.
//
// Gefragt wird die Nutzer-Ebene nur für die Verzeichnisse in
// docUserLayerDirs, innerhalb der Überlagerung selbst (overlayDocDir,
// resolveDocFile) — Reviews, Guidelines, Commands und Includes bekommen keine.
//
// Die Nutzer-Ebene bricht nie ab: Ohne Zugang zur Collection, ohne gültigen
// User oder ohne user/<user>/instructions/ ist sie leer, ohne Meldung; was dann
// gilt, bestimmen die anderen Ebenen. Lässt sie sich bei erreichbarer
// Collection nicht auflisten oder eine Datei nicht lesen, steht das unter
// problems, und der Rest kommt trotzdem.

// Herkunft eines Eintrags der Nutzer-Ebene: user ist eine eigene Datei, die
// für sich steht; user+ ergänzt einen gleichnamigen wirksamen Eintrag
// darunter.
const (
	DocOriginUser     = "user"
	DocOriginUserPlus = "user+"
)

// docUserLayerDirs sind die Verzeichnisse unter k-playbook:, die die
// Nutzer-Ebene ergänzt. Jedes andere Verzeichnis hat keine.
var docUserLayerDirs = []string{docInstructionsRoot + "/always", docInstructionsRoot + "/on-demand"}

// isUserLayerDir meldet, ob ein Verzeichnis unter k-playbook: eine
// Nutzer-Ebene hat.
func isUserLayerDir(dir string) bool {
	for _, candidate := range docUserLayerDirs {
		if dir == candidate {
			return true
		}
	}
	return false
}

// isUserLayerFile meldet, ob eine Datei unter k-playbook: unmittelbar in
// einem Verzeichnis mit Nutzer-Ebene liegt.
func isUserLayerFile(file string) bool {
	return isUserLayerDir(path.Dir(file))
}

// isUserOrigin meldet eine Herkunft der Nutzer-Ebene.
func isUserOrigin(origin string) bool {
	return origin == DocOriginUser || origin == DocOriginUserPlus
}

// kephDocLister ist der Teil eines Stores, den die Nutzer-Ebene zum Auflisten
// braucht. *kephalaion.Client hat ihn; ein Store ohne ihn ergibt eine leere
// Ebene.
type kephDocLister interface {
	List(ctx context.Context, req kephalaion.ListRequest) ([]kephalaion.Entry, error)
}

// NewKephUserDocSource ist die Nutzer-Ebene über die Collection des Projekts.
// open ist der gemerkte Zugang, der auch keph:-Verweise öffnet
// (DocLayers.Keph): Die Nutzer-Ebene öffnet keinen eigenen. Pfade sind die
// unter k-playbook:, etwa instructions/always/2000-x.md; gelesen wird
// user/<user>/instructions/always/2000-x.md.
func NewKephUserDocSource(open func() (KephDocs, error)) DocSource {
	return &kephUserDocSource{open: open, ctx: context.Background()}
}

type kephUserDocSource struct {
	open func() (KephDocs, error)
	ctx  context.Context

	once sync.Once
	// err ist ein Fehler beim Auflisten bei erreichbarer Collection; jeder
	// Zugriff meldet ihn, die Überlagerung macht daraus ein Problem.
	err   error
	store KephDocStore
	user  string
	// files und dirs sind die Dateien und Verzeichnisse unter
	// user/<user>/, relativ dazu (instructions/…); leer ohne Zugang.
	files map[string]bool
	dirs  map[string]bool

	mu       sync.Mutex
	contents map[string][]byte
}

// load öffnet den Zugang und listet user/<user>/instructions/ einmal.
func (s *kephUserDocSource) load() error {
	s.once.Do(func() { s.err = s.index() })
	return s.err
}

func (s *kephUserDocSource) index() error {
	s.files = map[string]bool{}
	s.dirs = map[string]bool{}
	s.contents = map[string][]byte{}
	if s.open == nil {
		return nil
	}
	docs, err := s.open()
	if err != nil || docs.Store == nil || !docNamePattern.MatchString(docs.User) {
		// Ohne Zugang oder ohne User ist die Ebene leer, ohne Meldung.
		return nil
	}
	lister, ok := docs.Store.(kephDocLister)
	if !ok {
		return nil
	}
	s.store, s.user = docs.Store, docs.User
	root := s.root()
	entries, err := lister.List(s.ctx, kephalaion.ListRequest{Path: root + "/" + docInstructionsRoot, Recursive: true})
	if err != nil {
		return fmt.Errorf("%s:/%s/%s/ lässt sich nicht auflisten: %w", DocSchemeKeph, root, docInstructionsRoot, kephError(err))
	}
	for _, entry := range entries {
		rel, ok := strings.CutPrefix(entry.Name, root+"/")
		if !ok || rel == "" {
			continue
		}
		s.files[rel] = true
		for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
			s.dirs[dir] = true
		}
	}
	return nil
}

// root ist der Userbereich in der Collection, user/<user>.
func (s *kephUserDocSource) root() string {
	return docUserRoot + "/" + s.user
}

func (s *kephUserDocSource) List(dir string) ([]DocSourceEntry, error) {
	if err := s.load(); err != nil {
		return nil, err
	}
	if !s.dirs[dir] {
		return nil, &fs.PathError{Op: "readdir", Path: dir, Err: fs.ErrNotExist}
	}
	prefix := dir + "/"
	seen := map[string]bool{}
	listed := []DocSourceEntry{}
	add := func(name string, isDir bool) {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok || rest == "" || strings.Contains(rest, "/") || seen[rest] {
			return
		}
		seen[rest] = true
		listed = append(listed, DocSourceEntry{Name: rest, Dir: isDir})
	}
	for name := range s.dirs {
		add(name, true)
	}
	for name := range s.files {
		add(name, false)
	}
	sort.Slice(listed, func(i, j int) bool { return listed[i].Name < listed[j].Name })
	return listed, nil
}

func (s *kephUserDocSource) Read(file string) ([]byte, error) {
	if err := s.load(); err != nil {
		return nil, err
	}
	if !s.files[file] {
		return nil, &fs.PathError{Op: "open", Path: file, Err: fs.ErrNotExist}
	}
	s.mu.Lock()
	data, ok := s.contents[file]
	s.mu.Unlock()
	if ok {
		return data, nil
	}
	read, err := s.store.Read(s.ctx, s.root()+"/"+file)
	if err != nil {
		return nil, fmt.Errorf("%s lesen: %w", s.Locate(file), kephError(err))
	}
	if read.Kind != kephalaion.ReadKindDocument {
		// Seit dem Listing verschwunden: nicht vorhanden.
		return nil, &fs.PathError{Op: "open", Path: file, Err: fs.ErrNotExist}
	}
	data = []byte{}
	if read.Content != nil {
		data = []byte(*read.Content)
	}
	s.mu.Lock()
	s.contents[file] = data
	s.mu.Unlock()
	return data, nil
}

// Locate nennt den Ort einer eigenen Datei als keph:-Verweis mit dem echten
// User, etwa keph:/user/kamran/instructions/on-demand/x.md; leer, solange der
// User nicht bekannt ist.
func (s *kephUserDocSource) Locate(file string) string {
	_ = s.load()
	if s.user == "" {
		return ""
	}
	return DocSchemeKeph + ":/" + s.root() + "/" + strings.TrimPrefix(file, "/")
}

// userLayerLabel ist die Herkunftsangabe einer eigenen Datei in einer
// Meldung: „Nutzer“ und, wenn bekannt, ihr Ort.
func userLayerLabel(location string) string {
	if location == "" {
		return "Nutzer"
	}
	return "Nutzer " + location
}

// readUserLayerFile liest eine eigene Datei der Nutzer-Ebene für eine Datei
// unter k-playbook:. found meldet eine wirksame eigene Datei; problem ist
// gesetzt, wenn es eine gibt, die übergangen wird — unlesbar oder leer.
// Ohne Nutzer-Ebene oder ohne eigene Datei ist beides leer.
func readUserLayerFile(layers DocLayers, file string) (data []byte, location string, problem string, found bool) {
	if layers.User == nil || !isUserLayerFile(file) {
		return nil, "", "", false
	}
	ref := DocSchemeKPlaybook + ":/" + file
	data, err := layers.User.Read(file)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrDocIsDir) {
		return nil, "", "", false
	}
	location = docLocation(layers.User, file)
	if err != nil {
		return nil, location, fmt.Sprintf("%s (%s): die eigene Fassung ist nicht lesbar — übergangen: %v",
			ref, userLayerLabel(location), err), false
	}
	if isEmptyContent(data) {
		return nil, location, fmt.Sprintf("%s (%s): die eigene Datei ist leer — sie schaltet nichts ab und ist übergangen",
			ref, userLayerLabel(location)), false
	}
	return data, location, "", true
}

// appendUserSupplement hängt den Rumpf einer eigenen Datei als persönliche
// Ergänzung hinter den Text einer Datei darunter: durch eine Leerzeile
// getrennt, ohne das Frontmatter der eigenen Datei. Das Frontmatter der Datei
// darunter bleibt vorn stehen, Titel und Beschreibung kommen von ihr.
func appendUserSupplement(lower []byte, user []byte) []byte {
	body := docBody(user)
	if body == "" {
		return lower
	}
	return []byte(strings.TrimRight(string(lower), "\n") + "\n\n" + body + "\n")
}

// overlayUserDir legt die Nutzer-Ebene über die schon überlagerten Einträge
// eines Verzeichnisses aus docUserLayerDirs (overlayDocDir). In einem
// zusammengebauten Verzeichnis wird jede eigene Datei ein eigener Eintrag,
// bei gleichem Namen unmittelbar hinter dem anderen; sonst ergänzt sie den
// gleichnamigen Eintrag (appendUserSupplement). Was übergangen wird, kommt
// als Problem zurück. found meldet, ob es das Verzeichnis in einer Ebene
// gibt.
func overlayUserDir(layers DocLayers, dir string, keep func(name string) bool, entries []docDirEntry, lowerFound bool) ([]docDirEntry, []string, bool) {
	ref := DocSchemeKPlaybook + ":/" + dir + "/"
	names, found, err := listDocLayer(layers.User, dir)
	if err != nil {
		location := docLocation(layers.User, dir) + "/"
		if location == "/" {
			location = ""
		}
		if inner := errors.Unwrap(err); inner != nil {
			err = inner
		}
		return entries, []string{fmt.Sprintf("%s (%s): die eigenen Anweisungen sind nicht lesbar — übergangen: %v",
			ref, userLayerLabel(location), err)}, lowerFound
	}
	if !found {
		return entries, nil, lowerFound
	}
	sort.Strings(names)

	separate := isAssembledDocDir(dir)
	index := make(map[string]int, len(entries))
	for i, entry := range entries {
		index[entry.Name] = i
	}
	problems := []string{}
	for _, name := range names {
		if keep != nil && !keep(name) {
			continue
		}
		data, location, problem, ok := readUserLayerFile(layers, path.Join(dir, name))
		if problem != "" {
			problems = append(problems, problem)
		}
		if !ok {
			continue
		}
		own := docDirEntry{Name: name, Origin: DocOriginUser, Location: location, Content: data}
		i, hasLower := index[name]
		switch {
		case hasLower && !entries[i].Disabled && !separate:
			entries[i].Origin = DocOriginUserPlus
			entries[i].Location = location
			entries[i].Content = appendUserSupplement(entries[i].Content, data)
		case hasLower && !separate:
			// Die Fassung darunter ist abgeschaltet: die eigene steht allein.
			entries[i] = own
		default:
			if hasLower && !entries[i].Disabled {
				own.Origin = DocOriginUserPlus
			}
			entries = append(entries, own)
		}
	}
	// Nach Namen, stabil: Bei gleichem Namen bleibt der Eintrag darunter vor
	// dem eigenen.
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries, problems, true
}
