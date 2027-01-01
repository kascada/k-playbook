package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/kascada/k-playbook/installer/internal/project"
)

func runSplit(args []string, stdin io.Reader) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		printSplitUsage(os.Stdout)
		return nil
	}
	action := args[0]
	if action != "status" && action != "event" && action != "validate" {
		return fmt.Errorf("unbekannter Split-Unterbefehl: %s", action)
	}
	var dir string
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--dir":
			if i+1 >= len(args) {
				return fmt.Errorf("--dir erwartet einen Wert")
			}
			i++
			dir = args[i]
		case "-h", "--help":
			printSplitUsage(os.Stdout)
			return nil
		default:
			return fmt.Errorf("unbekanntes Argument: %s — erwartet wird split %s [--dir ROOT] (JSON von stdin)", args[i], action)
		}
	}
	var status project.SplitStatusOptions
	var event project.SplitEventOptions
	var validation project.SplitValidateOptions
	var opts any = &status
	if action == "event" {
		opts = &event
	}
	if action == "validate" {
		opts = &validation
	}
	decoder := json.NewDecoder(stdin)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(opts); err != nil {
		return fmt.Errorf("Split-Optionen von stdin lesen: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("Split-Optionen: genau ein JSON-Objekt erwartet")
	}
	if dir == "" {
		var err error
		dir, err = todoProjectDir()
		if err != nil {
			return err
		}
	}
	var result project.SplitStatusResult
	var err error
	if action == "status" {
		result, err = project.SplitStatusVia(context.Background(), dir, status, openDocs)
	} else if action == "validate" {
		result, err = project.SplitValidateVia(context.Background(), dir, validation, openDocs)
	} else {
		result, err = project.SplitEventVia(context.Background(), dir, event, openDocs)
	}
	if err != nil {
		return docError(err)
	}
	return printTodoJSON(result)
}

func printSplitUsage(w io.Writer) {
	fmt.Fprint(w, `Aufruf:
  k-playbook split status [--dir ROOT]   (JSON von stdin)
  k-playbook split event [--dir ROOT]    (JSON von stdin)
  k-playbook split validate [--dir ROOT] (JSON von stdin: ref, token, since_revision)

status liest den Stand eines Task-Verbunds. JSON: ref, optional token.
event meldet ein Ereignis. JSON: ref, token, since_revision und event.
Die gemeinsame Programmlogik prüft alle Übergänge; die Ausgabe ist JSON.
Bei outcome_unknown erst den Stand nachlesen, nicht blind wiederholen.
`)
}
