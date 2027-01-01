package project

import (
	"context"
	"fmt"
	"strings"
)

func (u *UserDocs) briefingTaskProgress(ctx context.Context, doc *BriefingDoc) {
	read, err := u.store.Read(ctx, strings.TrimPrefix(doc.Ref, "keph:/"))
	if err != nil || read.Content == nil {
		return
	}
	header, err := ParseSplitTaskHeader(*read.Content)
	if err != nil || !header.HasSubtasks {
		return
	}
	status, err := u.splitStatus(ctx, doc.Ref, nil)
	if err != nil {
		doc.WaitReason = err.Error()
		return
	}
	done := 0
	for _, subtask := range status.Subtasks {
		if subtask.State == "done" || subtask.State == "superseded" {
			done++
		}
	}
	doc.Progress = fmt.Sprintf("%d/%d subtasks erledigt", done, len(status.Subtasks))
	switch {
	case status.RefineRunning:
		doc.WaitReason = "Refine läuft"
	case len(status.Contradictions) > 0:
		doc.WaitReason = strings.Join(status.Contradictions, "; ")
	case status.AskUser:
		doc.WaitReason = "Nutzerentscheidung nötig"
	case len(status.Running) > 0:
		doc.WaitReason = fmt.Sprintf("%d subtasks laufen", len(status.Running))
	case len(status.Ready) > 0:
		doc.WaitReason = fmt.Sprintf("%d subtasks bereit", len(status.Ready))
	case len(status.Missing) > 0:
		doc.WaitReason = strings.Join(status.Missing, "; ")
	}
}
