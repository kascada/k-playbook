package project

import (
	"context"
	"fmt"
	"strings"
)

func (u *UserDocs) detachSplit(ctx context.Context, o TaskSplitOptions, all map[string]splitStored) (TaskSplitResult, error) {
	result := TaskSplitResult{DryRun: o.DryRun}
	file, child, err := u.splitTarget(o.Ref, all)
	if err != nil {
		return result, err
	}
	if child.header.SubtaskOf == "" {
		return result, splitInvalid("Ziel ist kein subtask")
	}
	parentFile := child.header.SubtaskOf
	parent := all[parentFile]
		if o.SinceRevision == 0 || o.SinceRevision != child.revision {
		return result, splitInvalid("since_revision stimmt nicht mit subtask überein")
	}
	if strings.Contains(child.content, "<!-- k-task-split: done ") || strings.Contains(parent.content, "subtask "+file+" done") {
		return result, splitInvalid("bereits erledigter subtask darf nicht gelöst werden")
	}
	if strings.TrimSpace(o.Intent) == "" {
		return result, splitInvalid("eigener Intent muss bestätigt sein")
	}
	detach := map[string]bool{file: true}
	if o.DetachDependents {
		changed := true
		for changed {
			changed = false
			for name, d := range all {
				if d.header.SubtaskOf != parentFile || detach[name] {
					continue
				}
				for _, a := range d.header.After {
					if detach[a] {
						detach[name] = true
						changed = true
					}
				}
			}
		}
	}
	for name := range detach {
		if strings.Contains(all[name].content, "<!-- k-task-split: done ") || strings.Contains(parent.content, "subtask "+name+" done") {
			return result, splitInvalid("bereits erledigter subtask darf nicht gelöst werden: %s", name)
		}
	}
	names := splitSortedKeys(all)
	renamed := map[string]string{}
	for _, name := range names {
		if detach[name] {
			n, ok := docNumber(name)
			if !ok {
				return result, splitInvalid("ungültiger Name %s", name)
			}
			suffix := strings.TrimPrefix(name, fmt.Sprintf("%03d-subtask-", n))
			if suffix == name {
				return result, splitInvalid("Namenszusatz subtask fehlt: %s", name)
			}
			newName := fmt.Sprintf("%03d-%s", n, suffix)
			if _, exists := all[newName]; exists {
				return result, splitInvalid("Name belegt: %s", newName)
			}
			renamed[name] = newName
		}
	}
	var remaining []string
	for _, name := range parent.header.Subtasks {
		if !detach[name] {
			remaining = append(remaining, name)
		}
	}
	if remaining == nil {
		remaining = []string{}
	}
	body := splitHeaderFields(parent.content, map[string]any{"subtasks": remaining})
	build, ok := splitSection(body, "Zu bauen")
	if !ok {
		return result, splitInvalid("parent braucht ## Zu bauen")
	}
	for _, name := range names {
		if detach[name] {
			build = strings.ReplaceAll(build, "`"+name+"`", "`keph:/user/"+u.user+"/tasks/"+renamed[name]+"`")
			build += "\nGelöst: `keph:/user/" + u.user + "/tasks/" + renamed[name] + "` übernimmt den bisherigen subtask `" + name + "`.\n"
		}
	}
	body = splitReplaceSection(body, "Zu bauen", build)
	marker := "<!-- k-task-split: detached " + file + " -->\n\n"
	if strings.Contains(body, "## Ausführungskontext") {
		body = strings.Replace(body, "## Ausführungskontext", marker+"## Ausführungskontext", 1)
	} else {
		body += "\n" + marker
	}
	writes := []splitWrite{{name: parentFile, content: body, base: parent.revision}}
	graph := map[string]SplitTaskHeader{}
	for _, name := range names {
		d := all[name]
		if d.header.SubtaskOf != parentFile || detach[name] {
			continue
		}
		var after []string
		for _, a := range d.header.After {
			if !detach[a] {
				after = append(after, a)
			}
		}
		h := d.header
		h.After = after
		graph[name] = h
		if len(after) != len(d.header.After) {
			if after == nil {
				after = []string{}
			}
			writes = append(writes, splitWrite{name: name, content: splitHeaderFields(d.content, map[string]any{"after": after}), base: d.revision})
		}
	}
	if _, err := ValidateSplitGraph(parentFile, graph); err != nil {
		return result, splitInvalid("Detach hinterlässt ungültigen Verbund: %v", err)
	}
	for _, name := range names {
		if !detach[name] {
			continue
		}
		d := all[name]
		body := splitHeaderFields(d.content, map[string]any{"subtask-of": nil, "after": nil, "paths": nil})
		intent := "## Intent\n\n" + strings.TrimSpace(o.Intent) + "\n\n"
		if _, exists := splitSection(body, "Intent"); exists {
			body = splitReplaceSection(body, "Intent", intent)
		} else {
			inserted := false
			for _, section := range []string{"Referenzen", "Tools", "Ziel", "Kontext", "Zu bauen"} {
				if text, exists := splitSection(body, section); exists {
					body = strings.Replace(body, text, intent+text, 1)
					inserted = true
					break
				}
			}
			if !inserted {
				body += "\n" + intent
			}
		}
		writes = append(writes, splitWrite{name: renamed[name], rename: name, content: body, original: d.content, base: d.revision})
	}
	result.Parent = "keph:/user/" + u.user + "/tasks/" + parentFile
	return u.applySplitWrites(ctx, o.DryRun, result, writes)
}
