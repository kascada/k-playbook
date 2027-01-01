package main

import (
	"io"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/project"
)

const refineLeaseUsage = `k-playbook refine-lease <aktion> [--target <ref>] [--token <marke>]
                        [--seconds <n>] [--purpose <text>] [--session <kennung>]
                        [--dir <verzeichnis>] [--json]

Aktionen: acquire, wait, check, release, status.
--target ist wiederholbar; acquire und wait brauchen mindestens ein Task-Ziel.
wait wartet höchstens --seconds (Standard 90, höchstens 100).
check und release brauchen die eigene Marke. status ohne Ziel zeigt jede Lease.
Ein belegtes Ziel nennt Grund (Refine oder Lauf), Ziel und Halter.
Exit-Code 0 bei Erfolg und status; 3 bei belegt oder verloren; 1 bei Fehlern.
Wie lock kennt die CLI keinen langlebigen Halter-Prozess.
`

var lockResolveTargets = project.ResolveLeaseTargets

type leaseTargetFlags []string

func (targets *leaseTargetFlags) String() string { return strings.Join(*targets, ", ") }
func (targets *leaseTargetFlags) Set(value string) error {
	*targets = append(*targets, value)
	return nil
}

func runRefineLease(out io.Writer, args []string) error {
	return runLockCommand(out, args, true)
}
