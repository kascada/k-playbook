package project

import (
	"context"
	"encoding/json"
	"strings"
)

// TodoListOptions werden von CLI und MCP identisch ausgewertet.
type TodoListOptions struct {
	IDs         []int  `json:"ids,omitempty"`
	Full        bool   `json:"full,omitempty"`
	IncludeDone bool   `json:"includeDone,omitempty"`
	OnlyDone    bool   `json:"onlyDone,omitempty"`
	Search      string `json:"search,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	After       int    `json:"after,omitempty"`
}

type TodoListNext struct {
	After int `json:"after"`
}
type TodoListPage struct {
	Todos     []map[string]any `json:"todos"`
	Truncated bool             `json:"truncated"`
	Next      *TodoListNext    `json:"next,omitempty"`
}

func ListTodoPage(ctx context.Context, projectDir string, opts TodoListOptions) (TodoListPage, error) {
	page := TodoListPage{Todos: []map[string]any{}}
	if opts.Limit < 0 || opts.Limit > 200 || opts.After < 0 {
		return page, docRefErrorf(DocCodeInvalidInput, "limit muss zwischen 1 und 200 liegen; after darf nicht negativ sein")
	}
	limit := opts.Limit
	if limit == 0 {
		limit = 200
	}
	ids := map[int]bool{}
	for _, id := range opts.IDs {
		if id < 1 {
			return page, docRefErrorf(DocCodeInvalidInput, "ids müssen positiv sein")
		}
		ids[id] = true
	}
	todos, err := listTodos(ctx, projectDir, func(e todoEntry) bool {
		if e.done && !opts.IncludeDone && !opts.OnlyDone || opts.OnlyDone && !e.done {
			return false
		}
		if len(ids) > 0 && !ids[e.todo.ID] {
			return false
		}
		needle := strings.ToLower(strings.TrimSpace(opts.Search))
		return strings.Contains(strings.ToLower(e.todo.Title+"\n"+e.todo.Summary+"\n"+e.todo.Text), needle)
	})
	if err != nil {
		return page, err
	}
	size := 0
	for _, todo := range todos {
		if todo.ID <= opts.After {
			continue
		}
		item := map[string]any{"id": todo.ID, "title": todo.Title, "summary": todo.Summary}
		if todo.Problem != "" {
			item["problem"] = todo.Problem
		}
		if opts.Full || len(ids) > 0 {
			item["text"] = todo.Text
			item["origin"] = todo.Origin
			item["created"] = todo.Created
			if todo.Done != "" {
				item["done"] = todo.Done
			}
			if todo.DoneMigrated {
				item["doneMigrated"] = true
			}
		}
		encoded, _ := json.Marshal(item)
		if len(page.Todos) > 0 && (len(page.Todos) >= limit || size+len(encoded) > 15000) {
			page.Truncated = true
			page.Next = &TodoListNext{After: page.Todos[len(page.Todos)-1]["id"].(int)}
			break
		}
		page.Todos = append(page.Todos, item)
		size += len(encoded)
	}
	return page, nil
}
