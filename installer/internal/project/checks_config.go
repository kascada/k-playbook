package project

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var checkGrades = [...]string{"schnell", "release", "aufwendig"}

func checkGradeIndex(grade string) int {
	for i, g := range checkGrades {
		if g == grade {
			return i
		}
	}
	return -1
}

type CheckGradeConfig struct {
	Interval time.Duration
	Timeout  time.Duration
	Report   []string
}

type ConfigChecks struct {
	Present  bool
	Keep     int
	Grades   map[string]CheckGradeConfig
	Problems []string
}

func parseChecksConfig(content string) ConfigChecks {
	cfg := ConfigChecks{Keep: 20, Grades: map[string]CheckGradeConfig{
		"schnell": {Timeout: 5 * time.Minute}, "release": {Timeout: 30 * time.Minute}, "aufwendig": {Timeout: 2 * time.Hour},
	}}
	// Nur diesen Block lesen: Syntax anderer Blöcke bleibt Sache ihrer Leser.
	lines := strings.Split(content, "\n")
	start, end := -1, len(lines)
	for i, line := range lines {
		if !isTopLevelYAMLLine(line) {
			continue
		}
		key, _, hasColon := strings.Cut(line, ":")
		if hasColon && unquoteConfigScalar(strings.TrimSpace(key)) == "checks" {
			if start >= 0 {
				cfg.Problems = append(cfg.Problems, maintProblem(i, "checks: steht mehrfach auf oberster Ebene"))
				break
			}
			start = i
		} else if start >= 0 && end == len(lines) {
			end = i
		}
	}
	if start < 0 {
		return cfg
	}
	cfg.Present = true
	if len(cfg.Problems) > 0 {
		return cfg
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(strings.Join(lines[start:end], "\n")), &doc); err != nil {
		cfg.Problems = append(cfg.Problems, maintProblem(start, "checks: %v", err))
		return cfg
	}
	problem := func(n *yaml.Node, msg string) {
		cfg.Problems = append(cfg.Problems, maintProblem(start+n.Line-1, "checks: %s", msg))
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode || len(doc.Content[0].Content) != 2 {
		cfg.Problems = append(cfg.Problems, maintProblem(start, "checks: erwartet einen Block"))
		return cfg
	}
	checkMapping(doc.Content[0].Content[1], problem, func(k, v *yaml.Node) {
		switch k.Value {
		case "keep":
			x, err := strconv.Atoi(v.Value)
			if v.Kind != yaml.ScalarNode || v.Tag != "!!int" || err != nil || x < 1 {
				problem(v, "keep muss eine positive ganze Zahl sein")
			} else {
				cfg.Keep = x
			}
		case "grades":
			checkMapping(v, problem, func(g, n *yaml.Node) {
				grade, ok := cfg.Grades[g.Value]
				if !ok {
					problem(g, "unbekannter Grad "+g.Value)
					return
				}
				checkMapping(n, problem, func(key, value *yaml.Node) {
					switch key.Value {
					case "timeout", "interval":
						d, err := parseCheckDuration(value.Value)
						if value.Kind != yaml.ScalarNode || value.Tag != "!!str" || err != nil {
							problem(value, key.Value+" erwartet eine positive Dauer")
							return
						}
						if key.Value == "timeout" {
							grade.Timeout = d
						} else {
							grade.Interval = d
						}
					case "report":
						if value.Kind != yaml.SequenceNode {
							problem(value, "report erwartet eine Liste")
							return
						}
						for _, item := range value.Content {
							if item.Kind != yaml.ScalarNode || item.Tag != "!!str" || (item.Value != "failed" && item.Value != "overdue" && item.Value != "always") {
								problem(item, "unbekannter report-Wert "+item.Value)
								continue
							}
							grade.Report = append(grade.Report, item.Value)
						}
					default:
						problem(key, "unbekannter Schlüssel "+key.Value)
					}
				})
				cfg.Grades[g.Value] = grade
			})
		default:
			problem(k, "unbekannter Schlüssel "+k.Value)
		}
	})
	return cfg
}

func checkMapping(n *yaml.Node, problem func(*yaml.Node, string), visit func(*yaml.Node, *yaml.Node)) {
	if n.Kind != yaml.MappingNode || n.Tag != "!!map" {
		problem(n, "erwartet Schlüssel und Werte")
		return
	}
	seen := map[string]bool{}
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			problem(k, "erwartet einen Textschlüssel")
			continue
		}
		if seen[k.Value] {
			problem(k, "doppelter Schlüssel "+k.Value)
			continue
		}
		seen[k.Value] = true
		visit(k, v)
	}
}

func parseCheckDuration(value string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(value, "d"); ok {
		n, err := strconv.ParseUint(days, 10, 64)
		if err == nil && n > 0 && n <= uint64(math.MaxInt64/int64(24*time.Hour)) {
			return time.Duration(n) * 24 * time.Hour, nil
		}
	} else if d, err := time.ParseDuration(value); err == nil && d > 0 {
		return d, nil
	}
	return 0, fmt.Errorf("ungültige Dauer %q", value)
}
