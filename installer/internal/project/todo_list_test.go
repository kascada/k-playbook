package project

import (
	"context"
	"strings"
	"testing"
)

func TestTodoListPage(t *testing.T) {
	root := todoProject(t)
	store := newFakeTodoStore()
	useTodoStore(t, store)
	ctx := context.Background()
	for _, title := range []string{"Alpha", "Beta", "Gamma"} {
		if _, err := AddTodo(ctx, root, title, "Quelle", "Kurz", strings.Repeat("body", 2300)); err != nil {
			t.Fatal(err)
		}
	}
	_, err := UpdateTodo(ctx, root, 3, nil, boolPtr(true), nil)
	if err != nil {
		t.Fatal(err)
	}
	page, err := ListTodoPage(ctx, root, TodoListOptions{})
	if err != nil || len(page.Todos) != 2 || len(page.Todos[0]) != 3 {
		t.Fatalf("%+v %v", page, err)
	}
	page, err = ListTodoPage(ctx, root, TodoListOptions{IDs: []int{1, 2, 3}, Search: "BODY", IncludeDone: true})
	if err != nil || !page.Truncated || len(page.Todos) != 1 || page.Next.After != 1 || page.Todos[0]["origin"] != "Quelle" {
		t.Fatalf("%+v %v", page, err)
	}
	page, err = ListTodoPage(ctx, root, TodoListOptions{IDs: []int{1, 2, 3}, Search: "body", IncludeDone: true, After: page.Next.After})
	if err != nil || page.Todos[0]["id"] != 2 {
		t.Fatalf("%+v %v", page, err)
	}
	page, err = ListTodoPage(ctx, root, TodoListOptions{Search: "gamma", IncludeDone: true, Full: true})
	if err != nil || len(page.Todos) != 1 || page.Todos[0]["done"] == "" {
		t.Fatalf("%+v %v", page, err)
	}
	page, err = ListTodoPage(ctx, root, TodoListOptions{IDs: []int{1, 2}, Search: "Kurz", Limit: 1})
	if err != nil || !page.Truncated || page.Next.After != 1 {
		t.Fatalf("%+v %v", page, err)
	}
}
