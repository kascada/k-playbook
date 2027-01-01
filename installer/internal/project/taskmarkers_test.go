package project

import (
	"regexp"
	"strings"
	"testing"
)

func TestTaskMarkerBilingualProgress(t *testing.T) {
	build := "## Zu bauen\n\n### Etappe 1 — Eins\n\nErste.\n\n### Etappe 2 — Zwei\n\nZweite.\n\n"
	for _, tc := range []struct{ name, markers, want string }{
		{"old", "<!-- k-task-run: etappe 1 erledigt 2026-01-01 --> fertig", "1"},
		{"new", "<!-- k-task-run: stage 2 done 2026-01-01 --> fertig", "2"},
		{"mixed_old_reset", "<!-- k-task-run: stage 1 done 2026-01-01 -->\n<!-- k-task-run: fortschritt zurückgesetzt 2026-01-01 -->\n<!-- k-task-run: stage 2 done 2026-01-01 -->", "2"},
		{"mixed_new_reset", "<!-- k-task-run: etappe 1 erledigt 2026-01-01 -->\n<!-- k-task-run: progress reset 2026-01-01 -->\n<!-- k-task-run: etappe 2 erledigt 2026-01-01 -->", "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := splitCompletedStages(build + "## Verlauf\n\n" + tc.markers)
			for _, n := range []string{"1", "2"} {
				if strings.Contains(got, "### Etappe "+n) != (tc.want == n) {
					t.Fatalf("unexpected retained stages: %q", got)
				}
			}
		})
	}
}

func TestTaskMarkerBilingualBoundaries(t *testing.T) {
	pattern := strings.ReplaceAll(taskRunAbschlussSuchmuster(t, "Suchmuster für Grenzen"), "<TASK_FILE>", `001-task\.md`)
	re := regexp.MustCompile(pattern)
	for _, word := range []string{"executed", "ausgeführt", "aborted", "abgebrochen", "reopened", "wieder geöffnet"} {
		suffix := ""
		if word == "reopened" || word == "wieder geöffnet" {
			suffix = " 2026-12-31"
		}
		line := "<!-- k-task-run: " + word + " 001-task.md" + suffix + " -->"
		if !re.MatchString(line) {
			t.Errorf("missing boundary: %s", line)
		}
		for _, bad := range []string{" " + line, strings.ReplaceAll(line, "001-task.md", "002-other.md"), line + " trailing"} {
			if re.MatchString(bad) {
				t.Errorf("invalid boundary: %s", bad)
			}
		}
	}
	candidates := regexp.MustCompile(taskRunAbschlussSuchmuster(t, "Suchmuster für Marker-Kandidaten"))
	for _, word := range []string{"closing-frame", "closing frame", "abschlussrahmen", "abschluss-rahmen"} {
		for _, line := range []string{word, "<!-- : " + word + " 001-task.md {broken -->", "<!-- k-tsak-rn: " + word + " 001-task.md -->"} {
			if !candidates.MatchString(line) {
				t.Errorf("damaged frame not detected: %s", line)
			}
		}
	}
}

func TestTaskMarkerBilingualReservation(t *testing.T) {
	text := readRepoDefault(t, "commands/k-remediation.md")
	_, rest, ok := strings.Cut(text, "`^<!-- k-remediation: ")
	if !ok {
		t.Fatal("reservation reader missing")
	}
	end, _, _ := strings.Cut(rest, "`")
	re := regexp.MustCompile("^<!-- k-remediation: " + end)
	for _, word := range []string{"reserved", "reserviert"} {
		line := "<!-- k-remediation: " + word + " 18d33939-329d-4abe-8c82-bf5540b95c25 -->"
		if !re.MatchString(line) {
			t.Errorf("reservation missed: %s", line)
		}
		if re.MatchString("prefix "+line) || re.MatchString(line+" suffix") {
			t.Errorf("unanchored reservation: %s", line)
		}
	}
}

func TestTaskMarkerMixedReopeningAndClosingFrame(t *testing.T) {
	run := readRepoDefault(t, "commands/k-task-run.md")
	_, rest, ok := strings.Cut(run, "`^<!-- k-task-run: ")
	if !ok {
		t.Fatal("run reader missing")
	}
	pattern, _, _ := strings.Cut(rest, "`")
	re := regexp.MustCompile(strings.ReplaceAll("^<!-- k-task-run: "+pattern, "<TASK_FILE>", `001-task\.md`))
	for _, tc := range []struct {
		history  string
		executed bool
	}{
		{"executed|wieder geöffnet", false},
		{"ausgeführt|reopened", false},
		{"ausgeführt|reopened|executed", true},
		{"executed|wieder geöffnet|ausgeführt", true},
	} {
		executed := false
		for _, word := range strings.Split(tc.history, "|") {
			suffix := ""
			reopened := word == "reopened" || word == "wieder geöffnet"
			if reopened {
				suffix = " 2026-12-31"
			}
			if re.MatchString("<!-- k-task-run: " + word + " 001-task.md" + suffix + " -->") {
				executed = !reopened
			}
		}
		if executed != tc.executed {
			t.Errorf("history %s: executed=%t", tc.history, executed)
		}
	}
	text := readRepoDefault(t, "commands/_task-run/nicht-abgeschlossen.md")
	_, rest, ok = strings.Cut(text, "`^<!-- k-task-run: (?:closing-frame")
	if !ok {
		t.Fatal("frame reader missing")
	}
	pattern, _, _ = strings.Cut(rest, "`")
	frame := regexp.MustCompile(strings.ReplaceAll("^<!-- k-task-run: (?:closing-frame"+pattern, "<TASK_FILE>", `001-task\.md`))
	for _, word := range []string{"closing-frame", "abschlussrahmen"} {
		line := "<!-- k-task-run: " + word + ` 001-task.md {"snapshot":null} -->`
		if !frame.MatchString(line) {
			t.Errorf("frame missed: %s", line)
		}
		for _, bad := range []string{" " + line, line + " suffix", strings.ReplaceAll(line, "001-task.md", "002-other.md")} {
			if frame.MatchString(bad) {
				t.Errorf("invalid frame accepted: %s", bad)
			}
		}
	}
}
