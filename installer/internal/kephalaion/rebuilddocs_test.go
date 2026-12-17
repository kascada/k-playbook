package kephalaion

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRebuildDocs(t *testing.T) {
	for _, tc := range []struct {
		name, reply, status, code string
		isError                   bool
	}{
		{name: "rebuilt", reply: `{"status":"rebuilt","created":1,"updated":2,"deleted":3}`, status: "rebuilt"},
		{name: "current", reply: `{"status":"current"}`, status: "current"},
		{name: "no_docs", reply: `{"status":"no_docs"}`, status: "no_docs"},
		{name: "forbidden", reply: `{"error":{"code":"forbidden"}}`, isError: true, status: "forbidden"},
		{name: "unreadable", reply: `{"status":5}`, code: "invalid_response"},
		{name: "failure", reply: `{"error":{"code":"unreachable","message":"` + testToken + `"}}`, isError: true, code: "unreachable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node, client := newSyncNode(t, "v0.8.0", func(toolCall) (bool, string, string) { return tc.isError, tc.reply, "" })
			got, err := client.RebuildDocs(context.Background())
			if tc.code != "" {
				var toolErr *ToolError
				if !errors.As(err, &toolErr) || toolErr.Code != tc.code || !strings.Contains(err.Error(), "Abhilfe:") || strings.Contains(err.Error(), testToken) {
					t.Fatal("unerwarteter Fehler beim Neubau")
				}
			} else if err != nil || got.Status != tc.status {
				t.Fatalf("Neubau: %+v, %v", got, err)
			}
			if tc.status == "rebuilt" && (got.Created != 1 || got.Updated != 2 || got.Deleted != 3) {
				t.Fatalf("Zähler: %+v", got)
			}
			calls := node.recorded()
			if len(calls) != 1 || calls[0].Name != "rebuild_docs" || calls[0].Args["collection"] != client.Address() || len(calls[0].Args) != 1 {
				t.Fatal("erwartet genau einen Neubau der Projekt-Collection")
			}
		})
	}
}
