package mcpserver

import (
	"context"

	"github.com/kascada/k-playbook/installer/internal/modelconfig"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const modelsTool = "k_playbook_models"

type modelsInput struct {
	ProjectDir string `json:"projectDir,omitempty" jsonschema:"Pflicht. Verzeichnis, ab dem aufwärts nach K-PLAYBOOK.yaml gesucht wird."`
}

type modelsEnvelope struct {
	OK         bool                `json:"ok"`
	Tool       string              `json:"tool"`
	ProjectDir string              `json:"projectDir"`
	Models     *modelconfig.Report `json:"models,omitempty"`
	Error      *errorEnvelope      `json:"error,omitempty"`
}

func addModelsTool(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: modelsTool, Description: "Liest die persönliche Modellzuordnung. Unter models steht derselbe Bericht wie bei k-playbook models show --json: file, present, assistants (je Assistent und Stufe agent und model oder reason), warnings und problems. Auch bei einer fehlenden oder fehlerhaften Datei ist der Bericht verfügbar. Schreibt nichts. Vertrag: " + modelconfig.Contract}, modelsToolHandler)
}

func modelsToolHandler(_ context.Context, _ *mcp.CallToolRequest, input modelsInput) (*mcp.CallToolResult, any, error) {
	dir, err := resolveProjectDir(input.ProjectDir)
	envelope := modelsEnvelope{Tool: modelsTool, ProjectDir: dir}
	if err != nil {
		envelope.Error = &errorEnvelope{Code: projectDirErrorCode(err), Message: err.Error()}
		return jsonToolResult(envelope, true), nil, nil
	}
	report := modelconfig.Load().Report()
	envelope.OK = true
	envelope.Models = &report
	return jsonToolResult(envelope, false), nil, nil
}
