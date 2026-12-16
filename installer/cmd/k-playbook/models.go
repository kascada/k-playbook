package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/kascada/k-playbook/installer/internal/modelconfig"
)

func runModels(out io.Writer, args []string) error {
	const usage = "k-playbook models show [--json]"
	switch {
	case slices.Equal(args, []string{"--help"}), slices.Equal(args, []string{"show", "--help"}):
		_, err := fmt.Fprintln(out, usage+" — "+modelconfig.Contract)
		return err
	case slices.Equal(args, []string{"show", "--json"}):
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(modelconfig.Load().Report())
	case !slices.Equal(args, []string{"show"}):
		return exitError{code: 2, err: fmt.Errorf("erwartet: %s", usage)}
	}
	return writeModelsText(out, modelconfig.Load().Report())
}

func writeModelsText(out io.Writer, report modelconfig.Report) error {
	state := "vorhanden"
	if !report.Present {
		state = "nicht vorhanden"
	}
	if report.File == "" && len(report.Problems) > 0 {
		if _, err := fmt.Fprintln(out, "Kein gültiger Pfad für die Modellzuordnung."); err != nil {
			return err
		}
	} else if _, err := fmt.Fprintf(out, "%s: %s\n", report.File, state); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(report.Assistants)) {
		tiers := report.Assistants[name]
		for _, tier := range []string{"klein", "standard", "stark"} {
			a := tiers[tier]
			text := a.Model
			if a.Reason != "" {
				text = fmt.Sprintf("erbt (%s)", a.Reason)
			}
			if _, err := fmt.Fprintf(out, "%s %s: %s\n", name, a.Agent, text); err != nil {
				return err
			}
		}
	}
	for _, group := range []struct {
		label string
		list  []modelconfig.Diagnostic
	}{{"Warnung", report.Warnings}, {"Fehler", report.Problems}} {
		for _, d := range group.list {
			path := d.Path
			if d.Line > 0 {
				path = fmt.Sprintf("%s (Zeile %d)", path, d.Line)
			}
			if _, err := fmt.Fprintf(out, "%s: %s: %s\n", group.label, path, d.Message); err != nil {
				return err
			}
		}
	}
	return nil
}
