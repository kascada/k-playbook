package project

import (
	"context"
	"strings"
)

// moveSplitChildren resumes an interrupted move without rolling back or writing
// document contents. The parent stays at its source until all children arrived.
func (u *UserDocs) moveSplitChildren(ctx context.Context, dir, file string, parent splitStored, toDone bool) error {
	all, err := u.splitInventoryRead(ctx)
	if err != nil {
		return err
	}
	type pendingMove struct{ from, to string }
	var pending []pendingMove
	graph := map[string]SplitTaskHeader{}
	for _, child := range parent.header.Subtasks {
		if !splitSubtaskFilename.MatchString(child) {
			return splitInvalid("ungültiger subtask-Dateiname: %q", child)
		}
		if _, duplicate := graph[child]; duplicate {
			return splitInvalid("%s: doppelter subtask %s", file, child)
		}
		from, to := dir+"/"+child, dir+"/"+docDoneDir+"/"+child
		if !toDone {
			from, to = to, from
		}
		source, err := u.store.Read(ctx, from)
		if err != nil {
			return kephError(err)
		}
		target, err := u.store.Read(ctx, to)
		if err != nil {
			return kephError(err)
		}
		if source.Content != nil && target.Content != nil {
			return splitInvalid("%s: Quelle und Ziel belegt; keine Inhalte überschrieben", child)
		}
		read := source
		if read.Content == nil {
			read = target
		} else {
			pending = append(pending, pendingMove{from, to})
		}
		if read.Content == nil {
			return splitInvalid("%s: subtask %s fehlt", file, child)
		}
		header, err := ParseSplitTaskHeader(*read.Content)
		if err != nil {
			return err
		}
		graph[child] = header
		all[child] = splitStored{content: *read.Content, revision: read.Revision, header: header}
	}
	if _, err := ValidateSplitGraph(file, graph); err != nil {
		return err
	}
	// Validate the complete logical source inventory, not the partially moved
	// physical one. All ordinary graph and completion checks still apply.
	all[file] = parent
	if err := validateSplitInventory(all); err != nil {
		return err
	}
	if toDone {
		run, err := splitReadRun(parent, all)
		if err != nil {
			return err
		}
		status := u.splitStatusLoaded("keph:/"+dir+"/"+file, parent, all, run, nil)
		if !status.Finished {
			return splitInvalid("Verbund nicht fertig: %s", strings.Join(status.Missing, "; "))
		}
	}
	for _, move := range pending {
		if _, err := u.store.Rename(ctx, move.from, move.to); err != nil {
			return kephError(err)
		}
	}
	return nil
}
