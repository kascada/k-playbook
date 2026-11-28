package project

import (
	"context"
	"strings"
	"testing"
)

func TestTodoFields(t *testing.T) {
	root := todoProject(t)
	store := newFakeTodoStore()
	useTodoStore(t, store)
	ctx := context.Background()
	for _, tc := range []struct{ title, summary, text string }{
		{"", "", ""}, {strings.Repeat("ä", 101), "", ""},
		{"a\nb", "", ""}, {"Titel", strings.Repeat("x", 301), ""},
		{"Titel", "a\nb", ""}, {"Titel", "", "Text"},
	} {
		_, err := AddTodo(ctx, root, tc.title, "", tc.summary, tc.text)
		wantCode(t, err, DocCodeInvalidInput)
	}
	todo, err := AddTodo(ctx, root, "Titel: # Test", "", "Kurz", "Langer Text")
	if err != nil {
		t.Fatal(err)
	}
	if todo.Title != "Titel: # Test" || todo.Summary != "Kurz" || todo.Text != "Langer Text" {
		t.Fatal(todo)
	}
	blank := ""
	_, err = UpdateTodo(ctx, root, todo.ID, nil, nil, nil, nil, &blank)
	wantCode(t, err, DocCodeInvalidInput)
	updated, err := UpdateTodo(ctx, root, todo.ID, &blank, nil, nil, nil, &blank)
	if err != nil || updated.Text != "" || updated.Summary != "" {
		t.Fatalf("%+v %v", updated, err)
	}
	doc := todoDoc{Title: "Titel", Summary: "Kurz", extra: []string{"custom: value"}}
	encoded := composeTodoDoc(doc)
	if !strings.Contains(encoded, "title: \"Titel\"") || !strings.Contains(encoded, "summary: \"Kurz\"") {
		t.Fatal(encoded)
	}
	decoded := parseTodoDoc(encoded)
	if decoded.Title != doc.Title || decoded.Summary != doc.Summary || len(decoded.extra) != 1 {
		t.Fatal(decoded)
	}
}
