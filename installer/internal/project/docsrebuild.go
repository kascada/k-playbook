package project

import (
	"context"
	"fmt"

	"github.com/kascada/k-playbook/installer/internal/kephalaion"
)

// DocsRebuildResult ist vom Schreibergebnis getrennt: Ein Neubaufehler
// erzeugt eine Warnung, macht aber keine bestätigte Änderung rückgängig.
type DocsRebuildResult struct {
	*kephalaion.DocsRebuild
	Code    string `json:"code,omitempty"`
	Warning string `json:"warning,omitempty"`
}

func (r *DocsRebuildResult) Summary() string {
	if r == nil {
		return ""
	}
	if r.Warning != "" {
		return "Warnung: " + r.Warning
	}
	switch r.Status {
	case "no_docs":
		return "Navigationsindex: no_docs (kein docs/-Verzeichnis)"
	case "forbidden":
		return "Navigationsindex: forbidden (Collection mit Quelle, kein Neubau)"
	default:
		return fmt.Sprintf("Navigationsindex: %s (%d angelegt, %d ersetzt, %d gelöscht)", r.Status, r.Created, r.Updated, r.Deleted)
	}
}

func rebuildChangedDocs(ctx context.Context, store any, changed bool) *DocsRebuildResult {
	if !changed {
		return nil
	}
	// Die produktiven Stores sind Kephalaion-Clients. Reine Test-Stores
	// können die Fähigkeit weglassen oder einen Neubau nachstellen.
	rebuilder, ok := store.(interface {
		RebuildDocs(context.Context) (kephalaion.DocsRebuild, error)
	})
	if !ok {
		return nil
	}
	// Bestätigte Änderungen bleiben auch nach Abbruch eines späteren
	// Schreibversuchs bestehen. Der Client begrenzt den Neubau selbst.
	rebuilt, err := rebuilder.RebuildDocs(context.WithoutCancel(ctx))
	if err != nil {
		return &DocsRebuildResult{Code: kephalaion.ErrorCode(err), Warning: err.Error()}
	}
	return &DocsRebuildResult{DocsRebuild: &rebuilt}
}

func docsChanged(status string) bool {
	return status == DocsCreated || status == DocsWritten || status == DocsDeleted
}
