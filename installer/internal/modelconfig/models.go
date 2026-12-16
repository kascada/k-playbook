// Package modelconfig liest die persönliche Modellzuordnung, ohne zu schreiben.
// Der Vertrag steht in defaults/docs/handbook/models.md.
package modelconfig

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/kascada/k-playbook/installer/internal/yamllite"
)

const EnvConfig = "K_PLAYBOOK_MODELS_CONFIG"
const Contract = "k-playbook:/docs/handbook/models.md"

const maxConfigBytes = 64 * 1024 // Dateigrößenlimit laut Vertrag.

var assistantNames = [...]string{"claude-code", "opencode", "cursor"}
var tierNames = [...]string{"klein", "standard", "stark"}

// AbsoluteOverrideMessage enthält keine Eingabedaten und darf im Health-Bericht stehen.
const AbsoluteOverrideMessage = EnvConfig + " muss einen absoluten Pfad angeben."

var errRelativeOverride = errors.New(AbsoluteOverrideMessage)

func Path() (string, error) {
	if v := os.Getenv(EnvConfig); v != "" {
		if !filepath.IsAbs(v) {
			return "", errRelativeOverride
		}
		return v, nil
	}
	if v := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(v) {
		return filepath.Join(v, "k-playbook", "models.yaml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("Heimatverzeichnis unbekannt: %w", err)
	}
	return filepath.Join(home, ".config", "k-playbook", "models.yaml"), nil
}

type Reason string

const (
	FileInvalid       Reason = "datei-fehlerhaft"
	FileMissing       Reason = "datei-fehlt"
	Disabled          Reason = "aus"
	AssistantDisabled Reason = "assistent-aus"
	AssistantMissing  Reason = "assistent-fehlt"
	TierMissing       Reason = "stufe-fehlt"
)

type Diagnostic struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

type Result struct {
	File     string       `json:"file"`
	Present  bool         `json:"present"`
	Warnings []Diagnostic `json:"warnings"`
	Problems []Diagnostic `json:"problems"`
	config   *configuration
}

type configuration struct {
	enabled    bool
	assistants map[string]assistant
}

type assistant struct {
	enabled bool
	tiers   map[string]string
}

type Assignment struct {
	Agent  string `json:"agent"`
	Model  string `json:"model,omitempty"`
	Reason Reason `json:"reason,omitempty"`
}

func (r Result) Resolve(name, tier string) Assignment {
	a := Assignment{Agent: "k-" + tier}
	switch {
	case len(r.Problems) > 0:
		a.Reason = FileInvalid
	case !r.Present:
		a.Reason = FileMissing
	case !r.config.enabled:
		a.Reason = Disabled
	default:
		assistant, ok := r.config.assistants[name]
		switch {
		case !ok:
			a.Reason = AssistantMissing
		case !assistant.enabled:
			a.Reason = AssistantDisabled
		default:
			a.Model = assistant.tiers[tier]
			if a.Model == "" {
				a.Reason = TierMissing
			}
		}
	}
	return a
}

type Report struct {
	Result
	Assistants map[string]map[string]Assignment `json:"assistants"`
}

func (r Result) Report() Report {
	report := Report{Result: r, Assistants: make(map[string]map[string]Assignment)}
	for _, name := range assistantNames {
		tiers := make(map[string]Assignment)
		for _, tier := range tierNames {
			tiers[tier] = r.Resolve(name, tier)
		}
		report.Assistants[name] = tiers
	}
	return report
}

func Load() Result {
	r := Result{Warnings: []Diagnostic{}, Problems: []Diagnostic{}}
	path, err := Path()
	if err != nil {
		field := "file"
		if errors.Is(err, errRelativeOverride) {
			field = EnvConfig
		}
		r.problem(field, 0, err.Error())
		return r
	}
	r.File = path
	// Nicht auf einen FIFO-Partner warten und kein Terminal übernehmen. Der
	// Dateityp muss am geöffneten Handle geprüft werden, nicht am Pfad.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		// Lstat unterscheidet einen kaputten Link von einer fehlenden Datei.
		if errors.Is(err, fs.ErrNotExist) {
			if _, linkErr := os.Lstat(path); errors.Is(linkErr, fs.ErrNotExist) {
				return r
			}
		}
		r.Present = true
		r.problem("file", 0, fmt.Sprintf("Datei nicht lesbar: %v", err))
		return r
	}
	defer file.Close()
	r.Present = true
	info, err := file.Stat()
	if err != nil {
		r.problem("file", 0, fmt.Sprintf("Dateityp nicht prüfbar: %v", err))
		return r
	}
	if !info.Mode().IsRegular() {
		r.problem("file", 0, "Keine reguläre Datei.")
		return r
	}
	// Ein zusätzliches Byte unterscheidet eine Datei am Limit von einer zu großen Datei.
	raw, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil {
		r.problem("file", 0, fmt.Sprintf("Datei nicht lesbar: %v", err))
		return r
	}
	if len(raw) > maxConfigBytes {
		r.problem("file", 0, fmt.Sprintf("Datei zu groß: maximal %d Byte erlaubt.", maxConfigBytes))
		return r
	}
	root, err := yamllite.ParseStrict(raw)
	if err != nil {
		r.problem("file", 0, err.Error())
		return r
	}
	r.config = r.decode(root)
	if len(r.Problems) > 0 {
		r.config = nil
	}
	return r
}

func (r *Result) problem(path string, line int, message string) {
	r.Problems = append(r.Problems, Diagnostic{path, line, message})
}

func (r *Result) warn(path string, n *yamllite.Node, message string) {
	r.Warnings = append(r.Warnings, Diagnostic{path, n.Line, message})
}

func (r *Result) mapping(path string, n *yamllite.Node) bool {
	if n.Kind != yamllite.Mapping {
		r.problem(path, n.Line, "Eine Abbildung wird erwartet.")
		return false
	}
	for _, d := range n.Duplicates {
		r.problem(path+"."+d.Key, d.Line, "Doppelter Schlüssel.")
	}
	return true
}

func (r *Result) enabled(path string, n *yamllite.Node) bool {
	if n.Kind == yamllite.Scalar && !n.Quoted {
		switch n.Value {
		case "true":
			return true
		case "false":
			return false
		}
	}
	r.problem(path, n.Line, "Wahrheitswert true oder false erwartet.")
	return false
}

func (r *Result) decode(n *yamllite.Node) *configuration {
	cfg := &configuration{enabled: true, assistants: make(map[string]assistant)}
	if !r.mapping("file", n) {
		return cfg
	}
	for _, key := range n.Keys {
		value := n.Get(key)
		switch key {
		case "enabled":
			cfg.enabled = r.enabled(key, value)
		case "assistants":
			if !r.mapping(key, value) {
				continue
			}
			for _, name := range value.Keys {
				sub := value.Get(name)
				path := key + "." + name
				if !slices.Contains(assistantNames[:], name) {
					r.warn(path, sub, "Unbekannter Assistent.")
					continue
				}
				cfg.assistants[name] = r.assistant(path, sub)
			}
		default:
			r.warn(key, value, "Unbekannter Schlüssel.")
		}
	}
	return cfg
}

func (r *Result) assistant(path string, n *yamllite.Node) assistant {
	a := assistant{enabled: true, tiers: make(map[string]string)}
	if !r.mapping(path, n) {
		return a
	}
	for _, key := range n.Keys {
		value := n.Get(key)
		sub := path + "." + key
		switch key {
		case "enabled":
			a.enabled = r.enabled(sub, value)
		case "tiers":
			if !r.mapping(sub, value) {
				continue
			}
			for _, tier := range value.Keys {
				model := value.Get(tier)
				tierPath := sub + "." + tier
				switch {
				case !slices.Contains(tierNames[:], tier):
					r.warn(tierPath, model, "Unbekannte Stufe.")
				case model.Kind != yamllite.Scalar:
					r.problem(tierPath, model.Line, "Ein skalarer Modellwert wird erwartet.")
				case model.Value == "":
					r.warn(tierPath, model, "Leerer Modellwert; die Stufe gilt als fehlend.")
				default:
					a.tiers[tier] = model.Value
				}
			}
		default:
			r.warn(sub, value, "Unbekannter Schlüssel.")
		}
	}
	return a
}
