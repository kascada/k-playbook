package project

import (
	"testing"
	"time"
)

func TestChecksBriefingPolicy(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name, config, status string
		age                  time.Duration
		checks, want, due    bool
	}{
		{name: "kein Block", checks: true},
		{name: "keine Checks", config: "checks: {grades: {schnell: {report: [always]}}}"},
		{name: "nicht fällig", config: "checks: {grades: {schnell: {report: [overdue], interval: 1d}}}", status: CheckOK, age: time.Hour, checks: true},
		{name: "erste Fälligkeit", config: "checks: {grades: {schnell: {report: [overdue], interval: 1d}}}", checks: true, want: true, due: true},
		{name: "überfällig", config: "checks: {grades: {schnell: {report: [overdue], interval: 1d}}}", status: CheckOK, age: 48 * time.Hour, checks: true, want: true, due: true},
		{name: "rot", config: "checks: {grades: {schnell: {report: [failed]}}}", status: CheckWarn, checks: true, want: true},
		{name: "failed ohne Vorlauf", config: "checks: {grades: {schnell: {report: [failed]}}}", checks: true},
		{name: "always ohne Vorlauf", config: "checks: {grades: {schnell: {report: [always]}}}", checks: true, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := checksFixture(t, tc.config+"\n", true)
			if tc.checks {
				putCheck(t, root, "schnell", "unit.sh", "#!/bin/sh\nexit 0\n", 0700)
			}
			if tc.status != "" {
				w, err := checksWork(root, true)
				if err != nil {
					t.Fatal(err)
				}
				catalog, err := ListChecks(root, "schnell")
				if err != nil {
					t.Fatal(err)
				}
				r, err := createCheckRun(w, "schnell", catalog.Checks, 20, nil)
				if err != nil {
					t.Fatal(err)
				}
				completed := now.Add(-tc.age)
				r.Completed, r.Status = &completed, tc.status
				if err := saveCheckRun(w, r); err != nil {
					t.Fatal(err)
				}
			}
			got, _ := briefingChecks(root, now)
			if (len(got) == 1) != tc.want || (tc.want && (got[0].Due != tc.due || (got[0].Last != nil) != (tc.status != ""))) {
				t.Fatalf("Stand: %+v", got)
			}
		})
	}
}
