package claude

import (
	"context"
	"encoding/json"
	"fmt"
)

// ToolAnnotations contains MCP tool annotations providing hints about tool behavior.
type ToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    *bool  `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool  `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool  `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool  `json:"openWorldHint,omitempty"`
}

// SdkMcpTool defines an in-process MCP tool that runs within the Go application.
type SdkMcpTool struct {
	// Name is the unique identifier for the tool.
	Name string

	// Description is a human-readable description of what the tool does.
	Description string

	// InputSchema is the JSON Schema defining the tool's input parameters.
	InputSchema json.RawMessage

	// Annotations contains optional MCP tool annotations.
	Annotations *ToolAnnotations

	// Handler is the function that executes the tool.
	Handler func(ctx context.Context, input json.RawMessage) (string, error)
}

// MCPSdkServerConfig represents an in-process SDK MCP server configuration.
// It implements the MCPServerConfig interface.
type MCPSdkServerConfig struct {
	Type    string        `json:"type"`    // always "sdk"
	Name    string        `json:"name"`    // server name
	Version string        `json:"version"` // server version
	Tools   []*SdkMcpTool `json:"-"`       // not serialized, used internally
}

// mcpServerType implements MCPServerConfig.
func (MCPSdkServerConfig) mcpServerType() string { return "sdk" }

// NewMCPTool creates an SdkMcpTool with the given parameters.
//
// The inputSchema parameter can be:
//   - A json.RawMessage containing a JSON Schema
//   - A map or struct that will be marshaled to JSON
//   - nil for tools with no input parameters
func NewMCPTool(
	name, description string,
	inputSchema any,
	handler func(ctx context.Context, input json.RawMessage) (string, error),
) *SdkMcpTool {
	var schema json.RawMessage

	switch v := inputSchema.(type) {
	case json.RawMessage:
		schema = v
	case []byte:
		schema = json.RawMessage(v)
	case nil:
		schema = json.RawMessage(`{"type":"object","properties":{}}`)
	default:
		data, err := json.Marshal(v)
		if err != nil {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		} else {
			schema = json.RawMessage(data)
		}
	}

	return &SdkMcpTool{
		Name:        name,
		Description: description,
		InputSchema: schema,
		Handler:     handler,
	}
}

// CreateSDKMCPServer creates an MCP server configuration for in-process tools.
//
// Unlike external MCP servers that run as separate processes, SDK MCP servers
// run directly in the Go application's process.
func CreateSDKMCPServer(name string, version string, tools ...*SdkMcpTool) *MCPSdkServerConfig {
	if version == "" {
		version = "1.0.0"
	}
	return &MCPSdkServerConfig{
		Type:    "sdk",
		Name:    name,
		Version: version,
		Tools:   tools,
	}
}

// handleSDKMCPRequest processes an MCP JSON-RPC request for an in-process SDK server.
func handleSDKMCPRequest(ctx context.Context, server *MCPSdkServerConfig, message map[string]any) (map[string]any, error) {
	method, _ := message["method"].(string)
	msgID := message["id"]
	params, _ := message["params"].(map[string]any)

	switch method {
	case "initialize":
		return map[string]any{
			"jsonrpc": "2.0",
			"id":      msgID,
			"result": map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    server.Name,
					"version": server.Version,
				},
			},
		}, nil

	case "tools/list":
		toolsList := make([]map[string]any, 0, len(server.Tools))
		for _, t := range server.Tools {
			toolData := map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"inputSchema": json.RawMessage(t.InputSchema),
			}
			if t.Annotations != nil {
				annData, err := json.Marshal(t.Annotations)
				if err == nil {
					toolData["annotations"] = json.RawMessage(annData)
				}
			}
			toolsList = append(toolsList, toolData)
		}
		return map[string]any{
			"jsonrpc": "2.0",
			"id":      msgID,
			"result": map[string]any{
				"tools": toolsList,
			},
		}, nil

	case "tools/call":
		toolName, _ := params["name"].(string)
		arguments := params["arguments"]

		var tool *SdkMcpTool
		for _, t := range server.Tools {
			if t.Name == toolName {
				tool = t
				break
			}
		}
		if tool == nil {
			return map[string]any{
				"jsonrpc": "2.0",
				"id":      msgID,
				"error": map[string]any{
					"code":    -32601,
					"message": fmt.Sprintf("Tool '%s' not found", toolName),
				},
			}, nil
		}

		argBytes, err := json.Marshal(arguments)
		if err != nil {
			return map[string]any{
				"jsonrpc": "2.0",
				"id":      msgID,
				"error": map[string]any{
					"code":    -32603,
					"message": fmt.Sprintf("failed to marshal arguments: %v", err),
				},
			}, nil
		}

		result, err := tool.Handler(ctx, json.RawMessage(argBytes))
		if err != nil {
			return map[string]any{
				"jsonrpc": "2.0",
				"id":      msgID,
				"result": map[string]any{
					"content": []map[string]any{
						{"type": "text", "text": err.Error()},
					},
					"isError": true,
				},
			}, nil
		}

		return map[string]any{
			"jsonrpc": "2.0",
			"id":      msgID,
			"result": map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": result},
				},
			},
		}, nil

	case "notifications/initialized":
		return map[string]any{
			"jsonrpc": "2.0",
			"result":  map[string]any{},
		}, nil

	default:
		return map[string]any{
			"jsonrpc": "2.0",
			"id":      msgID,
			"error": map[string]any{
				"code":    -32601,
				"message": fmt.Sprintf("Method '%s' not found", method),
			},
		}, nil
	}
}
