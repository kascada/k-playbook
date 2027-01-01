package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/kascada/k-playbook/installer/internal/project"
)

func runTaskSplit(args []string, stdin io.Reader) error {
	var dir string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dir":
			if i+1 >= len(args) {
				return fmt.Errorf("--dir erwartet einen Wert")
			}
			i++
			dir = args[i]
		case "-h", "--help":
			printTaskUsage(os.Stdout)
			return nil
		default:
			return fmt.Errorf("unbekanntes Argument: %s — erwartet wird task split [--dir ROOT] (JSON von stdin)", args[i])
		}
	}
	var opts project.TaskSplitOptions
	decoder := json.NewDecoder(stdin)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&opts); err != nil {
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
	result, err := project.TaskSplitVia(context.Background(), dir, opts, openDocs)
	if err != nil {
		return docError(err)
	}
	return printTodoJSON(result)
}
