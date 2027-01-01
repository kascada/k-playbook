package project

import (
	"context"
	"fmt"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

func SplitEventVia(ctx context.Context, projectDir string, opts SplitEventOptions, open func(string) (*UserDocs, error)) (SplitStatusResult, error) {
	docs, err := open(projectDir)
	if err != nil {
		return SplitStatusResult{}, err
	}
	docs.splitProjectDir = projectDir
	var result SplitStatusResult
	err = worklock.New(projectDir).WithHeldRefine(opts.Token, []string{docs.expandUserRef(opts.Ref)}, func(holder worklock.HolderView, lease worklock.Result) error {
		running := lease.Holder != nil && lease.Holder.Orphaned != worklock.OrphanedYes
		docs.splitRefineRunning = &running
		defer func() { docs.splitRefineRunning = nil }()
		var e error
		result, e = docs.splitEvent(ctx, opts, &holder)
		return e
	})
	return result, err
}

func (u *UserDocs) splitEvent(ctx context.Context, o SplitEventOptions, holder *worklock.HolderView) (SplitStatusResult, error) {
	file, parent, all, r, err := u.splitLoad(ctx, o.Ref)
	if err != nil {
		return SplitStatusResult{}, err
	}
	if o.SinceRevision <= 0 {
		return SplitStatusResult{}, splitInvalid("since_revision erforderlich")
	}
	name := "user/" + u.user + "/tasks/" + file
	if _, err := u.readForEdit(ctx, name, o.Ref, o.SinceRevision); err != nil {
		return SplitStatusResult{}, err
	}
	if parent.revision != o.SinceRevision {
		return SplitStatusResult{}, splitInvalid("Revision beim Lesen geändert")
	}
	e := o.Event
	if e.Holder != nil || e.Checksum != "" || e.Generation != 0 || e.Green || e.Tree != "" || e.Root != "" || e.Log != "" || len(e.Commands) != 0 || len(e.Problems) != 0 {
		return SplitStatusResult{}, splitInvalid("Programmbelege dürfen nicht frei behauptet werden")
	}
	if len(e.ChangedPaths) > 0 && e.Type != "done" && e.Type != "failed" {
		return SplitStatusResult{}, splitInvalid("changedPaths nur bei done oder failed")
	}
	status := r.status(o.Ref, parent.revision, holder)
	// Reconcile dead owners in the same revision as the requested transition.
	var reconcile []SplitEventData
	for _, s := range status.Subtasks {
		if s.State == "aborted" && r.tasks[s.Name].State == "running" {
			a := SplitEventData{Type: "aborted", Subtask: s.Name, Message: "previous lock holder process ended"}
			reconcile = append(reconcile, a)
			if err := r.apply(a); err != nil {
				return SplitStatusResult{}, err
			}
		}
	}
	status = r.status(o.Ref, parent.revision, holder)
	digest := splitStateChecksum(parent, all)
	s := r.tasks[e.Subtask]
	needsTask := e.Type == "started" || e.Type == "done" || e.Type == "failed" || e.Type == "retry" || e.Type == "path-assigned" || e.Type == "user-answer"
	if needsTask && s == nil {
		return SplitStatusResult{}, splitInvalid("unbekannter subtask")
	}
	blocked := false
	for _, v := range status.Subtasks {
		if v.State == "unclear" || (v.State == "running" && (v.Holder == nil || !splitSameHolder(v.Holder, holder))) {
			blocked = true
		}
	}
	switch e.Type {
	case "started":
		if blocked {
			return SplitStatusResult{}, splitInvalid("fremder oder unklarer Schreiber; Nutzer fragen")
		}
		if !splitContains(status.Ready, e.Subtask) {
			return SplitStatusResult{}, splitInvalid("subtask nicht bereit (Vorgänger, Zustand oder Pfadbesitz)")
		}
		if s.Attempts >= 2 {
			return SplitStatusResult{}, splitInvalid("Versuche erschöpft; Ersatz oder Nutzer fragen")
		}
		e.Holder = holder
	case "done", "failed":
		// A narrow success can still fail full validation or the current review.
		// Corrections retain attempts and invalidate all generation-bound evidence.
		reviewCorrection := r.review == r.generation && strings.TrimSpace(e.Message) != ""
		redFailure := e.Type == "failed" && s.State == "done" && ((r.currentWaveProof(digest) && splitRedParticipant(r, e.Subtask)) || reviewCorrection)
		if !redFailure && (s.State != "running" || s.Holder == nil || !splitSameHolder(s.Holder, holder)) {
			return SplitStatusResult{}, splitInvalid("kein eigener laufender Auftrag oder Teilnehmer einer roten Welle")
		}
		if redFailure && (blocked || len(status.Running) > 0) {
			return SplitStatusResult{}, splitInvalid("Schreiber noch aktiv oder unklar")
		}
	case "retry":
		if s.State != "failed" {
			return SplitStatusResult{}, splitInvalid("nur gescheiterte subtasks wiederholen")
		}
		if s.Attempts >= 2 {
			return SplitStatusResult{}, splitInvalid("Wiederholung erschöpft; Ersatz oder Nutzer fragen")
		}
		if err := u.splitRepairAllowed(ctx, parent, r, status, digest, e.Subtask); err != nil {
			return SplitStatusResult{}, err
		}
	case "path-assigned":
		if s.State != "pending" && s.State != "running" {
			return SplitStatusResult{}, splitInvalid("Pfadvergabe in diesem Zustand nicht erlaubt")
		}
		if len(e.Paths) == 0 {
			return SplitStatusResult{}, splitInvalid("paths fehlt")
		}
		// Assignments cannot extend the confirmed union of the original graph.
		for _, p := range e.Paths {
			clean, err := splitSafePath(p)
			if err != nil {
				return SplitStatusResult{}, err
			}
			inside := false
			for _, d := range all {
				if d.header.SubtaskOf != file {
					continue
				}
				for _, base := range d.header.Paths {
					base = strings.TrimSuffix(base, "/")
					inside = inside || clean == base || strings.HasPrefix(clean, base+"/")
				}
			}
			if !inside {
				return SplitStatusResult{}, splitInvalid("Pfad außerhalb des Verbunds; Nutzer fragen")
			}
		}
		for _, v := range status.Subtasks {
			if v.Name == e.Subtask || (v.State != "running" && v.State != "unclear") {
				continue
			}
			for _, a := range e.Paths {
				for _, b := range v.Paths {
					if splitOverlap(a, b) {
						return SplitStatusResult{}, splitInvalid("Pfad belegt durch %s", v.Name)
					}
				}
			}
		}
	case "user-answer":
		if s.State != "running" || s.Holder == nil || splitSameHolder(s.Holder, holder) || strings.TrimSpace(e.Message) == "" {
			return SplitStatusResult{}, splitInvalid("protokollierte Nutzerantwort zu fremdem Schreiber erforderlich")
		}
		if e.Answer != "ended" && e.Answer != "running" {
			return SplitStatusResult{}, splitInvalid("answer: ended oder running")
		}
	case "frame-confirmed":
		if strings.TrimSpace(e.Message) == "" {
			return SplitStatusResult{}, splitInvalid("Nutzerbestätigung fehlt")
		}
		_, e.Checksum, err = SplitFrame(parent.content)
		if err != nil {
			return SplitStatusResult{}, err
		}
	case "decision":
		if strings.TrimSpace(e.Message) == "" {
			return SplitStatusResult{}, splitInvalid("Entscheidung fehlt")
		}
	case "review", "intent", "accept-critical":
		if len(status.Running) > 0 || blocked {
			return SplitStatusResult{}, splitInvalid("Schreiber noch aktiv")
		}
		if strings.TrimSpace(e.Message) == "" {
			return SplitStatusResult{}, splitInvalid("Prüfbeleg oder Nutzerentscheidung fehlt")
		}
		if e.Critical < 0 {
			return SplitStatusResult{}, splitInvalid("negative Befundzahl")
		}
		if e.Type == "accept-critical" && r.review != r.generation {
			return SplitStatusResult{}, splitInvalid("aktuelles Review fehlt")
		}
	case "new-subtask":
		_, sum, frameErr := SplitFrame(parent.content)
		if frameErr != nil || sum != r.checksum {
			return SplitStatusResult{}, splitInvalid("Rahmen geändert; Nutzer fragen")
		}
		return u.splitReplacement(ctx, o, holder, file, parent, all, r, reconcile)
	case "paths-checked", "wave-validated":
		return SplitStatusResult{}, splitInvalid("Prüfbeleg nur durch die Programmausführung; kein frei behauptetes Grün")
	default:
		return SplitStatusResult{}, splitInvalid("unzulässiges Ereignis %q", e.Type)
	}
	if e.Type != "frame-confirmed" {
		_, sum, err := SplitFrame(parent.content)
		if err != nil || sum != r.checksum {
			return SplitStatusResult{}, splitInvalid("Rahmen geändert; Nutzer fragen")
		}
	}
	if e.Type == "started" && !r.waveAdmits(e.Subtask, digest) {
		return SplitStatusResult{}, splitInvalid("volle Validierung und Pfadprüfung der vorigen Welle fehlen oder nur gezielte Reparatur zulässig")
	}
	if e.Type == "review" || e.Type == "intent" {
		e.Checksum = splitStateChecksum(parent, all)
		if u.splitProjectDir != "" {
			e.Root, _, err = splitExecutionRoot(u.splitProjectDir, parent.content)
			if err != nil {
				return SplitStatusResult{}, err
			}
			e.Tree, err = splitWorktree(ctx, e.Root)
			if err != nil {
				return SplitStatusResult{}, err
			}
		}
	}
	if e.Type == "done" || e.Type == "failed" {
		for _, p := range e.ChangedPaths {
			if _, err := splitSafePath(p); err != nil {
				return SplitStatusResult{}, err
			}
		}
	}
	if e.Type == "started" && u.splitProjectDir != "" {
		root, _, err := splitExecutionRoot(u.splitProjectDir, parent.content)
		if err != nil {
			return SplitStatusResult{}, err
		}
		tree, err := splitWorktree(ctx, root)
		if err != nil {
			return SplitStatusResult{}, err
		}
		baseline := splitLastEvent(r, "wave-baseline")
		proof := r.waveProof
		if proof.Type != "" && !r.waveOpen && (proof.Tree != tree || proof.Root != root) {
			return SplitStatusResult{}, splitInvalid("Arbeitsbaum seit Validierung geändert; erneut validieren")
		}
		if baseline.Tree == "" || (!r.waveOpen && proof.Green) {
			if _, err := splitGit(ctx, root, nil, "update-ref", "refs/k-task-split/"+strings.TrimSuffix(file, ".md")+"/"+tree, tree); err != nil {
				return SplitStatusResult{}, err
			}
			b := SplitEventData{Type: "wave-baseline", Tree: tree, Root: root, Generation: r.generation}
			if err := r.apply(b); err != nil {
				return SplitStatusResult{}, err
			}
			reconcile = append(reconcile, b)
		} else if baseline.Root != root {
			return SplitStatusResult{}, splitInvalid("Wellenwurzel geändert")
		}
	}
	if err := r.apply(e); err != nil {
		return SplitStatusResult{}, err
	}
	if _, err := r.graph(file); err != nil {
		return SplitStatusResult{}, err
	}
	events := append(reconcile, e)
	content, err := splitAppendEvents(parent.content, events)
	if err != nil {
		return SplitStatusResult{}, err
	}
	edited, err := u.edit(ctx, o.Ref, docEditReplace, DocEditOptions{SinceRevision: o.SinceRevision}, func(string) (string, error) { return content, nil })
	if err != nil {
		return SplitStatusResult{}, err
	}
	parent.content, parent.revision = content, edited.Revision
	return u.splitStatusLoaded(o.Ref, parent, all, r, holder), nil
}

func (r *splitRun) hasRunningWriter() bool {
	for _, s := range r.tasks {
		if s.State == "running" {
			return true
		}
	}
	return false
}

func (r *splitRun) currentWaveProof(digest string) bool {
	return !r.waveOpen && !r.waveDirty && r.waveProof.Type != "" && r.waveDigest == digest
}

// Parallel members may join while the wave is running, but may not depend on
// a writer returned within that wave. An interrupted writer can resume its
// own wave without spending another attempt or advancing the barrier.
func (r *splitRun) waveAdmits(task, digest string) bool {
	s := r.tasks[task]
	if s.State == "aborted" && r.waveAborted[task] {
		return true
	}
	if r.waveDirty || (r.waveProof.Type != "" && r.waveDigest != digest) {
		return false
	}
	if r.waveOpen {
		if !r.hasRunningWriter() && len(r.waveReturns) > 0 {
			return false
		}
		for _, dep := range s.After {
			if r.waveReturns[r.resolved(dep)] {
				return false
			}
		}
	}
	if r.waveProof.Type != "" && !r.waveProof.Green {
		return splitRedParticipant(r, task)
	}
	return true
}

func (u *UserDocs) splitRepairAllowed(ctx context.Context, parent splitStored, r *splitRun, status SplitStatusResult, digest, task string) error {
	if len(status.Running) > 0 || status.AskUser {
		return splitInvalid("Schreiber noch aktiv oder unklar")
	}
	if !r.currentWaveProof(digest) {
		return splitInvalid("Pfadprüfung und volle Programmvalidierung der ruhenden Welle fehlen")
	}
	if !r.waveProof.Green && !splitRedParticipant(r, task) {
		return splitInvalid("nach roter Validierung nur gezielte Reparatur der Welle zulässig")
	}
	root, _, err := splitExecutionRoot(u.splitProjectDir, parent.content)
	if err != nil {
		return err
	}
	tree, err := splitWorktree(ctx, root)
	if err != nil {
		return err
	}
	if r.waveProof.Root != root || r.waveProof.Tree != tree {
		return splitInvalid("Arbeitsbaum seit Validierung geändert; erneut validieren")
	}
	return nil
}

func splitRedParticipant(r *splitRun, task string) bool {
	if r.waveProof.Type == "" || r.waveProof.Green {
		return false
	}
	for name := range r.proofReturns {
		if r.resolved(name) == task {
			return true
		}
	}
	return false
}

func splitAppendEvents(content string, events []SplitEventData) (string, error) {
	if !strings.Contains(content, "\n## Split runtime\n") {
		content = strings.TrimRight(content, "\n") + "\n## Split runtime\n"
	}
	for _, e := range events {
		line, err := splitEventLine(e)
		if err != nil {
			return "", err
		}
		content = appendDocText(content, line)
	}
	return content, nil
}

func (u *UserDocs) splitReplacement(ctx context.Context, o SplitEventOptions, holder *worklock.HolderView, file string, parent splitStored, all map[string]splitStored, r *splitRun, reconcile []SplitEventData) (SplitStatusResult, error) {
	e := o.Event
	old := r.tasks[e.Replaces]
	if old == nil || old.State != "failed" || old.Attempts != 2 {
		return SplitStatusResult{}, splitInvalid("Ersatz erst nach gescheiterter Wiederholung")
	}
	status := r.status(o.Ref, parent.revision, holder)
	if status.BudgetRemaining <= 0 {
		return SplitStatusResult{}, splitInvalid("Ersatzbudget erschöpft; Nutzer fragen")
	}
	if err := u.splitRepairAllowed(ctx, parent, r, status, splitStateChecksum(parent, all), e.Replaces); err != nil {
		return SplitStatusResult{}, err
	}
	if e.Draft == nil {
		return SplitStatusResult{}, splitInvalid("draft fehlt")
	}
	draft := *e.Draft
	violations, _ := checkTask(ctx, draft.Title, strings.TrimSpace(draft.Body), true, taskRefChecker{docs: u})
	if _, ok := splitSection(draft.Body, "Intent"); ok || len(violations) > 0 {
		return SplitStatusResult{}, splitInvalid("ungültiger Ersatzentwurf: %v", violations)
	}
	normalized, err := NormalizeDocName(draft.Name)
	if err != nil {
		return SplitStatusResult{}, err
	}
	kind, _ := u.anyKind(TaskKindName)
	number, err := u.nextNumber(ctx, kind)
	if err != nil {
		return SplitStatusResult{}, err
	}
	child := docFileName(number, "subtask-"+normalized)
	// Headers preserve the original graph. Runtime edges resolve through superseded nodes.
	paths := append([]string(nil), old.Paths...)
	for _, p := range draft.Paths {
		if !splitContains(paths, p) {
			paths = append(paths, p)
		}
	}
	if len(draft.After) > 0 {
		return SplitStatusResult{}, splitInvalid("Ersatz übernimmt Vorgänger; draft.after muss leer sein")
	}
	h := SplitTaskHeader{SubtaskOf: file, After: old.After, Paths: paths}
	graph := map[string]SplitTaskHeader{}
	for _, n := range parent.header.Subtasks {
		graph[n] = all[n].header
	}
	graph[child] = h
	// The original and replacement have identical paths but run in sequence.
	h.After = append(append([]string(nil), old.After...), e.Replaces)
	graph[child] = h
	var dependencyWrites []splitWrite
	for _, n := range parent.header.Subtasks {
		d := all[n]
		changed := false
		for i, before := range d.header.After {
			if before == e.Replaces {
				d.header.After[i] = child
				changed = true
			}
		}
		if changed {
			graph[n] = d.header
			dependencyWrites = append(dependencyWrites, splitWrite{name: n, content: splitHeaderFields(d.content, map[string]any{"after": d.header.After}), base: d.revision})
		}
	}
	if _, err := ValidateSplitGraph(file, graph); err != nil {
		return SplitStatusResult{}, err
	}
	text := composeTask(fmt.Sprintf("%03d", number), draft.Title, "", strings.TrimSpace(draft.Body))
	text = splitHeaderFields(text, map[string]any{"subtask-of": file, "after": h.After, "paths": paths})
	e.Subtask = child
	e.Draft = nil
	r.tasks[child] = &SplitSubtaskStatus{Name: child, State: "pending", After: h.After, Paths: paths}
	r.order = append(r.order, child)
	body := splitHeaderFields(parent.content, map[string]any{"subtasks": append(append([]string(nil), parent.header.Subtasks...), child)})
	updatedParent := parent
	updatedParent.content = body
	updatedParent.header.Subtasks = append(append([]string(nil), parent.header.Subtasks...), child)
	all[child] = splitStored{content: text}
	for _, w := range dependencyWrites {
		d := all[w.name]
		d.content = w.content
		all[w.name] = d
	}
	e.Checksum = splitStateChecksum(updatedParent, all)
	if err := r.apply(e); err != nil {
		return SplitStatusResult{}, err
	}
	if _, err := r.graph(file); err != nil {
		return SplitStatusResult{}, err
	}
	body, err = splitAppendEvents(body, append(reconcile, e))
	if err != nil {
		return SplitStatusResult{}, err
	}
	writes := append([]splitWrite{{name: child, content: text}}, dependencyWrites...)
	writes = append(writes, splitWrite{name: file, content: body, base: o.SinceRevision})
	_, err = u.applySplitWrites(ctx, false, TaskSplitResult{}, writes)
	if err != nil {
		return SplitStatusResult{}, err
	}
	return u.splitStatus(ctx, o.Ref, holder)
}
