package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/project"
)

// runPostCaptured führt `post …` mit stdin aus und fängt stdout ab.
func runPostCaptured(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	in, err := os.Create(filepath.Join(dir, "stdin"))
	if err != nil {
		t.Fatal(err)
	}
	in.WriteString(stdin)
	in.Seek(0, 0)
	out, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	beforeIn, beforeOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = in, out
	runErr := runPost(args)
	os.Stdin, os.Stdout = beforeIn, beforeOut
	out.Close()
	in.Close()
	data, _ := os.ReadFile(out.Name())
	return string(data), runErr
}

// Senden über die Kommandozeile: an sich selbst direkt in den Eingang, an
// eine andere Collection in den Ausgang; --von ist Pflicht.
func TestPostSubkommandoSenden(t *testing.T) {
	store := feedbackProject(t)
	base := []string{"send", "--sorte", "nachricht", "--an", "kamran", "--title", "Erinnerung"}
	if _, err := runPostCaptured(t, "Text\n", base...); err == nil || !strings.Contains(err.Error(), "--von") {
		t.Fatalf("ohne --von: %v", err)
	}
	stdout, err := runPostCaptured(t, "Bitte morgen prüfen.\n", append(base, "--von", "mensch")...)
	var sent project.PostSent
	if err != nil || json.Unmarshal([]byte(stdout), &sent) != nil || !sent.Zugestellt ||
		sent.Ref != "keph:/user/kamran/inbox/001-erinnerung.md" {
		t.Fatalf("an sich selbst: %q %v", stdout, err)
	}
	stdout, err = runPostCaptured(t, "Text\n", "send", "--sorte", "feedback", "--ziel", "vm:omni", "--title", "Wunsch",
		"--art", "wunsch", "--dringlichkeit", "niedrig", "--von", "mensch")
	if err != nil || json.Unmarshal([]byte(stdout), &sent) != nil || sent.Zugestellt ||
		!strings.HasPrefix(sent.Ref, "keph:/queue/post/") || !project.IsULID(sent.ID) {
		t.Fatalf("an andere Collection: %q %v", stdout, err)
	}
	if _, ok := store.Content("queue/post/" + sent.ID + ".md"); !ok {
		t.Errorf("Ausgang fehlt: %v", store.Names())
	}
	if _, err := runPostCaptured(t, "", "senden"); err == nil {
		t.Error("unbekannter Unterbefehl angenommen")
	}
}

// Ohne Unterbefehl und mit --help nur die Kurzhilfe; die Collection wird
// nicht gefragt.
func TestPostHilfeIstFolgenlos(t *testing.T) {
	store := feedbackProject(t)
	for _, args := range [][]string{{}, {"--help"}, {"help"}, {"send", "--help"}} {
		output, err := runPostCaptured(t, "", args...)
		if err != nil || !strings.Contains(output, "k-playbook post — Post") {
			t.Errorf("%v: %q %v", args, output, err)
		}
	}
	if len(store.Calls) != 0 {
		t.Errorf("Collection gefragt: %v", store.Calls)
	}
}

// Listen, Lesen und Ablegen über die Kommandozeile.
func TestPostSubkommandoEingang(t *testing.T) {
	feedbackProject(t)
	if _, err := runPostCaptured(t, "Text eins\n", "send", "--sorte", "nachricht", "--an", "kamran", "--title", "Eins",
		"--von", "mensch"); err != nil {
		t.Fatal(err)
	}
	stdout, err := runPostCaptured(t, "", "list")
	var listing project.PostListing
	if err != nil || json.Unmarshal([]byte(stdout), &listing) != nil || listing.Unread != 1 || len(listing.Items) != 1 {
		t.Fatalf("list: %q %v", stdout, err)
	}
	stdout, err = runPostCaptured(t, "", "read", "1")
	var p project.Post
	if err != nil || json.Unmarshal([]byte(stdout), &p) != nil || p.Body != "Text eins" {
		t.Fatalf("read: %q %v", stdout, err)
	}
	if _, err := runPostCaptured(t, "", "done", "1", "--since", "999"); err == nil || !strings.Contains(err.Error(), "foreign_change") {
		t.Fatalf("fremde Revision: %v", err)
	}
	stdout, err = runPostCaptured(t, "", "done", "1")
	var changed project.PostChanged
	if err != nil || json.Unmarshal([]byte(stdout), &changed) != nil || !changed.Changed || !changed.Post.Done {
		t.Fatalf("done: %q %v", stdout, err)
	}
	stdout, _ = runPostCaptured(t, "", "list", "--all")
	if json.Unmarshal([]byte(stdout), &listing) != nil || listing.Unread != 0 || len(listing.Items) != 1 {
		t.Errorf("list --all: %q", stdout)
	}
	if _, err := runPostCaptured(t, "", "read", "1", "--since", "3"); err == nil {
		t.Error("read mit --since angenommen")
	}
}

// Die Zeile zur Post im Briefing: nur bei mehr als null, Einzahl und
// Mehrzahl, keine Titel.
func TestBriefingPostZeile(t *testing.T) {
	for unread, want := range map[int]string{
		0: "",
		1: "  Post: Du hast 1 neue Nachricht (/k-post zeigt sie)\n",
		3: "  Post: Du hast 3 neue Nachrichten (/k-post zeigt sie)\n",
	} {
		if got := briefingPostLine(unread); got != want {
			t.Errorf("%d: %q, erwartet %q", unread, got, want)
		}
	}
}
