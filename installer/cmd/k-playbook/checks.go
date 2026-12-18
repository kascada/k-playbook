package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/kascada/k-playbook/installer/internal/project"
)

const checksUsage = `k-playbook checks list [grad]
k-playbook checks run <grad>|due
k-playbook checks report <lauf> <check-pfad> <status> <text>
k-playbook checks finish <lauf>
k-playbook checks show [lauf|grad]
k-playbook checks trust|untrust <absolutes-projektverzeichnis>

Shell-Checks benötigen Linux mit /proc. Das Arbeitsverzeichnis ist die Projektwurzel.
$0 ist bei Skripten der Deskriptorpfad, nicht der Katalogpfad; Hilfsskripte relativ zur Projektwurzel aufrufen.`

func printCheckRunProblems(problems []project.CheckRunProblem) {
	for _, p := range problems {
		fmt.Fprintf(os.Stderr, "Check-Lauf %s ignoriert: %q\n", p.ID, p.Reason)
	}
}

func runChecks(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(os.Stdout, checksUsage)
		return nil
	}
	wrong := func() error {
		return exitError{code: 2, err: fmt.Errorf("unerwarteter Aufruf — Hilfe: k-playbook checks --help")}
	}
	if args[0] == "trust" || args[0] == "untrust" {
		if len(args) != 2 || !filepath.IsAbs(args[1]) {
			return wrong()
		}
		root, err := project.SetChecksTrust(args[1], args[0] == "trust")
		if err != nil {
			return exitError{code: 2, err: err}
		}
		if args[0] == "trust" {
			fmt.Fprintf(os.Stdout, "Checks für %s lokal freigegeben.\n", root)
		} else {
			fmt.Fprintf(os.Stdout, "Lokale Freigabe für %s entfernt.\n", root)
		}
		return nil
	}
	env := project.Detect()
	if !env.Installed {
		return exitError{code: 2, err: fmt.Errorf("keine %s gefunden", project.ConfigFileName)}
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	var value any
	var err error
	code := 0
	switch args[0] {
	case "list", "show":
		if len(args) > 2 {
			return wrong()
		}
		selection := ""
		if len(args) == 2 {
			selection = args[1]
		}
		if args[0] == "list" {
			value, err = project.ListChecks(env.ProjectDir, selection)
		} else {
			var r *project.CheckRun
			var problems []project.CheckRunProblem
			r, problems, err = project.ShowChecks(env.ProjectDir, selection)
			printCheckRunProblems(problems)
			if err == nil && r == nil {
				fmt.Fprintln(os.Stdout, "Noch nie gelaufen.")
				return nil
			}
			value = r
		}
	case "run":
		if len(args) != 2 {
			return wrong()
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		var batch project.CheckRunBatch
		batch, err = project.RunChecks(ctx, env.ProjectDir, args[1], time.Now())
		if err != nil || batch.NothingDue {
			printCheckRunProblems(batch.Problems)
		}
		if err == nil && batch.NothingDue {
			fmt.Fprintln(os.Stdout, "Checks: nichts fällig.")
			return nil
		}
		value, code = batch, batch.ExitCode()
	case "report", "finish":
		var r *project.CheckRun
		if args[0] == "report" {
			if len(args) != 5 {
				return wrong()
			}
			r, err = project.ReportCheck(env.ProjectDir, args[1], args[2], args[3], args[4])
		} else {
			if len(args) != 2 {
				return wrong()
			}
			r, err = project.FinishChecks(env.ProjectDir, args[1])
			if err == nil {
				code = r.ExitCode()
			}
		}
		value = r
	default:
		return wrong()
	}
	if err != nil {
		return exitError{code: 2, err: err}
	}
	if err := out.Encode(value); err != nil {
		return exitError{code: 2, err: err}
	}
	if code != 0 {
		return exitError{code: code}
	}
	return nil
}
