package modelconfig

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Beispiele und Erwartungen aus defaults/docs/handbook/models.md.
func TestLoad(t *testing.T) {
	const prefix = "assistants:\n  claude-code:\n    tiers:\n"
	for _, tt := range []struct {
		name, body string
		want       Assignment
		warnings   int
	}{
		{"full", prefix + "      klein: haiku\n      standard: sonnet\n      stark: opus\n  opencode: {tiers: {klein: litellm/klein}}\n", Assignment{Model: "haiku"}, 0},
		{"file disabled", "enabled: false\n" + prefix + "      klein: haiku\n", Assignment{Reason: Disabled}, 0},
		{"file disabled with UTF-8 BOM", "\uFEFFenabled: false\n" + prefix + "      klein: haiku\n", Assignment{Reason: Disabled}, 0},
		{"assistant disabled", "assistants: {claude-code: {enabled: false, tiers: {klein: haiku}}}", Assignment{Reason: AssistantDisabled}, 0},
		{"assistant missing", "# comment\n---\n{}\n...\n", Assignment{Reason: AssistantMissing}, 0},
		{"comment-only stream", "# comment\n", Assignment{Reason: AssistantMissing}, 0},
		{"explicit empty document", "---\n...\n", Assignment{Reason: AssistantMissing}, 0},
		{"inline start spelling as model", "---\n" + prefix + "      klein: --- # comment\n...\n", Assignment{Model: "---"}, 0},
		{"inline end spelling as model", prefix + "      klein: ...\n", Assignment{Model: "..."}, 0},
		{"indented end spelling as model", prefix + "      klein:\n        ...\n      standard: sonnet\n...\n", Assignment{Model: "..."}, 0},
		{"marker keys and marker values with root switch", "---\nenabled: false\n---: ...\n...:\n  ---\n" + prefix + "      klein: ...\n...\n", Assignment{Reason: Disabled}, 2},
		{"tier missing", "{assistants: {claude-code: {tiers: {}}}}", Assignment{Reason: TierMissing}, 0},
		{"indented model scalar", prefix + "      klein:\n        'local: haiku # alias' # comment\n      standard: sonnet\n", Assignment{Model: "local: haiku # alias"}, 0},
		{"indented empty flow mapping", "assistants:\n  {} # comment\nenabled: true\n", Assignment{Reason: AssistantMissing}, 0},
		{"indented populated flow mapping", "assistants:\n  {claude-code: {tiers: {klein: haiku}}}\nenabled: true\n", Assignment{Model: "haiku"}, 0},
		{"omitted", prefix + "      klein: # comment\n", Assignment{Reason: TierMissing}, 1},
		{"empty quoted", prefix + "      klein: ''\n", Assignment{Reason: TierMissing}, 1},
		{"plain", prefix + "      klein: provider/group/id#suffix # comment\n", Assignment{Model: "provider/group/id#suffix"}, 0},
		{"plain block brackets", prefix + "      klein: provider/id[preview]{beta},rc # comment\n", Assignment{Model: "provider/id[preview]{beta},rc"}, 0},
		{"quoted flow brackets", "assistants: {claude-code: {tiers: {klein: 'provider/id[preview]{beta},rc'}}}", Assignment{Model: "provider/id[preview]{beta},rc"}, 0},
		{"plain apostrophe", prefix + "      klein: provider/team's-model # comment\n", Assignment{Model: "provider/team's-model"}, 0},
		{"flow plain apostrophe", "assistants: {claude-code: {tiers: {klein: provider/team's-model}}} # comment\n", Assignment{Model: "provider/team's-model"}, 0},
		{"flow quoted hash", "assistants: {claude-code: {tiers: {'klein':\"model # id\"}}} # comment\n", Assignment{Model: "model # id"}, 0},
		{"single quoted", prefix + "      'klein': ' *name''# ' # comment\n", Assignment{Model: " *name'# "}, 0},
		{"double quoted", prefix + "      klein: \"some\\tmodel # id\"\n", Assignment{Model: "some\tmodel # id"}, 0},
		{"quoted BOM is literal", prefix + "      klein: 'model\uFEFFid'\n", Assignment{Model: "model\uFEFFid"}, 0},
		{"unknown", "extra: [one, {x: 1}]\nassistants:\n  other: {x: 1, x: 2}\n  claude-code:\n    unused: []\n    tiers: {klein: haiku, future: []}\n  cursor: {}\n", Assignment{Model: "haiku"}, 4},
		{"marker keys in block mapping", "---: note\n...: note\n" + prefix + "      klein: haiku\n", Assignment{Model: "haiku"}, 2},
		{"marker keys in flow mapping", "{---: note, ...: note, assistants: {claude-code: {tiers: {klein: haiku}}}}", Assignment{Model: "haiku"}, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "models.yaml")
			t.Setenv(EnvConfig, f)
			if err := os.WriteFile(f, []byte(tt.body), 0600); err != nil {
				t.Fatal(err)
			}
			r := Load()
			tt.want.Agent = "k-klein"
			if got := r.Resolve("claude-code", "klein"); !r.Present || got != tt.want || len(r.Warnings) != tt.warnings || len(r.Problems) > 0 {
				t.Fatalf("got %+v, report %+v", got, r)
			}
		})
	}
}

func TestUnknownKeyWithCompactNestedBlockSequence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "models.yaml")
	t.Setenv(EnvConfig, path)
	const body = "extra:\n  - - first\n    - second\nassistants: {claude-code: {tiers: {klein: haiku}}}\n"
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	r := Load()
	want := Diagnostic{Path: "extra", Line: 2, Message: "Unbekannter Schlüssel."}
	if len(r.Problems) != 0 || len(r.Warnings) != 1 || r.Warnings[0] != want {
		t.Fatalf("erwartet nur die Warnung für extra, Bericht: %+v", r)
	}
	if got := r.Resolve("claude-code", "klein"); got.Model != "haiku" || got.Reason != "" {
		t.Fatalf("gültige Modellzuordnung nicht gelesen: %+v", got)
	}
}

func TestUnknownKeyEndingInColon(t *testing.T) {
	const assignment = "assistants: {claude-code: {tiers: {klein: haiku}}}"
	for name, body := range map[string]string{
		"block": "extra:: note\n" + assignment + "\n",
		"flow":  "{extra:: note, " + assignment + "}\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "models.yaml")
			t.Setenv(EnvConfig, path)
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			r := Load()
			want := Diagnostic{Path: "extra:", Line: 1, Message: "Unbekannter Schlüssel."}
			if len(r.Problems) != 0 || len(r.Warnings) != 1 || r.Warnings[0] != want {
				t.Fatalf("erwartet nur die Warnung für extra:, Bericht: %+v", r)
			}
			if got := r.Resolve("claude-code", "klein"); got.Model != "haiku" || got.Reason != "" {
				t.Fatalf("gültige Modellzuordnung nicht gelesen: %+v", got)
			}
		})
	}
}

func TestQuotedEmptyUnknownKey(t *testing.T) {
	const assignment = "assistants: {claude-code: {tiers: {klein: haiku}}}"
	for name, body := range map[string]string{
		"block single-quoted": `''` + ": note\n" + assignment,
		"block double-quoted": `""` + ": note\n" + assignment,
		"flow single-quoted":  `{'': note, ` + assignment + `}`,
		"flow double-quoted":  `{"":"note", ` + assignment + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "models.yaml")
			t.Setenv(EnvConfig, path)
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			r := Load()
			want := Diagnostic{Path: "", Line: 1, Message: "Unbekannter Schlüssel."}
			if len(r.Problems) != 0 || len(r.Warnings) != 1 || r.Warnings[0] != want {
				t.Fatalf("erwartet nur die Warnung für den leeren Schlüssel, Bericht: %+v", r)
			}
			if got := r.Resolve("claude-code", "klein"); got.Model != "haiku" || got.Reason != "" {
				t.Fatalf("gültige Modellzuordnung nicht gelesen: %+v", got)
			}
		})
	}
}

func TestInvalidFileIsAtomic(t *testing.T) {
	const goodAssignment = "assistants: {claude-code: {tiers: {klein: haiku}}}\n"
	cases := map[string]string{
		"missing first list item":           goodAssignment + "extra: [, one]\n",
		"missing middle list item":          goodAssignment + "extra: [one, , two]\n",
		"extra trailing separator":          goodAssignment + "extra: [one,,]\n",
		"comment hides flow list end":       goodAssignment + "extra: [#note]\n",
		"second document with inline root":  goodAssignment + "--- enabled: false\n",
		"end without a document":            "# comment\n...\n",
		"missing block key":                 ": note\n" + goodAssignment,
		"missing flow key":                  "{: note, " + strings.TrimSpace(goodAssignment) + "}",
		"duplicate empty block key":         "'': first\n\"\": second\n" + goodAssignment,
		"duplicate empty flow key":          "{'': first, \"\": second, " + strings.TrimSpace(goodAssignment) + "}",
		"disabled with trailing document":   "enabled: false\n" + goodAssignment + "...\n---\n",
		"disabled with multiline marker":    "enabled: false\n" + goodAssignment + "extra: note\n  ...\n",
		"leading comma in model":            "assistants:\n  claude-code:\n    tiers:\n      klein: haiku\n      standard: ,sonnet\n",
		"unquoted brackets in flow model":   "assistants: {claude-code: {tiers: {klein: haiku, standard: provider/id[preview]}}}",
		"invalid UTF-8 in comment":          goodAssignment + "# \xff\n",
		"invalid YAML character in comment": goodAssignment + "...\n# \x1b\n",
		"BOM in unquoted key":               goodAssignment + "te\uFEFFst: value\n",
		"multiline model scalar":            "assistants:\n  claude-code:\n    tiers:\n      klein:\n        haiku\n        continued\n",
		"top sequence":                      "- item\n", "top scalar": "haiku\n", "assistants scalar": "assistants: nope\n", "assistant sequence": "assistants: {claude-code: []}\n", "tiers scalar": "assistants: {claude-code: {tiers: nope}}\n", "model list": "assistants: {claude-code: {tiers: {klein: haiku, stark: []}}}\n",
		"root switch": "enabled: \"ja\"", "assistant switch": "enabled: false\nassistants: {claude-code: {enabled: \"ja\"}}", "quoted boolean": "enabled: 'true'", "bad yaml": "assistants: {claude-code: {}\n", "mixed block": "enabled: true\n- x\n", "bad quote": "assistants: {claude-code: {tiers: {klein: 'not closed}}}", "bad plain": "assistants:\n  claude-code:\n    tiers:\n      klein: haiku: nested\n",
		"duplicate root": "enabled: true\nenabled: false", "duplicate assistants": "assistants: {claude-code: {}, claude-code: {}}", "duplicate assistant": "assistants: {claude-code: {enabled: true, enabled: false}}", "duplicate tiers": "assistants: {claude-code: {tiers: {klein: haiku, 'klein': opus}}}",
		"alias": "assistants: {claude-code: {tiers: {klein: *name}}}", "merge": "assistants: {claude-code: {<<: {enabled: true}}}", "anchor": "assistants: &anchor {}", "tag": "assistants: !tag {}", "block scalar": "unused: |\n  foo\n", "second document": "enabled: true\n---\nenabled: false", "content after end": "enabled: true\n...\nenabled: false",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "models.yaml")
			t.Setenv(EnvConfig, f)
			if err := os.WriteFile(f, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			r := Load()
			if !r.Present || len(r.Problems) == 0 || r.config != nil {
				t.Fatalf("invalid file passed: %+v", r)
			}
			for _, tiers := range r.Report().Assistants {
				for _, a := range tiers {
					if a.Reason != FileInvalid || a.Model != "" {
						t.Fatalf("invalid file resolved as %+v", a)
					}
				}
			}
		})
	}
}

func TestLoadFileSizeLimit(t *testing.T) {
	const assignment = "assistants: {claude-code: {tiers: {klein: haiku}}}\n#"
	const limit = 65_536 // Dokumentiertes Limit in Bytes.
	for _, tc := range []struct {
		name string
		size int
	}{
		{"at limit", limit},
		{"one byte over", limit + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "models.yaml")
			t.Setenv(EnvConfig, path)
			body := assignment + strings.Repeat(" ", tc.size-len(assignment))
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			r := Load()
			if !r.Present || r.File != path || len(r.Warnings) != 0 {
				t.Fatalf("unerwarteter Bericht: %+v", r)
			}
			if tc.size == limit {
				if got := r.Resolve("claude-code", "klein"); len(r.Problems) != 0 || got.Model != "haiku" || got.Reason != "" {
					t.Fatalf("Datei am Limit nicht gelesen: %+v, %+v", got, r)
				}
				return
			}
			if len(r.Problems) != 1 || r.Problems[0].Path != "file" || !strings.Contains(r.Problems[0].Message, "maximal 65536 Byte") {
				t.Fatalf("fehlende Größendiagnose: %+v", r)
			}
			for _, tiers := range r.Report().Assistants {
				for _, a := range tiers {
					if a.Reason != FileInvalid || a.Model != "" {
						t.Fatalf("zu große Datei ergab eine Zuordnung: %+v", a)
					}
				}
			}
		})
	}
}

func TestLoadNonRegularFile(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "models.yaml")
	if err := os.Symlink(fifo, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{fifo, link} {
		t.Setenv(EnvConfig, path)
		result := make(chan Result, 1)
		go func() { result <- Load() }()
		select {
		case r := <-result:
			if !r.Present || len(r.Problems) != 1 || r.Problems[0].Message != "Keine reguläre Datei." || r.Resolve("claude-code", "klein").Reason != FileInvalid {
				t.Fatalf("FIFO nicht abgelehnt: %+v", r)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Leser wartet auf einen FIFO-Partner")
		}
	}
	regular := filepath.Join(dir, "regular.yaml")
	if err := os.WriteFile(regular, []byte("assistants: {claude-code: {tiers: {klein: haiku}}}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(regular, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvConfig, link)
	if r := Load(); !r.Present || r.Resolve("claude-code", "klein").Model != "haiku" {
		t.Fatalf("Link auf reguläre Datei nicht gelesen: %+v", r)
	}
}

func TestPathAndFileStates(t *testing.T) {
	d := t.TempDir()
	t.Setenv("HOME", d)
	t.Setenv("XDG_CONFIG_HOME", "relative")
	t.Setenv(EnvConfig, "")
	check := func(want string) {
		t.Helper()
		if got, err := Path(); err != nil || got != want {
			t.Fatalf("Path = %q, %v; want %q", got, err, want)
		}
	}
	check(filepath.Join(d, ".config", "k-playbook", "models.yaml"))
	t.Setenv("XDG_CONFIG_HOME", d)
	check(filepath.Join(d, "k-playbook", "models.yaml"))
	if err := os.Unsetenv(EnvConfig); err != nil {
		t.Fatal(err)
	}
	check(filepath.Join(d, "k-playbook", "models.yaml"))
	for _, value := range []string{"relative.yaml", "./models.yaml", "../models.yaml", "~/models.yaml", " "} {
		t.Setenv(EnvConfig, value)
		if path, err := Path(); path != "" || !errors.Is(err, errRelativeOverride) {
			t.Fatalf("Path with %q = %q, %v; want relative override error", value, path, err)
		}
	}
	f := filepath.Join(d, "models.yaml")
	t.Setenv(EnvConfig, f)
	if r := Load(); r.Present || len(r.Problems)+len(r.Warnings) != 0 || r.Resolve("cursor", "stark").Reason != FileMissing {
		t.Fatalf("missing file: %+v", r)
	}
	if err := os.Symlink(filepath.Join(d, "missing"), f); err != nil {
		t.Fatal(err)
	}
	if r := Load(); !r.Present || len(r.Problems) != 1 || r.Resolve("cursor", "stark").Reason != FileInvalid {
		t.Fatalf("dangling link: %+v", r)
	}
	t.Setenv(EnvConfig, d)
	if r := Load(); !r.Present || len(r.Problems) != 1 {
		t.Fatalf("directory: %+v", r)
	}
}
