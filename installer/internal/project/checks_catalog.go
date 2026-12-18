package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	CheckShell = "shell"
	CheckAI    = "ki"
)

type CheckDefinition struct {
	Path  string   `json:"path"`
	Name  string   `json:"name"`
	Grade string   `json:"grade"`
	Kind  string   `json:"kind"`
	Title string   `json:"title,omitempty"`
	Level string   `json:"stufe,omitempty"`
	MCP   []string `json:"mcp,omitempty"`
	Text  string   `json:"text,omitempty"`

	shellInfo fs.FileInfo // Only for the in-process launch; never loaded from a run.
}

type CheckProblem struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type CheckCatalog struct {
	Checks   []CheckDefinition `json:"checks"`
	Problems []CheckProblem    `json:"problems"`
}

// ListChecks liefert Definitionen und alle Probleme innerhalb der Auswahl.
// Die leere Auswahl meint alle Grade. Sie führt keine Prüfung aus.
func ListChecks(projectDir, grade string) (CheckCatalog, error) {
	catalog := CheckCatalog{Checks: []CheckDefinition{}, Problems: []CheckProblem{}}
	last := len(checkGrades) - 1
	if grade != "" {
		last = checkGradeIndex(grade)
		if last < 0 {
			return catalog, fmt.Errorf("unbekannter Grad %q", grade)
		}
	}
	root, err := os.OpenRoot(projectDir)
	if err != nil {
		return catalog, err
	}
	defer root.Close()
	base := filepath.Join(ProjectDirName, "checks")
	problem := func(path string, err error) {
		catalog.Problems = append(catalog.Problems, CheckProblem{filepath.ToSlash(path), err.Error()})
	}
	for _, dir := range []string{ProjectDirName, base} {
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return catalog, nil
		}
		if err != nil {
			problem(dir, err)
			return catalog, nil
		}
		if !info.IsDir() {
			problem(dir, errors.New("kein echtes Verzeichnis"))
			return catalog, nil
		}
	}
	for _, g := range checkGrades[:last+1] {
		dir := filepath.Join(base, g)
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			problem(dir, err)
			continue
		}
		if !info.IsDir() {
			problem(dir, errors.New("kein echtes Verzeichnis"))
			continue
		}
		entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(dir))
		if err != nil {
			problem(dir, err)
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			path := filepath.Join(dir, name)
			info, err := entry.Info()
			if err != nil {
				problem(path, err)
				continue
			}
			if !info.Mode().IsRegular() {
				problem(path, errors.New("keine reguläre Datei"))
				continue
			}
			check := CheckDefinition{Path: filepath.ToSlash(path), Name: name, Grade: g}
			switch {
			case filepath.Ext(name) == ".md":
				check.Kind = CheckAI
				data, err := root.ReadFile(path)
				if err == nil {
					err = parseAICheck(string(data), &check)
				}
				if err != nil {
					problem(path, err)
					continue
				}
			case info.Mode().Perm()&0111 != 0:
				check.Kind = CheckShell
				check.shellInfo = info
			default:
				problem(path, errors.New("weder ausführbar noch .md"))
				continue
			}
			catalog.Checks = append(catalog.Checks, check)
		}
	}
	return catalog, nil
}

func parseAICheck(content string, check *CheckDefinition) error {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	first, rest, _ := strings.Cut(content, "\n")
	if first != "---" {
		return errors.New("Frontmatter fehlt")
	}
	end := -1
	offset := 0
	for _, line := range strings.Split(rest, "\n") {
		if line == "---" {
			end = offset
			break
		}
		offset += len(line) + 1
	}
	if end < 0 {
		return errors.New("Frontmatter ist nicht abgeschlossen")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(rest[:end]), &doc); err != nil {
		return fmt.Errorf("Frontmatter: %w", err)
	}
	if len(doc.Content) != 1 {
		return errors.New("Frontmatter ist leer")
	}
	var problems []string
	problem := func(_ *yaml.Node, msg string) { problems = append(problems, msg) }
	check.Level = "klein"
	checkMapping(doc.Content[0], problem, func(k, v *yaml.Node) {
		switch k.Value {
		case "title":
			if v.Kind == yaml.ScalarNode && v.Tag == "!!str" {
				check.Title = strings.TrimSpace(v.Value)
			}
		case "stufe":
			if v.Kind != yaml.ScalarNode || v.Tag != "!!str" || (v.Value != "klein" && v.Value != "standard" && v.Value != "stark") {
				problem(v, "ungültige stufe")
			} else {
				check.Level = v.Value
			}
		case "mcp":
			if v.Kind != yaml.SequenceNode {
				problem(v, "mcp erwartet eine Liste")
				return
			}
			for _, item := range v.Content {
				if item.Kind != yaml.ScalarNode || item.Tag != "!!str" || strings.TrimSpace(item.Value) != item.Value || item.Value == "" {
					problem(item, "mcp erwartet nichtleere Servernamen")
					continue
				}
				check.MCP = append(check.MCP, item.Value)
			}
		default:
			problem(k, "unbekannter Schlüssel "+k.Value)
		}
	})
	if check.Title == "" {
		problems = append(problems, "title fehlt oder ist kein Text")
	}
	check.Text = strings.TrimSpace(rest[end+3:])
	if check.Text == "" {
		problems = append(problems, "Prüfanweisung fehlt")
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
