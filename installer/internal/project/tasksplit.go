package project

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
	"github.com/kascada/k-playbook/installer/internal/worklock"
	"gopkg.in/yaml.v3"
)

type SplitDraft struct {
	Key   string   `json:"key"`
	Title string   `json:"title"`
	Name  string   `json:"name"`
	Body  string   `json:"body"`
	After []string `json:"after,omitempty"`
	Paths []string `json:"paths"`
}

type TaskSplitOptions struct {
	Mode             string       `json:"mode"`
	Ref              string       `json:"ref,omitempty"`
	Title            string       `json:"title,omitempty"`
	Name             string       `json:"name,omitempty"`
	Body             string       `json:"body,omitempty"`
	Subtasks         []SplitDraft `json:"subtasks,omitempty"`
	DryRun           bool         `json:"dryRun,omitempty"`
	SinceRevision    int64        `json:"since_revision,omitempty"`
	AllowFull        bool         `json:"allowFull,omitempty"`
	Intent           string       `json:"intent,omitempty"`
	DetachDependents bool         `json:"detachDependents,omitempty"`
}

type SplitDocument struct {
	Ref      string `json:"ref"`
	Content  string `json:"content,omitempty"`
	Revision int64  `json:"revision,omitempty"`
}

type TaskSplitResult struct {
	DryRun    bool            `json:"dryRun"`
	Parent    string          `json:"parent,omitempty"`
	Documents []SplitDocument `json:"documents,omitempty"`
	Waves     [][]string      `json:"waves,omitempty"`
}

type splitStored struct {
	content  string
	revision int64
	header   SplitTaskHeader
}
type splitWrite struct {
	name, content, rename string
	original              string
	base                  int64
}

func CheckTaskSplit(ctx context.Context, projectDir string) error {
	docs, err := OpenUserDocs(projectDir)
	if err != nil {
		return err
	}
	_, err = docs.splitInventory(ctx)
	return err
}

func TaskSplit(ctx context.Context, projectDir string, opts TaskSplitOptions) (TaskSplitResult, error) {
	return TaskSplitVia(ctx, projectDir, opts, OpenUserDocs)
}

func TaskSplitVia(ctx context.Context, projectDir string, opts TaskSplitOptions, open func(string) (*UserDocs, error)) (TaskSplitResult, error) {
	docs, err := open(projectDir)
	if err != nil {
		return TaskSplitResult{}, err
	}
	if opts.Mode == "check" {
		_, err = docs.splitInventory(ctx)
		return TaskSplitResult{DryRun: true}, err
	}
	if opts.DryRun {
		return docs.taskSplitWith(ctx, opts)
	}
	lock := worklock.New(projectDir)
	held, err := lock.Acquire("", worklock.Holder{Client: "k-playbook", Purpose: "task split"})
	if err != nil {
		return TaskSplitResult{}, err
	}
	if held.State != worklock.StateAcquired {
		return TaskSplitResult{}, docRefErrorf(DocCodeInvalidInput, "Arbeitsbaumsperre gehalten; Split nicht angewendet")
	}
	defer lock.Release(held.Token, false, 0)
	return docs.taskSplitWith(ctx, opts)
}

// splitInventory checks both directions, including leftovers from an interrupted write.
func (u *UserDocs) splitInventory(ctx context.Context) (map[string]splitStored, error) {
	all, err := u.splitInventoryRead(ctx)
	if err != nil {
		return nil, err
	}
	return all, validateSplitInventory(all)
}

func (u *UserDocs) splitInventoryRead(ctx context.Context) (map[string]splitStored, error) {
	kind, _ := u.anyKind(TaskKindName)
	entries, matches, err := u.listKind(ctx, kind, u.user, false)
	if err != nil {
		return nil, err
	}
	all := map[string]splitStored{}
	for i, e := range entries {
		if matches[i].done {
			continue
		}
		r, err := u.store.Read(ctx, e.Name)
		if err != nil {
			return nil, kephError(err)
		}
		if r.Content == nil {
			return nil, docRefErrorf(DocCodeInvalidInput, "%s fehlt beim Abgleich", e.Name)
		}
		h, err := ParseSplitTaskHeader(*r.Content)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name, err)
		}
		all[path.Base(e.Name)] = splitStored{*r.Content, r.Revision, h}
	}
	return all, nil
}

func validateSplitInventory(all map[string]splitStored) error {
	for file, d := range all {
		if d.header.HasSubtasks {
			graph := map[string]SplitTaskHeader{}
			for _, child := range d.header.Subtasks {
				if _, duplicate := graph[child]; duplicate {
					return splitInvalid("%s: doppelter subtask %s", file, child)
				}
				s, ok := all[child]
				if !ok {
					return docRefErrorf(DocCodeInvalidInput, "%s: subtask %s fehlt; Anlegen vervollständigen", file, child)
				}
				graph[child] = s.header
			}
			if _, err := ValidateSplitGraph(file, graph); err != nil {
				return err
			}
		}
		if p := d.header.SubtaskOf; p != "" {
			parent, ok := all[p]
			if !ok || !splitContains(parent.header.Subtasks, file) {
				return docRefErrorf(DocCodeInvalidInput, "Rest %s: %s nennt ihn nicht; Split-Schreibfolge vervollständigen", file, p)
			}
		}
	}
	return nil
}

func splitContains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
func splitInvalid(format string, args ...any) error {
	return docRefErrorf(DocCodeInvalidInput, format, args...)
}

func (u *UserDocs) splitTarget(ref string, all map[string]splitStored) (string, splitStored, error) {
	ref = u.expandUserRef(ref)
	prefix := "keph:/user/" + u.user + "/tasks/"
	if !strings.HasPrefix(ref, prefix) {
		return "", splitStored{}, docRefErrorf(DocCodeForeignUser, "nur eigene offene Tasks: %s", ref)
	}
	file := strings.TrimPrefix(ref, prefix)
	if path.Base(file) != file {
		return "", splitStored{}, splitInvalid("erledigtes oder ungültiges Ziel: %s", ref)
	}
	d, ok := all[file]
	if !ok {
		return "", d, splitInvalid("Task fehlt: %s", ref)
	}
	return file, d, nil
}

func (u *UserDocs) taskSplitWith(ctx context.Context, o TaskSplitOptions) (TaskSplitResult, error) {
	result := TaskSplitResult{DryRun: o.DryRun}
	all, err := u.splitInventory(ctx)
	if err != nil {
		return result, err
	}
	if o.Mode == "detach" {
		return u.detachSplit(ctx, o, all)
	}
	if o.Mode != "new" && o.Mode != "convert" {
		return result, splitInvalid("mode: new, convert, detach oder check erwartet")
	}
	if len(o.Subtasks) < 2 {
		return result, splitInvalid("mindestens zwei subtasks erforderlich")
	}
	kind, _ := u.anyKind(TaskKindName)
	number, err := u.nextNumber(ctx, kind)
	if err != nil {
		return result, err
	}
	parent := ""
	base := int64(0)
	body := strings.TrimSpace(o.Body)
	title := strings.TrimSpace(o.Title)
	if o.Mode == "convert" {
		var old splitStored
		parent, old, err = u.splitTarget(o.Ref, all)
		if err != nil {
			return result, err
		}
		if old.header.SubtaskOf != "" || old.header.HasSubtasks {
			return result, splitInvalid("Ziel ist bereits subtask oder parent task")
		}
		if o.SinceRevision == 0 || o.SinceRevision != old.revision {
			return result, splitInvalid("since_revision stimmt nicht mit %s überein", parent)
		}
		if old.header.Rigor == "light" && !o.AllowFull {
			return result, splitInvalid("Wegfall von light muss bestätigt sein")
		}
		base = old.revision
		// Keep the existing identity, references, Intent and run history verbatim.
		build, ok := splitSection(body, "Zu bauen")
		if !ok {
			return result, splitInvalid("Entwurf braucht ## Zu bauen")
		}
		frame, ok := splitSection(body, "Ausführungskontext")
		if !ok {
			return result, splitInvalid("Entwurf braucht ## Ausführungskontext")
		}
		completed := splitCompletedStages(old.content)
		if completed != "" {
			build = strings.Replace(build, "## Zu bauen", "## Zu bauen\n\n"+completed, 1)
		}
		body = splitReplaceSection(old.content, "Zu bauen", build)
		body = splitReplaceSection(body, "Ausführungskontext", frame)
		body = splitHeaderFields(body, map[string]any{"rigor": nil})
	} else {
		name, e := NormalizeDocName(o.Name)
		if e != nil {
			return result, e
		}
		if title == "" {
			return result, splitInvalid("title fehlt")
		}
		parent = docFileName(number, name)
		number++
	}
	keys := map[string]string{}
	files := []string{}
	for _, s := range o.Subtasks {
		if s.Key == "" || keys[s.Key] != "" {
			return result, splitInvalid("subtask key fehlt oder doppelt: %s", s.Key)
		}
		name, e := NormalizeDocName(s.Name)
		if e != nil {
			return result, e
		}
		file := docFileName(number, "subtask-"+name)
		number++
		keys[s.Key] = file
		files = append(files, file)
	}
	graph := map[string]SplitTaskHeader{}
	writes := []splitWrite{}
	for i, s := range o.Subtasks {
		var after []string
		for _, k := range s.After {
			file, ok := keys[k]
			if !ok {
				return result, splitInvalid("fremder Vorgänger %s", k)
			}
			after = append(after, file)
		}
		violations, _ := checkTask(ctx, s.Title, strings.TrimSpace(s.Body), true, taskRefChecker{docs: u})
		if _, ok := splitSection(s.Body, "Intent"); ok {
			violations = append(violations, "Intent steht nur am parent task")
		}
		if len(violations) > 0 {
			return result, splitInvalid("%s: %s", s.Key, strings.Join(violations, "; "))
		}
		h := SplitTaskHeader{SubtaskOf: parent, After: after, Paths: s.Paths}
		graph[files[i]] = h
		n, _ := docNumber(files[i])
		text := composeTask(fmt.Sprintf("%03d", n), s.Title, "", strings.TrimSpace(s.Body))
		text = splitHeaderFields(text, map[string]any{"subtask-of": parent, "after": after, "paths": s.Paths})
		writes = append(writes, splitWrite{name: files[i], content: text})
	}
	result.Waves, err = ValidateSplitGraph(parent, graph)
	if err != nil {
		return result, err
	}
	if o.Mode == "new" {
		v, _ := checkTask(ctx, title, body, false, taskRefChecker{docs: u})
		if len(v) > 0 {
			return result, splitInvalid("parent: %s", strings.Join(v, "; "))
		}
		n, _ := docNumber(parent)
		body = composeTask(fmt.Sprintf("%03d", n), title, "", body)
	}
	build, ok := splitSection(body, "Zu bauen")
	if !ok {
		return result, splitInvalid("parent braucht ## Zu bauen")
	}
	for i, file := range files {
		build = strings.ReplaceAll(build, "{{"+o.Subtasks[i].Key+"}}", file)
		if !strings.Contains(build, file) {
			build += "\n`" + file + "` — " + o.Subtasks[i].Title + ".\n"
		}
	}
	body = splitReplaceSection(body, "Zu bauen", build)
	frame, ok := splitSection(body, "Ausführungskontext")
	if !ok {
		return result, splitInvalid("Ausführungskontext fehlt")
	}
	body = strings.Replace(body, frame, "", 1)
	body = splitHeaderFields(body, map[string]any{"subtasks": files})
	body = strings.TrimRight(body, "\n") + "\n\n<!-- k-task-split: split " + parent + " -->\n<!-- k-task-split: frame CHECKSUM -->\n\n" + strings.TrimSpace(frame) + "\n"
	_, checksum, err := SplitFrame(body)
	if err != nil {
		return result, err
	}
	body = strings.Replace(body, "<!-- k-task-split: frame CHECKSUM -->", "<!-- k-task-split: frame "+checksum+" -->", 1)
	writes = append(writes, splitWrite{name: parent, content: body, base: base})
	result.Parent = "keph:/user/" + u.user + "/tasks/" + parent
	return u.applySplitWrites(ctx, o.DryRun, result, writes)
}

func (u *UserDocs) applySplitWrites(ctx context.Context, dry bool, result TaskSplitResult, writes []splitWrite) (TaskSplitResult, error) {
	root := "user/" + u.user + "/tasks/"
	for _, w := range writes {
		name := root + w.name
		revision := int64(0)
		if !dry {
			if w.rename != "" {
				doc, err := u.store.Rename(ctx, root+w.rename, name)
				if err != nil {
					if kephalaion.ErrorCode(err) == kephalaion.CodeOutcomeUnknown {
						moved, readErr := u.store.Read(ctx, name)
						original, oldErr := u.store.Read(ctx, root+w.rename)
						if readErr == nil && oldErr == nil && moved.Content != nil && original.Content == nil {
							doc.Revision = moved.Revision
							err = nil
						}
					}
					if err != nil {
						return result, kephError(err)
					}
				}
				// Rename has no revision precondition. Do not let its new revision
				// authorize an old draft over content changed since the inventory.
				moved, readErr := u.store.Read(ctx, name)
				if readErr != nil {
					return result, kephError(readErr)
				}
				if moved.Content == nil || *moved.Content != w.original || moved.Revision != doc.Revision {
					return result, docRefErrorf(DocCodeStaleRevision, "%s: subtask während Rename geändert; Entwurf nicht geschrieben", name)
				}
				w.base = doc.Revision
			}
			var doc kephalaion.Document
			var err error
			if w.base == 0 {
				doc, err = u.store.Create(ctx, name, w.content)
			} else {
				doc, err = u.store.Write(ctx, name, w.content, w.base)
			}
			if err != nil {
				// Never replay an uncertain write. A matching read proves it arrived.
				if kephalaion.ErrorCode(err) == kephalaion.CodeOutcomeUnknown {
					r, e := u.store.Read(ctx, name)
					if e == nil && r.Content != nil && *r.Content == w.content {
						doc.Revision = r.Revision
						err = nil
					}
				}
				if err != nil {
					return result, kephError(err)
				}
			}
			revision = doc.Revision
		}
		d := SplitDocument{Ref: "keph:/" + name, Revision: revision}
		if dry {
			d.Content = w.content
		}
		result.Documents = append(result.Documents, d)
	}
	return result, nil
}

func splitHeaderFields(content string, fields map[string]any) string {
	lines := strings.Split(content, "\n")
	end := 0
	if len(lines) > 0 && lines[0] == "---" {
		for i := 1; i < len(lines); i++ {
			if lines[i] == "---" {
				end = i
				break
			}
		}
	}
	head := map[string]any{}
	if end > 0 {
		_ = yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &head)
	}
	for k, v := range fields {
		if v == nil {
			delete(head, k)
		} else {
			head[k] = v
		}
	}
	b, _ := yaml.Marshal(head)
	if title, ok := head["title"].(string); ok {
		var node yaml.Node
		_ = yaml.Unmarshal(b, &node)
		for i := 0; i < len(node.Content[0].Content); i += 2 {
			if node.Content[0].Content[i].Value == "title" {
				node.Content[0].Content[i+1].Value = title
				node.Content[0].Content[i+1].Style = yaml.DoubleQuotedStyle
			}
		}
		b, _ = yaml.Marshal(&node)
	}
	rest := content
	if end > 0 {
		rest = strings.Join(lines[end+1:], "\n")
	}
	return "---\n" + string(b) + "---\n" + rest
}

func splitSection(content, name string) (string, bool) { return docSection(content, "## "+name) }

func splitReplaceSection(content, name, replacement string) string {
	section, ok := splitSection(content, name)
	if !ok {
		return strings.TrimRight(content, "\n") + "\n\n" + strings.TrimSpace(replacement) + "\n"
	}
	return strings.Replace(content, section, strings.TrimSpace(replacement)+"\n\n", 1)
}

var splitStageDone = regexp.MustCompile(`^<!-- k-task-run: (?:etappe ([0-9]+) erledigt|stage ([0-9]+) done) `)

func splitCompletedStages(content string) string {
	done := map[string]bool{}
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "<!-- k-task-run: fortschritt zurückgesetzt ") || strings.HasPrefix(line, "<!-- k-task-run: progress reset ") {
			done = map[string]bool{}
		}
		if m := splitStageDone.FindStringSubmatch(line); m != nil {
			done[m[1]+m[2]] = true
		}
	}
	build, ok := splitSection(content, "Zu bauen")
	if !ok {
		return ""
	}
	var kept []string
	active := false
	for _, line := range strings.Split(build, "\n") {
		if m := taskEtappe.FindStringSubmatch(line); m != nil {
			active = done[m[1]]
		}
		if active {
			kept = append(kept, line)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	return strings.Join(kept, "\n") + "\n\n"
}

// Stable order makes detach interruption points reproducible.
func splitSortedKeys(m map[string]splitStored) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
