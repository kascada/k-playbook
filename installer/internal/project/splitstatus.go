package project

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

// Split events live only in the parent document. Tokens are never recorded.
type SplitEventData struct {
	Type         string               `json:"type"`
	Subtask      string               `json:"subtask,omitempty"`
	Replaces     string               `json:"replaces,omitempty"`
	Draft        *SplitDraft          `json:"draft,omitempty"`
	Paths        []string             `json:"paths,omitempty"`
	Message      string               `json:"message,omitempty"`
	Answer       string               `json:"answer,omitempty"`
	Holder       *worklock.HolderView `json:"holder,omitempty"`
	Checksum     string               `json:"checksum,omitempty"`
	Generation   int                  `json:"generation,omitempty"`
	Green        bool                 `json:"green,omitempty"`
	Critical     int                  `json:"critical,omitempty"`
	Intent       bool                 `json:"intent,omitempty"`
	ChangedPaths []string             `json:"changedPaths,omitempty"`
	Tree         string               `json:"tree,omitempty"`
	Root         string               `json:"root,omitempty"`
	Log          string               `json:"log,omitempty"`
	Problems     []string             `json:"problems,omitempty"`
	Commands     []SplitCommandResult `json:"commands,omitempty"`
}

type SplitStatusOptions struct {
	Ref   string `json:"ref"`
	Token string `json:"token,omitempty"`
}
type SplitEventOptions struct {
	Ref           string         `json:"ref"`
	Token         string         `json:"token"`
	SinceRevision int64          `json:"since_revision"`
	Event         SplitEventData `json:"event"`
}
type SplitSubtaskStatus struct {
	Name        string               `json:"name"`
	State       string               `json:"state"`
	Attempts    int                  `json:"attempts"`
	After       []string             `json:"after,omitempty"`
	Paths       []string             `json:"paths"`
	Holder      *worklock.HolderView `json:"holder,omitempty"`
	Replacement string               `json:"replacement,omitempty"`
}
type SplitStatusResult struct {
	Decisions          []string             `json:"decisions,omitempty"`
	Parent             string               `json:"parent"`
	Revision           int64                `json:"revision"`
	Subtasks           []SplitSubtaskStatus `json:"subtasks"`
	Ready              []string             `json:"ready"`
	Running            []string             `json:"running"`
	Missing            []string             `json:"missing"`
	Contradictions     []string             `json:"contradictions"`
	BudgetUsed         int                  `json:"budgetUsed"`
	BudgetRemaining    int                  `json:"budgetRemaining"`
	Generation         int                  `json:"generation"`
	FrameConfirmed     bool                 `json:"frameConfirmed"`
	RefineRunning      bool                 `json:"refineRunning"`
	Finished           bool                 `json:"finished"`
	AskUser            bool                 `json:"askUser"`
	ValidationRequired bool                 `json:"validationRequired"`
	PathCheck          *SplitEventData      `json:"pathCheck,omitempty"`
	Validation         *SplitEventData      `json:"validation,omitempty"`
}

type splitRun struct {
	tasks                                         map[string]*SplitSubtaskStatus
	order                                         []string
	events                                        []SplitEventData
	generation, validation, paths, review, intent int
	critical                                      int
	accepted                                      bool
	checksum                                      string
	replacements                                  int
	waveOpen, waveDirty                           bool
	waveReturns, waveAborted, proofReturns        map[string]bool
	waveProof                                     SplitEventData
	waveDigest                                    string
}

func splitEventLines(content string) ([]SplitEventData, error) {
	var events []SplitEventData
	fence := ""
	for _, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			mark := trim[:3]
			if fence == "" {
				fence = mark
			} else if fence == mark {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if !strings.HasPrefix(line, "<!-- k-task-split: event ") {
			continue
		}
		if !strings.HasSuffix(line, " -->") {
			return nil, splitInvalid("beschädigte Split-Ereigniszeile")
		}
		var event SplitEventData
		text := strings.TrimSuffix(strings.TrimPrefix(line, "<!-- k-task-split: event "), " -->")
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&event); err != nil {
			return nil, splitInvalid("Split-Ereignis: %v", err)
		}
		events = append(events, event)
	}
	return events, nil
}

func splitReadRun(parent splitStored, all map[string]splitStored) (*splitRun, error) {
	r := &splitRun{tasks: map[string]*SplitSubtaskStatus{}, validation: -1, paths: -1, review: -1, intent: -1}
	for _, name := range parent.header.Subtasks {
		d, ok := all[name]
		if !ok {
			return nil, splitInvalid("subtask fehlt: %s", name)
		}
		r.order = append(r.order, name)
		r.tasks[name] = &SplitSubtaskStatus{Name: name, State: "pending", After: append([]string(nil), d.header.After...), Paths: append([]string(nil), d.header.Paths...)}
	}
	events, err := splitEventLines(parent.content)
	if err != nil {
		return nil, err
	}
	// The apply-time frame marker predates all runtime events.
	for _, line := range strings.Split(parent.content, "\n") {
		if strings.HasPrefix(line, "<!-- k-task-split: frame ") && strings.HasSuffix(line, " -->") {
			r.checksum = strings.TrimSuffix(strings.TrimPrefix(line, "<!-- k-task-split: frame "), " -->")
		}
	}
	for _, e := range events {
		if err := r.apply(e); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *splitRun) apply(e SplitEventData) error {
	s := r.tasks[e.Subtask]
	switch e.Type {
	case "started":
		if s == nil || e.Holder == nil {
			return splitInvalid("started ohne subtask oder Halter")
		}
		s.State = "running"
		s.Attempts++
		s.Holder = e.Holder
		r.generation++
		r.waveOpen = true
		delete(r.waveAborted, e.Subtask)
	case "done", "failed", "aborted":
		if s == nil {
			return splitInvalid("unbekannter subtask %s", e.Subtask)
		}
		if e.Type == "aborted" {
			r.markWaveAbort(e.Subtask)
		} else if s.State == "running" {
			if r.waveReturns == nil {
				r.waveReturns = map[string]bool{}
			}
			r.waveReturns[e.Subtask] = true
		} else if e.Type == "failed" && s.State == "done" {
			// Relabeling a result after review or a red check is not a new
			// writer return. A different path claim needs a new check.
			for i := len(r.events) - 1; i >= 0; i-- {
				previous := r.events[i]
				if previous.Subtask == e.Subtask && previous.Type == "done" {
					r.waveDirty = r.waveDirty || !slices.Equal(sortedSplitPaths(previous.ChangedPaths), sortedSplitPaths(e.ChangedPaths))
					break
				}
			}
		}
		s.State = e.Type
		s.Holder = nil
		if e.Type == "aborted" {
			s.Attempts--
		}
		r.generation++
	case "retry":
		if s == nil {
			return splitInvalid("unbekannter subtask")
		}
		s.State = "pending"
	case "new-subtask":
		old := r.tasks[e.Replaces]
		if old == nil || s == nil {
			return splitInvalid("Ersatz fehlt")
		}
		old.State = "superseded"
		old.Replacement = e.Subtask
		old.Holder = nil
		r.replacements++
		r.generation++
		// A checked replacement changes the graph digest, not the bytes or
		// writer returns covered by the proof that admitted the transition.
		if e.Checksum != "" && r.waveProof.Type != "" && !r.waveOpen && !r.waveDirty {
			r.waveDigest = e.Checksum
		}
	case "path-assigned":
		if s == nil {
			return splitInvalid("unbekannter subtask")
		}
		s.Paths = append(s.Paths, e.Paths...)
		r.generation++
		r.invalidateWaveProof()
	case "user-answer":
		if s == nil {
			return splitInvalid("unbekannter subtask")
		}
		if e.Answer == "ended" {
			r.markWaveAbort(e.Subtask)
			s.State = "aborted"
			s.Attempts--
			s.Holder = nil
			r.generation++
		} else if e.Answer != "running" {
			return splitInvalid("ungültige Antwort")
		}
	case "frame-confirmed":
		r.checksum = e.Checksum
		r.generation++
		r.invalidateWaveProof()
	case "paths-checked":
		if e.Green && e.Generation == r.generation {
			r.paths = r.generation
		} else {
			r.paths = -1
		}
	case "wave-validated":
		if e.Green && e.Generation == r.generation {
			r.validation = r.generation
		} else {
			r.validation = -1
		}
		// Keep the receipt only for the adjacent pair produced by one call,
		// after the last actual writer return, even if the tree is unchanged.
		r.waveDirty = r.waveDirty || r.waveProof.Type != "" || len(r.waveReturns) != 0
		r.waveProof, r.waveDigest = SplitEventData{}, ""
		if len(r.events) > 0 && !r.hasRunningWriter() {
			p := r.events[len(r.events)-1]
			if p.Type == "paths-checked" && p.Green && p.Generation == r.generation && e.Generation == r.generation &&
				p.Checksum != "" && p.Checksum == e.Checksum && p.Tree != "" && p.Tree == e.Tree &&
				p.Root != "" && p.Root == e.Root && e.Log != "" && len(e.Commands) != 0 && len(e.Problems) == 0 &&
				!slices.ContainsFunc(e.Commands, func(c SplitCommandResult) bool { return c.ExitCode < 0 }) {
				r.waveProof, r.waveDigest = e, e.Checksum
				// Repairs under the same baseline do not erase participants
				// from earlier checked attempts in that wave.
				if r.proofReturns == nil {
					r.proofReturns = map[string]bool{}
				}
				for name := range r.waveReturns {
					r.proofReturns[name] = true
				}
				r.waveOpen, r.waveDirty, r.waveReturns, r.waveAborted = false, false, nil, nil
			}
		}
	case "review":
		r.review = r.generation
		r.critical = e.Critical
		r.accepted = false
	case "intent":
		if e.Intent {
			r.intent = r.generation
		} else {
			r.intent = -1
		}
	case "accept-critical":
		r.accepted = true
	case "wave-baseline":
		r.proofReturns = nil
	case "decision":
	default:
		return splitInvalid("unbekanntes Split-Ereignis %q", e.Type)
	}
	r.events = append(r.events, e)
	return nil
}

func sortedSplitPaths(paths []string) []string {
	out := slices.Clone(paths)
	slices.Sort(out)
	return out
}

func (r *splitRun) markWaveAbort(name string) {
	if r.waveAborted == nil {
		r.waveAborted = map[string]bool{}
	}
	r.waveAborted[name] = true
}

func (r *splitRun) invalidateWaveProof() {
	// Assignments during an open wave are checked together with its returns.
	r.waveDirty = r.waveDirty || (!r.waveOpen && r.waveProof.Type != "")
}

func (r *splitRun) resolved(name string) string {
	for i := 0; i <= len(r.tasks); i++ {
		s := r.tasks[name]
		if s == nil || s.Replacement == "" {
			return name
		}
		name = s.Replacement
	}
	return ""
}
func (r *splitRun) graph(parent string) (map[string]SplitTaskHeader, error) {
	graph := map[string]SplitTaskHeader{}
	for _, name := range r.order {
		s := r.tasks[name]
		if s.State == "superseded" {
			continue
		}
		h := SplitTaskHeader{SubtaskOf: parent, Paths: s.Paths}
		for _, before := range s.After {
			b := r.resolved(before)
			if b == "" {
				return nil, splitInvalid("Ersatzzyklus")
			}
			if b != name && !splitContains(h.After, b) {
				h.After = append(h.After, b)
			}
		}
		graph[name] = h
	}
	_, err := ValidateSplitGraph(parent, graph)
	return graph, err
}
func splitOverlap(a, b string) bool {
	a = strings.TrimSuffix(a, "/")
	b = strings.TrimSuffix(b, "/")
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func (r *splitRun) status(ref string, revision int64, current *worklock.HolderView) SplitStatusResult {
	return r.statusWithProbe(ref, revision, current, worklock.ProbeHolder)
}
func (r *splitRun) statusWithProbe(ref string, revision int64, current *worklock.HolderView, probe func(*worklock.HolderView) (string, string)) SplitStatusResult {
	result := SplitStatusResult{Parent: ref, Revision: revision, Generation: r.generation, BudgetUsed: r.replacements}
	original := len(r.tasks) - r.replacements
	result.BudgetRemaining = min(original, 5) - r.replacements
	parent := path.Base(ref)
	graph, err := r.graph(parent)
	if err != nil {
		result.Contradictions = append(result.Contradictions, err.Error())
	}
	blocked := false
	for _, name := range r.order {
		s := *r.tasks[name]
		if s.State == "running" {
			if current == nil || s.Holder == nil || !splitSameHolder(current, s.Holder) {
				state, _ := probe(s.Holder)
				switch state {
				case worklock.OrphanedYes:
					s.State = "aborted"
					s.Attempts--
				case worklock.OrphanedNo:
					blocked = true
				default:
					s.State = "unclear"
					for i := len(r.events) - 1; i >= 0; i-- {
						e := r.events[i]
						if e.Subtask != s.Name {
							continue
						}
						if e.Type == "user-answer" && e.Answer == "running" {
							s.State = "running"
						}
						break
					}
					blocked = true
					result.AskUser = result.AskUser || s.State == "unclear"
				}
			}
		}
		if s.State == "running" {
			result.Running = append(result.Running, name)
		}
		result.Subtasks = append(result.Subtasks, s)
	}
	for _, s := range result.Subtasks {
		if s.State != "done" && s.State != "superseded" {
			result.Missing = append(result.Missing, s.Name+": "+s.State)
		}
		if blocked || len(result.Contradictions) > 0 || (s.State != "pending" && s.State != "aborted") {
			continue
		}
		ready := true
		for _, b := range graph[s.Name].After {
			ready = ready && r.tasks[b].State == "done"
		}
		for _, running := range result.Subtasks {
			if running.State != "running" && running.State != "unclear" {
				continue
			}
			for _, a := range s.Paths {
				for _, b := range running.Paths {
					if splitOverlap(a, b) {
						ready = false
					}
				}
			}
		}
		if ready {
			result.Ready = append(result.Ready, s.Name)
		}
	}
	if blocked {
		result.Missing = append(result.Missing, "fremder oder unklarer Schreiber; Nutzer fragen")
	}
	if r.paths != r.generation {
		result.Missing = append(result.Missing, "aktuelle Pfadprüfung fehlt")
	}
	if r.validation != r.generation {
		result.Missing = append(result.Missing, "aktuelle grüne volle Validierung fehlt")
	}
	if r.review != r.generation {
		result.Missing = append(result.Missing, "aktuelles Review fehlt")
	}
	if r.critical > 0 && !r.accepted {
		result.Missing = append(result.Missing, "offene kritische Befunde")
	}
	if r.intent != r.generation {
		result.Missing = append(result.Missing, "Intent nicht erreicht")
	}
	result.Finished = len(result.Missing) == 0 && len(result.Contradictions) == 0
	sort.Strings(result.Ready)
	return result
}

func SplitStatusVia(ctx context.Context, projectDir string, opts SplitStatusOptions, open func(string) (*UserDocs, error)) (SplitStatusResult, error) {
	docs, err := open(projectDir)
	if err != nil {
		return SplitStatusResult{}, err
	}
	docs.splitProjectDir = projectDir
	lock := worklock.New(projectDir)
	held, err := lock.Status()
	if err != nil {
		return SplitStatusResult{}, err
	}
	var current *worklock.HolderView
	if opts.Token != "" {
		check, err := lock.Check(opts.Token, worklock.Holder{})
		if err != nil {
			return SplitStatusResult{}, err
		}
		if check.State == worklock.StateHeld {
			current = held.Holder
		}
	}
	return docs.splitStatus(ctx, opts.Ref, current)
}
func (u *UserDocs) splitLoad(ctx context.Context, ref string) (string, splitStored, map[string]splitStored, *splitRun, error) {
	all, err := u.splitInventory(ctx)
	if err != nil {
		return "", splitStored{}, nil, nil, err
	}
	file, parent, err := u.splitTarget(ref, all)
	if err != nil {
		return "", parent, nil, nil, err
	}
	if !parent.header.HasSubtasks {
		return "", parent, nil, nil, splitInvalid("kein parent task")
	}
	r, err := splitReadRun(parent, all)
	return file, parent, all, r, err
}
func (u *UserDocs) splitStatus(ctx context.Context, ref string, current *worklock.HolderView) (SplitStatusResult, error) {
	_, parent, all, r, err := u.splitLoad(ctx, ref)
	if err != nil {
		return SplitStatusResult{}, err
	}
	return u.splitStatusLoaded(ref, parent, all, r, current), nil
}

func (u *UserDocs) splitStatusLoaded(ref string, parent splitStored, all map[string]splitStored, r *splitRun, current *worklock.HolderView) SplitStatusResult {
	result := r.status(u.expandUserRef(ref), parent.revision, current)
	digest := splitStateChecksum(parent, all)
	latest := map[string]SplitEventData{}
	for _, e := range r.events {
		latest[e.Type] = e
		if e.Type == "decision" {
			result.Decisions = append(result.Decisions, e.Message)
		}
	}
	result.Ready = slices.DeleteFunc(result.Ready, func(task string) bool { return !r.waveAdmits(task, digest) })
	needsCheck := r.waveDirty || len(r.waveReturns) > 0 || (r.waveProof.Type != "" && r.waveDigest != digest)
	if e, ok := latest["paths-checked"]; ok {
		result.PathCheck = &e
	}
	if e, ok := latest["wave-validated"]; ok {
		result.Validation = &e
	}
	for _, kind := range []string{"paths-checked", "wave-validated", "review", "intent"} {
		if e, ok := latest[kind]; ok && e.Checksum != digest {
			result.Missing = append(result.Missing, "veralteter Prüfbeleg: "+kind)
			result.Finished = false
		}
	}
	if u.splitProjectDir != "" {
		var refineRunning bool
		var leaseErr error
		if u.splitRefineRunning != nil {
			refineRunning = *u.splitRefineRunning
		} else {
			refineRunning, leaseErr = splitRefineStatus(u.splitProjectDir, result.Parent)
		}
		result.RefineRunning = refineRunning
		if leaseErr != nil {
			result.Missing = append(result.Missing, "Refine-Lease nicht prüfbar: "+leaseErr.Error())
		}
		if refineRunning {
			result.Missing = append(result.Missing, "Refine läuft")
		}
		if leaseErr != nil || refineRunning {
			result.Ready = nil
			result.Finished = false
		}
		e := splitLastEvent(r, "wave-validated")
		if e.Tree != "" {
			root, _, rootErr := splitExecutionRoot(u.splitProjectDir, parent.content)
			tree := ""
			var treeErr error
			if rootErr == nil {
				tree, treeErr = splitWorktree(context.Background(), root)
			}
			for _, kind := range []string{"review", "intent"} {
				if evidence, ok := latest[kind]; ok && (evidence.Root != root || evidence.Tree != tree || rootErr != nil || treeErr != nil) {
					result.Missing = append(result.Missing, "veralteter Arbeitsbaum-Prüfbeleg: "+kind)
					result.Finished = false
				}
			}
			if (rootErr != nil || treeErr != nil || root != e.Root || tree != e.Tree) && !r.waveOpen {
				result.Missing = append(result.Missing, "Arbeitsbaum seit Validierung geändert oder nicht prüfbar")
				result.Finished = false
				result.Ready = nil
				needsCheck = true
			}
		}
	}
	unreconciledAbort := slices.ContainsFunc(result.Subtasks, func(s SplitSubtaskStatus) bool {
		return s.State == "aborted" && r.tasks[s.Name].State == "running"
	})
	result.ValidationRequired = needsCheck && len(result.Running) == 0 && !result.AskUser && !unreconciledAbort
	if result.ValidationRequired {
		result.Missing = append(result.Missing, "Pfadprüfung und volle Programmvalidierung der ruhenden Welle fehlen")
		result.Finished = false
	}
	_, sum, err := SplitFrame(parent.content)
	result.FrameConfirmed = err == nil && sum == r.checksum
	if !result.FrameConfirmed {
		result.Missing = append(result.Missing, "Rahmen geändert; Nutzer fragen")
		result.AskUser = true
		result.Finished = false
		result.Ready = nil
	}
	return result
}

func splitEventLine(e SplitEventData) (string, error) {
	data, err := json.Marshal(e)
	if err != nil {
		return "", fmt.Errorf("Ereignis: %w", err)
	}
	return "<!-- k-task-split: event " + string(data) + " -->", nil
}

// Runtime lines do not change the specification fingerprint. Any edit to the
// parent body, graph or subtask contents invalidates earlier evidence.
func splitStateChecksum(parent splitStored, all map[string]splitStored) string {
	hash := sha256.New()
	for _, line := range strings.Split(parent.content, "\n") {
		if strings.HasPrefix(line, "<!-- k-task-split: event ") || line == "## Split runtime" || strings.TrimSpace(line) == "" {
			continue
		}
		fmt.Fprintln(hash, line)
	}
	names := append([]string(nil), parent.header.Subtasks...)
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintln(hash, name)
		fmt.Fprintln(hash, all[name].content)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func splitSameHolder(a, b *worklock.HolderView) bool {
	return a != nil && b != nil && a.Number == b.Number && a.Since.Equal(b.Since)
}

func splitEvidenceCurrent(r *splitRun, parent splitStored, all map[string]splitStored, kind string) bool {
	for i := len(r.events) - 1; i >= 0; i-- {
		e := r.events[i]
		if e.Type == kind {
			return e.Green && e.Generation == r.generation && e.Checksum == splitStateChecksum(parent, all)
		}
	}
	return false
}
