package project

import (
	"os"
	"slices"
	"time"
)

// BriefingCheck is one grade selected by the configured reporting policy.
type BriefingCheck struct {
	Grade    string      `json:"grade"`
	Last     *CheckStand `json:"last,omitempty"`
	Due      bool        `json:"due"`
	DueSince *time.Time  `json:"dueSince,omitempty"`
}

func briefingChecks(projectDir string, now time.Time) ([]BriefingCheck, []CheckRunProblem) {
	cfg, err := checkConfigForRun(projectDir)
	if err != nil || !cfg.Present {
		return nil, nil
	}
	work, err := checksWork(projectDir, false)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil
	}
	runs, problems, err := scanCheckRuns(work, "")
	if err != nil {
		return nil, nil
	}
	stand := checkStand(runs)
	var reports []BriefingCheck
	for _, grade := range checkGrades {
		g := cfg.Grades[grade]
		if len(g.Report) == 0 {
			continue
		}
		catalog, err := ListChecks(projectDir, grade)
		if err != nil || len(catalog.Checks) == 0 {
			continue
		}
		last, hasLast := stand[grade]
		due := checkDue(now, g.Interval, last, len(catalog.Checks))
		if !slices.Contains(g.Report, "always") && !(due && slices.Contains(g.Report, "overdue")) && !(hasLast && last.Status != CheckOK && slices.Contains(g.Report, "failed")) {
			continue
		}
		item := BriefingCheck{Grade: grade, Due: due}
		if hasLast {
			item.Last = &last
			if due {
				d := last.Completed.Add(g.Interval)
				item.DueSince = &d
			}
		}
		reports = append(reports, item)
	}
	return reports, problems
}
