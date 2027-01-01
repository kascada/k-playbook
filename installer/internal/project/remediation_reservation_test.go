package project

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/kascada/k-playbook/installer/internal/kephalaion/kephtest"
)

// Modell des Command-Protokolls, kein ausführbarer Remediation-Runner: Alle
// Leser sehen absichtlich denselben alten Stand, nur der Hub entscheidet.
func TestRemediationReservationConcurrent(t *testing.T) {
	ctx := context.Background()
	store := kephtest.New()
	const name = "results/review/test.md"
	store.Put(name, "[ ] B1\n")
	before, err := store.Read(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	const contenders = 20
	start := make(chan struct{})
	winners := make(chan int, contenders)
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			content := *before.Content + fmt.Sprintf("<!-- k-remediation: %s lauf-%d -->\n", []string{"reserved", "reserviert"}[id%2], id)
			if _, err := store.Write(ctx, name, content, before.Revision); err == nil {
				winners <- id
			}
		}(i)
	}
	close(start)
	wg.Wait()
	close(winners)
	if len(winners) != 1 {
		t.Fatalf("Anlageberechtigungen: %d, erwartet 1", len(winners))
	}
	reserved, err := store.Read(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	// Ein abgebrochener Gewinner hält die Sperre; auch frische Leser dürfen
	// sie nicht ersetzen. Ein alter Leser erhält weiterhin stale_revision.
	if !strings.Contains(*reserved.Content, "<!-- k-remediation: reserved ") && !strings.Contains(*reserved.Content, "<!-- k-remediation: reserviert ") {
		t.Fatal("Reservierung fehlt nach Abbruch")
	}
	if _, err := store.Write(ctx, name, "zweite Reservierung", before.Revision); err == nil {
		t.Fatal("nachlaufende Replica konnte reservieren")
	}
	// Abhaken und Freigabe sind ein Write: Nachfolger sehen entweder die
	// Reservierung oder die verlinkten Tasks, nie einen offenen Zwischenstand.
	if _, err := store.Write(ctx, name, "[Task 001](keph:/user/test/tasks/001-test.md) B1\n", reserved.Revision); err != nil {
		t.Fatal(err)
	}
	after, err := store.Read(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(*after.Content, "[ ]") || strings.Contains(*after.Content, "k-remediation:") {
		t.Fatalf("Freigabe ohne vollständiges Abhaken: %s", *after.Content)
	}
}

func TestRemediationReservationCommandContract(t *testing.T) {
	text := readRepoDefault(t, "commands/k-remediation.md")
	for _, needle := range []string{
		"<!-- k-remediation: reserved <lauf-id> -->",
		"das **ganze Ergebnis**", "neue zufällige UUID", "base_revision",
		"Erst die bestätigte erfolgreiche Antwort des Hubs",
		"Bei `stale_revision` keine", "läuft niemals automatisch ab",
		"Bei `outcome_unknown` der Reservierung ebenfalls **keine Anlage**",
		"auch wenn die eigene", "höchstens einmal",
		"nur zusammen", "im selben Schreibvorgang",
		"dieser Command entsperrt sie nicht",
	} {
		if !strings.Contains(text, needle) {
			t.Errorf("Reservierungsvertrag fehlt: %q", needle)
		}
	}
	reserve := strings.Index(text, "### Ergebnis am Hub reservieren")
	create := strings.Index(text, "Lege unter der bestätigten Reservierung")
	if reserve < 0 || create < reserve {
		t.Fatal("Taskanlage steht vor Hub-Reservierung")
	}
}
