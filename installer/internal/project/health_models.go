package project

import (
	"context"
	"fmt"

	"github.com/kascada/k-playbook/installer/internal/health"
	"github.com/kascada/k-playbook/installer/internal/modelconfig"
)

func healthModels(_ context.Context, _ string) []health.Problem {
	r := modelconfig.Load()
	var problems []health.Problem
	for _, group := range []struct {
		level   health.Level
		message string
		list    []modelconfig.Diagnostic
	}{
		{health.LevelWarning, "Warnung in der Modellzuordnung", r.Warnings},
		{health.LevelError, "Modellzuordnung fehlerhaft oder nicht lesbar", r.Problems},
	} {
		for _, d := range group.list {
			// Detaildiagnosen können Eingabedaten enthalten. Die Ablehnung
			// des relativen Overrides hat dagegen eine feste Meldung.
			if r.File == "" && group.level == health.LevelError && d.Path == modelconfig.EnvConfig {
				problems = append(problems, health.Problem{
					Level: group.level, Area: health.AreaModels, Message: modelconfig.AbsoluteOverrideMessage,
					Hint: "Einen absoluten Pfad setzen oder " + modelconfig.EnvConfig + " entfernen.",
				})
				continue
			}
			message := group.message
			if d.Line > 0 {
				message += fmt.Sprintf(" (Zeile %d)", d.Line)
			}
			problems = append(problems, health.Problem{Level: group.level, Area: health.AreaModels, Message: message + ".", Hint: "Die Modellzuordnung prüfen: k-playbook models show. Vertrag: " + modelconfig.Contract})
		}
	}
	return problems
}
