package project

import (
	"context"
	"strings"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/inventory"
	"github.com/kascada/k-playbook/installer/internal/kephalaion"
	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
)

type rebuildStore struct {
	*kephtest.Store
	calls int
	at    int
	err   error
}

func (s *rebuildStore) RebuildDocs(context.Context) (kephalaion.DocsRebuild, error) {
	s.calls++
	s.at = len(s.Calls)
	return kephalaion.DocsRebuild{Status: "rebuilt"}, s.err
}

func (s *rebuildStore) expect(t *testing.T, want int) {
	t.Helper()
	if s.calls != want || (want > 0 && s.at != len(s.Calls)) {
		t.Fatalf("Neubau: %d Aufrufe, letzter nach %d von %d Store-Aufrufen; erwartet %d am Ende", s.calls, s.at, len(s.Calls), want)
	}
	s.calls = 0
}

func TestDocsRebuildPublish(t *testing.T) {
	ctx := context.Background()
	const doc = "---\ntitle: Test\ndescription: Test\n---\n"
	root := t.TempDir()
	s := &rebuildStore{Store: kephtest.New()}
	work := NewDocsWork(root, s, "vm:test").WithTemplates(repoDefaultsSource(t))
	checkout := func() {
		t.Helper()
		if _, err := work.Checkout(ctx, "code", DocsCheckoutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	publish := func(opts DocsPublishOptions) DocsPublishResult {
		t.Helper()
		r, err := work.Publish(ctx, "code", opts)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	checkout()
	writeWorkFile(t, root, "a.md", doc)
	writeWorkFile(t, root, "b.md", doc)
	publish(DocsPublishOptions{Check: true})
	s.expect(t, 0)
	writeWorkFile(t, root, "b.md", "ohne Frontmatter")
	if _, err := work.Publish(ctx, "code", DocsPublishOptions{}); err == nil {
		t.Fatal("ungültiger Plan nicht abgelehnt")
	}
	s.expect(t, 0)
	writeWorkFile(t, root, "b.md", doc)
	s.err = &kephalaion.ToolError{Code: "unreachable", Message: "Abhilfe: rebuild_docs"}
	r := publish(DocsPublishOptions{})
	s.expect(t, 1)
	if !r.Cleaned || r.Readme.Status != DocsCreated || r.Rebuild == nil || r.Rebuild.Code != "unreachable" || !strings.Contains(r.Rebuild.Summary(), "Warnung:") || r.Docs[0].Status != DocsCreated || r.Docs[1].Status != DocsCreated {
		t.Fatalf("Schreibergebnis und Warnung: %+v", r)
	}
	s.err = nil
	checkout()
	removeWorkFile(t, root, "a.md")
	r = publish(DocsPublishOptions{})
	s.expect(t, 1)
	if r.Docs[0].Status != DocsDeleted || r.Rebuild == nil {
		t.Fatalf("Löschung: %+v", r)
	}
	checkout()
	r = publish(DocsPublishOptions{})
	s.expect(t, 0)
	if r.Rebuild != nil {
		t.Fatal("Neubau bei unverändertem publish")
	}
	checkout()
	s.Put("docs/generated/code/README.md", "alte Vorlage")
	s.Put("docs/generated/code/c.md", doc)
	writeWorkFile(t, root, "c.md", doc)
	r = publish(DocsPublishOptions{})
	s.expect(t, 1)
	if r.Rebuild == nil || r.Readme.Status != DocsWritten || len(r.Open) != 1 {
		t.Fatalf("Teilerfolg, nur README: %+v", r)
	}
}

func TestDocsRebuildReadmeAndSetup(t *testing.T) {
	ctx := context.Background()
	s := &rebuildStore{Store: kephtest.New()}
	templates := repoDefaultsSource(t)
	readmes := NewDocsReadmes(s, templates)
	readmes.PublishOne(ctx, "manual", DocsReadmeOptions{Check: true})
	if _, err := readmes.All(ctx, DocsReadmeOptions{Check: true}); err != nil {
		t.Fatal(err)
	}
	s.expect(t, 0)
	if r := readmes.PublishOne(ctx, "manual", DocsReadmeOptions{}); r.Rebuild == nil {
		t.Fatal("Neubau für einzelne README fehlt")
	}
	s.expect(t, 1)
	if r, err := readmes.All(ctx, DocsReadmeOptions{}); err != nil || r.Rebuild == nil || len(r.Readmes) < 2 {
		t.Fatalf("README-Lauf: %+v, %v", r, err)
	}
	s.expect(t, 1)
	if r, err := readmes.All(ctx, DocsReadmeOptions{}); err != nil || r.Rebuild != nil {
		t.Fatalf("unverändert: %+v, %v", r, err)
	}
	s.expect(t, 0)
	s = &rebuildStore{Store: kephtest.New()}
	stubSetupDocsReadmes(t, s, templates)
	root := t.TempDir()
	if err := CreateConfig(root, "."); err != nil {
		t.Fatal(err)
	}
	setup, err := ApplyAssistantSetup(root)
	if err != nil || !setup.Readmes.Changed() || setup.Readmes.Rebuild == nil || !strings.Contains(DescribeSetupReadmes(setup.Readmes), "rebuilt") {
		t.Fatalf("Einrichten: %+v, %v", setup, err)
	}
	s.expect(t, 1)
}

func TestDocsRebuildInventory(t *testing.T) {
	original := inventoryTemplates
	inventoryTemplates = func(string) DocSource { return repoDefaultsSource(t) }
	t.Cleanup(func() { inventoryTemplates = original })
	s := &rebuildStore{Store: kephtest.New()}
	root := t.TempDir()
	run := func(written bool, wants int) {
		t.Helper()
		_, out, _, rebuild, err := RunInventory(context.Background(), root, s, inventory.Options{ProjectDir: root})
		if err != nil || out.Written != written || (rebuild != nil) != (wants > 0) {
			t.Fatalf("Inventar: %+v, %+v, %v", out, rebuild, err)
		}
		s.expect(t, wants)
	}
	run(true, 1)
	run(false, 0)
	s.Put("docs/generated/versions/README.md", "alte Vorlage")
	run(false, 1)
}

func TestDocsRebuildManualEdits(t *testing.T) {
	ctx := context.Background()
	s := &rebuildStore{Store: kephtest.New()}
	docs, err := NewUserDocs(DocKinds, s, "kamran")
	if err != nil {
		t.Fatal(err)
	}
	const ref = "keph:/docs/manual/a.md"
	s.Put("docs/manual/a.md", "alt")
	opts := DocEditOptions{}
	check := func(want bool, r DocEdited, err error) {
		t.Helper()
		if err != nil || r.Changed != want || (r.Rebuild != nil) != want {
			t.Fatalf("Handdoku: %+v, %v", r, err)
		}
		if want {
			s.expect(t, 1)
		} else {
			s.expect(t, 0)
		}
	}
	r, err := docs.Append(ctx, ref, "Anhang", opts)
	check(true, r, err)
	r, err = docs.Replace(ctx, ref, "alt", "neu", opts)
	check(true, r, err)
	r, err = docs.Replace(ctx, ref, "neu", "neu", opts)
	check(false, r, err)
	if _, err = docs.Replace(ctx, ref, "fehlt", "neu", opts); err == nil {
		t.Fatal("Änderung ohne Treffer nicht abgelehnt")
	}
	s.expect(t, 0)
	s.Put("user/kamran/tasks/001-test.md", "Task")
	if r, err = docs.Append(ctx, "keph:/user/kamran/tasks/001-test.md", "Anhang", opts); err != nil || !r.Changed || r.Rebuild != nil {
		t.Fatalf("Task: %+v, %v", r, err)
	}
	s.expect(t, 0)
}
