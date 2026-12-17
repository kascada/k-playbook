package kephalaion

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const RebuildDocsTimeout = time.Minute

type DocsRebuild struct {
	Status  string `json:"status"`
	Created int    `json:"created"`
	Updated int    `json:"updated"`
	Deleted int    `json:"deleted"`
}

// RebuildDocs versucht den Neubau einmal. forbidden bezeichnet eine Collection
// mit Quelle und bestätigt ebenso wie no_docs keinen Neubau.
func (c *Client) RebuildDocs(ctx context.Context) (DocsRebuild, error) {
	const tool = "rebuild_docs"
	ctx, cancel := context.WithTimeout(ctx, RebuildDocsTimeout)
	defer cancel()
	fail := func(code, message string) (DocsRebuild, error) {
		return DocsRebuild{}, &ToolError{Tool: tool, Code: redact(code, c.token), Message: redact(fmt.Sprintf(
			"Navigationsindex für %s nicht bestätigt: %s. Abhilfe: rebuild_docs über MCP oder kephalaion hub collection rebuild-docs %s aufrufen.",
			c.address, clause(message), strings.TrimPrefix(c.address, c.hub+":")), c.token)}
	}
	session, err := openSession(ctx, newRPC(c.endpoint, maxResponseBytes, RebuildDocsTimeout), c.hub, c.account, c.token)
	if err != nil {
		return fail(CodeNodeUnreachable, err.Error())
	}
	result, err := session.call(ctx, tool, map[string]any{"collection": c.address})
	if err != nil {
		return fail(CodeNodeUnreachable, err.Error())
	}
	if result.IsError {
		err := c.toolFailure(tool, result)
		if err.Code == "forbidden" {
			return DocsRebuild{Status: "forbidden"}, nil
		}
		return fail(err.Code, err.Message)
	}
	var reply DocsRebuild
	if json.Unmarshal(result.Structured, &reply) == nil {
		switch reply.Status {
		case "rebuilt", "current", "no_docs":
			return reply, nil
		}
	}
	return fail("invalid_response", "Die Antwort des Nodes auf rebuild_docs ist nicht lesbar")
}
