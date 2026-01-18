package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
)

// JSONRPCRequest represents a JSON-RPC 2.0 request
type JSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// JSONRPCResponse represents a JSON-RPC 2.0 response
type JSONRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id,omitempty"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
}

// RPCError represents a JSON-RPC error
type RPCError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// Tool represents an MCP tool
type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// MCPServer represents the MCP server
type MCPServer struct {
	name       string
	version    string
	k8sManager *K8sManager
	tools      []Tool
}

// NewMCPServer creates a new MCP server
func NewMCPServer(name, version string, k8sManager *K8sManager) *MCPServer {
	server := &MCPServer{
		name:       name,
		version:    version,
		k8sManager: k8sManager,
	}
	server.registerTools()
	return server
}

// registerTools registers all available OPA tools
func (s *MCPServer) registerTools() {
	s.tools = []Tool{
		{
			Name:        "opa_apply_policy",
			Description: "Apply an OPA Gatekeeper policy from a YAML file path. The server will read the file and apply it to the cluster.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"filePath": map[string]interface{}{
						"type":        "string",
						"description": "Path to the YAML file containing the policy (ConstraintTemplate or Constraint)",
					},
				},
				"required": []string{"filePath"},
			},
		},
		{
			Name:        "opa_list_constraint_templates",
			Description: "List all OPA Gatekeeper ConstraintTemplates in the cluster",
			InputSchema: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			},
		},
		{
			Name:        "opa_list_constraints",
			Description: "List all OPA Gatekeeper Constraints in the cluster",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"kind": map[string]interface{}{
						"type":        "string",
						"description": "Optional: Filter by constraint kind (e.g., K8sRequiredLabels)",
					},
				},
			},
		},
		{
			Name:        "opa_delete_policy",
			Description: "Delete an OPA Gatekeeper policy (ConstraintTemplate or Constraint)",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"kind": map[string]interface{}{
						"type":        "string",
						"description": "Kind of resource: 'ConstraintTemplate' or the constraint kind",
					},
					"name": map[string]interface{}{
						"type":        "string",
						"description": "Name of the policy to delete",
					},
				},
				"required": []string{"kind", "name"},
			},
		},
		{
			Name:        "opa_test_policy",
			Description: "Test a manifest against OPA policies using dry-run. Provide either filePath OR manifest (inline YAML).",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"filePath": map[string]interface{}{
						"type":        "string",
						"description": "Path to the YAML manifest to test (optional if manifest is provided)",
					},
					"manifest": map[string]interface{}{
						"type":        "string",
						"description": "Inline YAML manifest to test (optional if filePath is provided)",
					},
				},
			},
		},
		{
			Name:        "opa_get_violations",
			Description: "Get current policy violations in the cluster",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"namespace": map[string]interface{}{
						"type":        "string",
						"description": "Optional: Filter by namespace",
					},
				},
			},
		},
	}
}

// HandleRequest handles an incoming MCP request
func (s *MCPServer) HandleRequest(ctx context.Context, req *JSONRPCRequest) *JSONRPCResponse {
	response := &JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
	}

	switch req.Method {
	case "initialize":
		response.Result = s.handleInitialize()
	case "initialized":
		response.Result = map[string]interface{}{}
	case "tools/list":
		response.Result = s.handleToolsList()
	case "tools/call":
		result, err := s.handleToolCall(ctx, req.Params)
		if err != nil {
			response.Error = &RPCError{
				Code:    -32603,
				Message: err.Error(),
			}
		} else {
			response.Result = result
		}
	default:
		response.Error = &RPCError{
			Code:    -32601,
			Message: fmt.Sprintf("Method not found: %s", req.Method),
		}
	}

	return response
}

func (s *MCPServer) handleInitialize() interface{} {
	return map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"capabilities": map[string]interface{}{
			"tools": map[string]interface{}{},
		},
		"serverInfo": map[string]interface{}{
			"name":    s.name,
			"version": s.version,
		},
	}
}

func (s *MCPServer) handleToolsList() interface{} {
	return map[string]interface{}{
		"tools": s.tools,
	}
}

func (s *MCPServer) handleToolCall(ctx context.Context, params json.RawMessage) (interface{}, error) {
	var callParams struct {
		Name      string                 `json:"name"`
		Arguments map[string]interface{} `json:"arguments"`
	}

	if err := json.Unmarshal(params, &callParams); err != nil {
		return nil, fmt.Errorf("invalid tool call params: %w", err)
	}

	log.Printf("Tool call: %s with args: %v", callParams.Name, callParams.Arguments)

	var result string
	var err error

	switch callParams.Name {
	case "opa_apply_policy":
		filePath, _ := callParams.Arguments["filePath"].(string)
		result, err = s.k8sManager.ApplyFromFile(ctx, filePath)

	case "opa_list_constraint_templates":
		result, err = s.k8sManager.ListConstraintTemplates(ctx)

	case "opa_list_constraints":
		kind, _ := callParams.Arguments["kind"].(string)
		result, err = s.k8sManager.ListConstraints(ctx, kind)

	case "opa_delete_policy":
		kind, _ := callParams.Arguments["kind"].(string)
		name, _ := callParams.Arguments["name"].(string)
		result, err = s.k8sManager.DeletePolicy(ctx, kind, name)

	case "opa_test_policy":
		filePath, _ := callParams.Arguments["filePath"].(string)
		manifest, _ := callParams.Arguments["manifest"].(string)
		result, err = s.k8sManager.TestPolicy(ctx, filePath, manifest)

	case "opa_get_violations":
		namespace, _ := callParams.Arguments["namespace"].(string)
		result, err = s.k8sManager.GetViolations(ctx, namespace)

	default:
		return nil, fmt.Errorf("unknown tool: %s", callParams.Name)
	}

	if err != nil {
		return map[string]interface{}{
			"content": []map[string]interface{}{
				{
					"type": "text",
					"text": fmt.Sprintf("❌ Error: %v", err),
				},
			},
			"isError": true,
		}, nil
	}

	return map[string]interface{}{
		"content": []map[string]interface{}{
			{
				"type": "text",
				"text": result,
			},
		},
	}, nil
}
