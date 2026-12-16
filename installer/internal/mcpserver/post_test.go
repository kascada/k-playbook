package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kascada/k-playbook/installer/internal/project"
)

// postReply ist die Antwort der Post-Werkzeuge, wie ein Client sie liest.
type postReply struct {
	OK         bool           `json:"ok"`
	Ref        string         `json:"ref"`
	ID         string         `json:"id"`
	Zugestellt *bool          `json:"zugestellt"`
	Number     int            `json:"number"`
	Revision   int64          `json:"revision"`
	Post       *project.Post  `json:"post"`
	Items      []project.Post `json:"items"`
	Unread     int            `json:"unread"`
	Changed    *bool          `json:"changed"`
	Deleted    bool           `json:"deleted"`
	Error      *errorEnvelope `json:"error"`
}

func decodePostReply(t *testing.T, result *mcp.CallToolResult) (postReply, string) {
	t.Helper()
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("Inhalt ist kein Text: %#v", result.Content[0])
	}
	var reply postReply
	if err := json.Unmarshal([]byte(text.Text), &reply); err != nil {
		t.Fatalf("Antwort ist kein JSON: %v — %s", err, text.Text)
	}
	return reply, text.Text
}

// Über MCP sendet immer eine KI: von ki, client aus dem Parameter; an die
// eigene Collection direkt, an eine andere in den Ausgang.
func TestPostWerkzeugSenden(t *testing.T) {
	root, store := newFeedbackProject(t)
	ctx := context.Background()
	input := postSendInput{ProjectDir: root, Sorte: "nachricht", An: "kamran", Title: "Hallo", Body: "Text.",
		Sitzung: "s-1", Modell: "claude-opus-5-5"}
	result, _, _ := postSendTool(ctx, nil, input)
	if reply, text := decodePostReply(t, result); reply.OK || reply.Error.Code != "invalid_input" || !strings.Contains(text, "client") {
		t.Fatalf("ohne client: %s", text)
	}
	input.Client = "claude-code"
	result, _, _ = postSendTool(ctx, nil, input)
	sent, text := decodePostReply(t, result)
	if !sent.OK || sent.Ref != "keph:/user/kamran/inbox/001-hallo.md" || sent.Zugestellt == nil || !*sent.Zugestellt ||
		sent.Post == nil || sent.Post.Von != "ki" || sent.Post.Client != "claude-code" || !project.IsULID(sent.ID) {
		t.Fatalf("an sich selbst: %s", text)
	}
	input.Ziel = "vm:omni"
	result, _, _ = postSendTool(ctx, nil, input)
	sent, text = decodePostReply(t, result)
	if !sent.OK || sent.Zugestellt == nil || *sent.Zugestellt || sent.Ref != "keph:/queue/post/"+sent.ID+".md" {
		t.Fatalf("an andere Collection: %s", text)
	}
	if _, ok := store.Content("queue/post/" + sent.ID + ".md"); !ok {
		t.Errorf("Ausgang fehlt: %v", store.Names())
	}
}

// Listen, Lesen, Ablegen und Löschen über MCP; ohne supersede kommt
// forbidden, ref und number zugleich ist ein Eingabefehler.
func TestPostWerkzeugeEingang(t *testing.T) {
	root, store := newFeedbackProject(t)
	ctx := context.Background()
	for _, title := range []string{"Eins", "Zwei"} {
		input := postSendInput{ProjectDir: root, Sorte: "nachricht", An: "kamran", Title: title, Body: "Text " + title,
			Sitzung: "s-1", Modell: "m", Client: "c"}
		if result, _, _ := postSendTool(ctx, nil, input); result.IsError {
			t.Fatalf("senden: %v", result.Content)
		}
	}
	result, _, _ := postListTool(ctx, nil, postListInput{ProjectDir: root})
	listed, text := decodePostReply(t, result)
	if !listed.OK || listed.Unread != 2 || len(listed.Items) != 2 || listed.Items[0].Body != "" {
		t.Fatalf("list: %s", text)
	}
	result, _, _ = postReadTool(ctx, nil, postTargetInput{ProjectDir: root, Number: 2})
	read, text := decodePostReply(t, result)
	if !read.OK || read.Post == nil || read.Post.Body != "Text Zwei" {
		t.Fatalf("read: %s", text)
	}
	result, _, _ = postReadTool(ctx, nil, postTargetInput{ProjectDir: root, Number: 2, Ref: "keph:/x"})
	if reply, text := decodePostReply(t, result); reply.OK || reply.Error.Code != "invalid_input" {
		t.Fatalf("ref und number: %s", text)
	}
	result, _, _ = postDoneTool(ctx, nil, postTargetInput{ProjectDir: root, Number: 1, SinceRevision: listed.Items[0].Revision})
	done, text := decodePostReply(t, result)
	if !done.OK || done.Changed == nil || !*done.Changed || done.Ref != "keph:/user/kamran/inbox/done/001-eins.md" {
		t.Fatalf("done: %s", text)
	}
	result, _, _ = postDeleteTool(ctx, nil, postTargetInput{ProjectDir: root, Ref: "keph:/user/~/inbox/002-zwei.md"})
	deleted, text := decodePostReply(t, result)
	if !deleted.OK || !deleted.Deleted {
		t.Fatalf("delete: %s", text)
	}
	if names := store.Names(); len(names) != 1 || names[0] != "user/kamran/inbox/done/001-eins.md" {
		t.Errorf("übrig: %v", names)
	}

	project.OpenFeedbackStore = func(string) (project.FeedbackStore, project.FeedbackIdentity, error) {
		return store, project.FeedbackIdentity{User: "kamran", Account: "kamran-wsl", Address: "vm:test",
			Rights: []string{"read", "write"}}, nil
	}
	result, _, _ = postDeleteTool(ctx, nil, postTargetInput{ProjectDir: root, Number: 1})
	if reply, text := decodePostReply(t, result); reply.OK || reply.Error.Code != "forbidden" || !strings.Contains(text, "supersede") {
		t.Fatalf("ohne supersede: %s", text)
	}
}
