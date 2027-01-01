package project

import (
	"crypto/sha256"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// SplitTaskHeader enthält nur die für einen Verbund relevanten Kopffelder.
type SplitTaskHeader struct {
	HasSubtasks bool     `yaml:"-"`
	Subtasks    []string `yaml:"subtasks"`
	SubtaskOf   string   `yaml:"subtask-of"`
	After       []string `yaml:"after"`
	Paths       []string `yaml:"paths"`
	Rigor       string   `yaml:"rigor"`
}

// ParseSplitTaskHeader liest ausschließlich das Frontmatter, niemals Beispiele im Rumpf.
func ParseSplitTaskHeader(content string) (SplitTaskHeader, error) {
	var header SplitTaskHeader
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return header, fmt.Errorf("Task-Kopf: Frontmatter fehlt")
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			var node yaml.Node
			if err := yaml.Unmarshal([]byte(strings.Join(lines[1:i], "\n")), &node); err != nil {
				return header, fmt.Errorf("Task-Kopf: %w", err)
			}
			if len(node.Content) != 1 || node.Content[0].Kind != yaml.MappingNode {
				return header, fmt.Errorf("Task-Kopf: YAML-Objekt erwartet")
			}
			for j := 0; j < len(node.Content[0].Content); j += 2 {
				key, value := node.Content[0].Content[j], node.Content[0].Content[j+1]
				switch key.Value {
				case "subtasks", "after", "paths":
					if value.Kind != yaml.SequenceNode {
						return header, fmt.Errorf("Task-Kopf: %s muss eine Liste sein", key.Value)
					}
					for _, item := range value.Content {
						if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
							return header, fmt.Errorf("Task-Kopf: %s erwartet Dateinamen oder Pfade als Text", key.Value)
						}
					}
				case "subtask-of", "rigor":
					if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
						return header, fmt.Errorf("Task-Kopf: %s muss Text sein", key.Value)
					}
				}
			}
			if err := node.Decode(&header); err != nil {
				return SplitTaskHeader{}, fmt.Errorf("Task-Kopf: %w", err)
			}
			for j := 0; j < len(node.Content[0].Content); j += 2 {
				if node.Content[0].Content[j].Value == "subtasks" {
					header.HasSubtasks = true
				}
			}
			return header, nil
		}
	}
	return header, fmt.Errorf("Task-Kopf: Frontmatter nicht geschlossen")
}

var splitTaskFilename = regexp.MustCompile(`^[0-9]{3,}-[a-z0-9]+(-[a-z0-9]+)*\.md$`)
var splitSubtaskFilename = regexp.MustCompile(`^[0-9]{3,}-subtask-[a-z0-9]+(-[a-z0-9]+)*\.md$`)

// ValidateSplitGraph erwartet genau die subtasks der Elternliste. Den Abgleich
// mit dieser Liste übernimmt der Aufrufer; parent ist nur ihr Dateiname.
// Pfade sind literale repo-relative Dateien oder Verzeichnisse, keine Globs.
func ValidateSplitGraph(parent string, tasks map[string]SplitTaskHeader) ([][]string, error) {
	if !splitTaskFilename.MatchString(parent) || splitSubtaskFilename.MatchString(parent) {
		return nil, fmt.Errorf("ungültiger parent task: %q", parent)
	}
	if len(tasks) == 0 {
		return [][]string{}, nil
	}
	names := make([]string, 0, len(tasks))
	for name := range tasks {
		names = append(names, name)
	}
	sort.Strings(names)
	paths := map[string][]string{}
	for _, name := range names {
		h := tasks[name]
		if !splitSubtaskFilename.MatchString(name) || name == parent {
			return nil, fmt.Errorf("ungültiger subtask-Dateiname: %q", name)
		}
		if h.SubtaskOf != parent {
			return nil, fmt.Errorf("%s: subtask-of muss %s sein", name, parent)
		}
		if h.HasSubtasks || len(h.Subtasks) != 0 {
			return nil, fmt.Errorf("%s: verschachtelter Verbund", name)
		}
		seen := map[string]bool{}
		for _, before := range h.After {
			if _, ok := tasks[before]; !ok || before == name || seen[before] {
				return nil, fmt.Errorf("%s: ungültiger oder doppelter Vorgänger %q", name, before)
			}
			seen[before] = true
		}
		if len(h.Paths) == 0 {
			return nil, fmt.Errorf("%s: paths fehlt", name)
		}
		for _, p := range h.Paths {
			clean, err := splitSafePath(p)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			paths[name] = append(paths[name], clean)
		}
	}
	var waves [][]string
	done := map[string]bool{}
	ancestors := map[string]map[string]bool{}
	for len(done) < len(tasks) {
		var wave []string
		for _, name := range names {
			if done[name] {
				continue
			}
			ready := true
			for _, before := range tasks[name].After {
				ready = ready && done[before]
			}
			if ready {
				wave = append(wave, name)
			}
		}
		if len(wave) == 0 {
			return nil, fmt.Errorf("%s: Zyklus in after", parent)
		}
		for _, name := range wave {
			ancestors[name] = map[string]bool{}
			for _, before := range tasks[name].After {
				ancestors[name][before] = true
				for ancestor := range ancestors[before] {
					ancestors[name][ancestor] = true
				}
			}
			done[name] = true
		}
		waves = append(waves, wave)
	}
	for i, a := range names {
		for _, b := range names[i+1:] {
			if ancestors[a][b] || ancestors[b][a] {
				continue
			}
			for _, x := range paths[a] {
				for _, y := range paths[b] {
					if x == y || strings.HasPrefix(x, y+"/") || strings.HasPrefix(y, x+"/") {
						return nil, fmt.Errorf("%s und %s: ungeordnete Pfadüberschneidung %s / %s", a, b, x, y)
					}
				}
			}
		}
	}
	return waves, nil
}

func splitSafePath(p string) (string, error) {
	clean := strings.TrimSuffix(p, "/")
	if strings.TrimSpace(p) != p || strings.ContainsFunc(p, unicode.IsControl) {
		return "", fmt.Errorf("unsicherer Pfad %q", p)
	}
	if clean == "" || clean == "." || path.IsAbs(clean) || path.Clean(clean) != clean || strings.ContainsAny(clean, "\\:*?[]{}\x00\r\n") {
		return "", fmt.Errorf("unsicherer Pfad %q: literaler relativer Repo-Pfad erwartet", p)
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".." || strings.HasPrefix(part, "~") {
			return "", fmt.Errorf("unsicherer Pfad %q", p)
		}
	}
	return clean, nil
}

// SplitFrame prüft den YAML-Block des Rahmens und liefert seinen Originaltext
// einschließlich Überschrift sowie dessen SHA-256 (hex). Keine Befehlsausführung.
func SplitFrame(content string) (section string, checksum string, err error) {
	// Die vorhandenen Markdown-Grenzen schließen auch Zitate in Codezäunen aus.
	lines := strings.SplitAfter(content, "\n")
	start, end, offset := -1, len(content), 0
	fence := ""
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			mark := trim[:3]
			if fence == "" {
				fence = mark
			} else if fence == mark {
				fence = ""
			}
		} else if fence == "" {
			// Ein angehängter Lauf beginnt mit einem Markdown-Trenner; er
			// gehört ebenso wenig zum YAML-Rahmen wie seine Überschrift.
			if start >= 0 && end == len(content) && strings.TrimRight(line, "\r\n") == "---" {
				end = offset
			}
			if trim == "## Ausführungskontext" && line[0] == '#' {
				if start >= 0 {
					return "", "", fmt.Errorf("Ausführungskontext mehrfach vorhanden")
				}
				start = offset
			} else if start >= 0 && end == len(content) && (strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ")) {
				end = offset
			}
		}
		offset += len(line)
	}
	if start < 0 {
		return "", "", fmt.Errorf("Abschnitt ## Ausführungskontext fehlt")
	}
	section = strings.TrimRight(content[start:end], "\r\n") + "\n"
	_, body, _ := strings.Cut(section, "\n")
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return "", "", fmt.Errorf("Ausführungskontext: %w", err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return "", "", fmt.Errorf("Ausführungskontext: YAML-Objekt erwartet")
	}
	var fields map[string]yaml.Node
	if err := doc.Decode(&fields); err != nil {
		return "", "", fmt.Errorf("Ausführungskontext: %w", err)
	}
	for _, key := range []string{"Full validation commands", "Subtask commands"} {
		n, ok := fields[key]
		if !ok || n.Kind != yaml.SequenceNode || (key == "Full validation commands" && len(n.Content) == 0) {
			return "", "", fmt.Errorf("%s: Befehlsliste erforderlich (volle Validierung nicht leer)", key)
		}
		for _, command := range n.Content {
			if command.Kind != yaml.ScalarNode || command.Tag != "!!str" || strings.TrimSpace(command.Value) == "" {
				return "", "", fmt.Errorf("%s: nichtleere Befehlszeichenkette erwartet", key)
			}
			if err := splitCheckCommand(command.Value); err != nil {
				return "", "", fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	for _, key := range []string{"Budget", "Dirty worktree policy"} {
		n, ok := fields[key]
		valid := ok && n.Kind == yaml.ScalarNode && n.Tag == "!!str" && strings.TrimSpace(n.Value) != ""
		if key == "Budget" && n.Tag == "!!int" {
			var budget int
			valid = n.Decode(&budget) == nil && budget >= 0
		}
		if !valid {
			return "", "", fmt.Errorf("%s: nichtleerer Text erforderlich (Budget auch nichtnegative Ganzzahl)", key)
		}
	}
	return section, fmt.Sprintf("%x", sha256.Sum256([]byte(section))), nil
}

// Bewusst kleine Shell-Grammatik: einfache Befehle und Ketten. Dynamische
// Auswertung und Wrapper werden abgewiesen, statt Shell-Sicherheit vorzutäuschen.
func splitCheckCommand(command string) error {
	// Hintergrundprozesse würden die Ruhe der Welle nach Rückkehr vortäuschen.
	if strings.Contains(strings.ReplaceAll(command, "&&", ""), "&") {
		return fmt.Errorf("Hintergrundprozesse nicht prüfbar")
	}
	var words []string
	var word strings.Builder
	quote := rune(0)
	flush := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	check := func() error {
		flush()
		if len(words) == 0 {
			return nil
		}
		first := path.Base(words[0])
		switch first {
		case "env", "command", "exec", "sudo", "xargs", "sh", "bash", "dash", "zsh", "eval", "source", ".":
			return fmt.Errorf("Befehlswrapper %q nicht prüfbar", first)
		}
		if strings.Contains(words[0], "=") {
			return fmt.Errorf("Shell-Zuweisung nicht prüfbar")
		}
		words[0] = first
		if first == "git" {
			args := words[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "-") {
				if args[0] != "-C" || len(args) < 3 {
					return fmt.Errorf("Git-Option %q nicht prüfbar", args[0])
				}
				args = args[2:]
			}
			words = append([]string{"git"}, args...)
		}
		line := strings.Join(words, " ")
		for _, rule := range gitHubPermissionRules(GitHubPermissionsClaude) {
			if rule.Effect == permDeny && (wildcardMatch(rule.Pattern, line) || wildcardMatch(rule.Pattern, line+" ")) {
				return fmt.Errorf("gesperrter Befehl %q (Muster %s)", line, rule.Pattern)
			}
		}
		words = nil
		return nil
	}
	escaped := false
	for _, r := range command {
		if r == '$' || r == '`' || r == '\x00' {
			return fmt.Errorf("dynamische Shell-Auswertung nicht erlaubt")
		}
		if escaped {
			if r != '\n' {
				word.WriteRune(r)
			}
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote = r
		case strings.ContainsRune(";&|\n", r):
			if err := check(); err != nil {
				return err
			}
		case strings.ContainsRune("()<>{}#*?[", r):
			return fmt.Errorf("Shell-Syntax %q nicht prüfbar", r)
		case unicode.IsSpace(r):
			flush()
		default:
			word.WriteRune(r)
		}
	}
	if quote != 0 || escaped {
		return fmt.Errorf("nicht geschlossene Shell-Zeichenkette")
	}
	return check()
}
