package project

import (
	"context"
	"path"
	"strings"

	"github.com/kascada/k-playbook/installer/internal/worklock"
)

// ResolveLeaseTargets maps own tasks to stable conflict keys, independent of
// their open/done location. Every member of a split shares its parent's key.
func ResolveLeaseTargets(ctx context.Context, projectDir string, targets []string) ([]string, error) {
	return ResolveLeaseTargetsVia(ctx, projectDir, targets, OpenUserDocs)
}

func ResolveLeaseTargetsVia(ctx context.Context, projectDir string, targets []string, open func(string) (*UserDocs, error)) ([]string, error) {
	if len(targets) == 0 {
		return nil, splitInvalid("mindestens ein Task-Ziel erforderlich")
	}
	docs, err := open(projectDir)
	if err != nil {
		return nil, err
	}
	all, err := docs.leaseInventory(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var resolved []string
	for _, target := range targets {
		target = docs.expandUserRef(target)
		prefix := "keph:/user/" + docs.user + "/tasks/"
		if strings.HasPrefix(target, prefix+"done/") {
			target = prefix + strings.TrimPrefix(target, prefix+"done/")
		}
		file, task, err := docs.splitTarget(target, all)
		if err != nil {
			return nil, err
		}
		if task.header.SubtaskOf != "" {
			file = task.header.SubtaskOf
		}
		ref := "keph:/user/" + docs.user + "/tasks/" + file
		if !seen[ref] {
			seen[ref] = true
			resolved = append(resolved, ref)
		}
	}
	return resolved, nil
}

// Read both locations in one inventory: a waiter may still hold the old open
// reference after another run has completed the task (or its whole split).
func (u *UserDocs) leaseInventory(ctx context.Context) (map[string]splitStored, error) {
	kind, _ := u.anyKind(TaskKindName)
	entries, _, err := u.listKind(ctx, kind, u.user, true)
	if err != nil {
		return nil, err
	}
	all := map[string]splitStored{}
	for _, entry := range entries {
		read, err := u.store.Read(ctx, entry.Name)
		if err != nil {
			return nil, kephError(err)
		}
		if read.Content == nil {
			return nil, splitInvalid("%s fehlt beim Abgleich", entry.Name)
		}
		header, err := ParseSplitTaskHeader(*read.Content)
		if err != nil {
			return nil, err
		}
		file := path.Base(entry.Name)
		if _, duplicate := all[file]; duplicate {
			return nil, splitInvalid("Task zugleich offen und erledigt: %s", file)
		}
		all[file] = splitStored{*read.Content, read.Revision, header}
	}
	return all, validateSplitInventory(all)
}

func splitRefineStatus(projectDir, ref string) (bool, error) {
	status, err := worklock.New(projectDir).RefineStatus([]string{ref})
	if err != nil {
		return false, err
	}
	return status.Holder != nil && status.Holder.Orphaned != worklock.OrphanedYes, nil
}
