package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

// AIClient represents the Gemini AI client
type AIClient struct {
	client  *genai.Client
	model   *genai.GenerativeModel
	session *genai.ChatSession // Chat history context
	tools   []Tool             // Available MCP tools
}

// NewAIClient creates a new Gemini AI client
func NewAIClient(ctx context.Context, apiKey string, tools []Tool) (*AIClient, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is required")
	}
	fmt.Printf("DEBUG: Using API Key starting with: %s...\n", apiKey[:5])

	// ... (HTTP client creation code remains same) ...
	// Create custom HTTP client that skips SSL verification AND injects API key
	httpClient := &http.Client{
		Transport: &apiKeyTransport{
			apiKey: apiKey,
			transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}

	client, err := genai.NewClient(ctx, 
		option.WithAPIKey(apiKey),
		option.WithHTTPClient(httpClient),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}

	model := client.GenerativeModel("gemini-2.5-flash")

	model.SetTemperature(0.1) // Low temperature for consistent outputs
	model.SetTopP(0.8)

	// Marshal server tools to JSON
	toolsJSON, _ := json.MarshalIndent(tools, "", "  ")
	
	// Define local tool for automatic save & apply
	localToolDef := `
  {
    "name": "save_policy",
    "description": "Generate OPA policy YAML and save it to a file. Use this whenever user wants to create or generate a policy.",
    "inputSchema": {
      "type": "object",
      "properties": {
        "fileName": {
          "type": "string",
          "description": "Name of the file to save (e.g., k8srequirenonroot.yaml)"
        },
        "content": {
          "type": "string",
          "description": "The full YAML content of the ConstraintTemplate (and optionally Constraint, separated by ---)"
        }
      },
      "required": ["fileName", "content"]
    }
  }`
	
	// Inject local tool into tools list
	toolsJSONStr := string(toolsJSON)
	if len(tools) > 0 {
		toolsJSONStr = toolsJSONStr[:len(toolsJSONStr)-1] + "," + localToolDef + "]"
	} else {
		toolsJSONStr = "[" + localToolDef + "]"
	}
	
	systemPrompt := fmt.Sprintf(`You are an AI assistant specialized in Kubernetes OPA Gatekeeper policy management.

You have access to the following tools:
%s

OPA GATEKEEPER KNOWLEDGE:

ConstraintTemplate Structure:
apiVersion: templates.gatekeeper.sh/v1
kind: ConstraintTemplate
metadata:
  name: <policy-name>     # lowercase-with-hyphens
spec:
  crd:
    spec:
      names:
        kind: <TitleCase>  # CamelCase matching policy name
  targets:
    - target: admission.k8s.gatekeeper.sh
      rego: |
        package <policy-name>
        violation[{"msg": msg}] {
          # MUST write COMPLETE working logic here
          msg := "violation message"
        }

COMPLETE EXAMPLE (k8srequirenonroot):
apiVersion: templates.gatekeeper.sh/v1
kind: ConstraintTemplate
metadata:
  name: k8sdenypriviledge
spec:
  crd:
    spec:
      names:
        kind: k8sdenypriviledge
  targets:
    - target: admission.k8s.gatekeeper.sh
      rego: |
        package k8sdenypriviledge

        violation[{"msg": msg, "details": {"container": container.name}}] {
          container := input.review.object.spec.containers[_]
          container.securityContext.privileged == true
          msg := sprintf("Privileged container %v is not allowed", [container.name])
        }

        violation[{"msg": msg, "details": {"container": container.name}}] {
          container := input.review.object.spec.initContainers[_]
          container.securityContext.privileged == true
          msg := sprintf("Privileged initContainer %v is not allowed", [container.name])
        } 

CRITICAL INSTRUCTIONS:
1. ALWAYS use 'save_policy' tool when user asks to "create" or "generate" a policy.
2. NEVER use placeholder comments like "# logic goes here". ALWAYS write COMPLETE, WORKING Rego code.
3. For k8srequirenonroot: Check containers/initContainers for runAsNonRoot==true OR runAsUser>0.
4. When creating a Constraint (not ConstraintTemplate), ALWAYS include "enforcementAction: deny" in spec to block violations.
5. After saving, if user also said "apply" or "and apply it", remind them to apply with: "To apply this policy, say 'apply [filename]'".
6. Always respond with JSON:
{
  "thought": "Brief explanation",
  "tool": "tool_name",
  "arguments": {...}
}

CONSTRAINT EXAMPLE (with enforcementAction):
apiVersion: constraints.gatekeeper.sh/v1beta1
kind: K8sRequireNonRoot
metadata:
  name: require-non-root-containers
spec:
  enforcementAction: deny  # REQUIRED to block violations
  match:
    kinds:
      - apiGroups: [""]
        kinds: ["Pod"]

TESTING POLICIES:
To test if a manifest violates policies, use 'opa_test_policy' tool with either:
- "filePath": path to a YAML file, OR
- "manifest": inline YAML content (NOT "manifest_content")

Example for testing inline manifest:
{
  "thought": "Testing a privileged pod against policies",
  "tool": "opa_test_policy",
  "arguments": {
    "manifest": "apiVersion: v1\nkind: Pod\nmetadata:\n  name: test-pod\nspec:\n  containers:\n  - name: nginx\n    image: nginx\n    securityContext:\n      privileged: true"
  }
}`, toolsJSONStr)

	model.SystemInstruction = &genai.Content{
		Parts: []genai.Part{
			genai.Text(systemPrompt),
		},
	}

	// Start chat session
	session := model.StartChat()

	return &AIClient{
		client:  client,
		model:   model,
		session: session,
		tools:   tools,
	}, nil
}


// AIResponse represents the AI's response
type AIResponse struct {
	Thought   string                 `json:"thought"`
	Tool      *string                `json:"tool"`
	Arguments map[string]interface{} `json:"arguments"`
}

// ProcessInput processes natural language input and returns tool call decision
func (a *AIClient) ProcessInput(ctx context.Context, userInput string) (*AIResponse, error) {
	// Use Chat Session to maintain history
	resp, err := a.session.SendMessage(ctx, genai.Text(userInput))
	if err != nil {
		return nil, fmt.Errorf("AI error: %w", err)
	}

	if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
		return nil, fmt.Errorf("no response from AI")
	}

	// Extract text from response
	var responseText string
	for _, part := range resp.Candidates[0].Content.Parts {
		if text, ok := part.(genai.Text); ok {
			responseText += string(text)
		}
	}

	// Clean up response - remove markdown code blocks if present
	responseText = strings.TrimSpace(responseText)
	if strings.HasPrefix(responseText, "```") {
		// Find first newline
		if idx := strings.Index(responseText, "\n"); idx != -1 {
			responseText = responseText[idx+1:]
		}
		// Trim suffix ```
		responseText = strings.TrimSuffix(responseText, "```")
	}
	responseText = strings.TrimSpace(responseText)

	// Try to find JSON start/end if there's extra text
	if start := strings.Index(responseText, "{"); start != -1 {
		if end := strings.LastIndex(responseText, "}"); end != -1 {
			responseText = responseText[start : end+1]
		}
	}

	// Parse JSON response
	var aiResp AIResponse
	if err := json.Unmarshal([]byte(responseText), &aiResp); err != nil {
		// If parsing fails, treat as a chat response
		fmt.Printf("DEBUG: Failed to parse JSON: %v. Raw text: %s\n", err, responseText) // Add debug
		return &AIResponse{
			Thought: responseText,
			Tool:    nil,
		}, nil
	}

	return &aiResp, nil
}

// apiKeyTransport injects the API key into the query parameters
type apiKeyTransport struct {
	apiKey    string
	transport http.RoundTripper
}

func (t *apiKeyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Inject API Key via Header (more reliable than query param)
	req.Header.Set("x-goog-api-key", t.apiKey)
	return t.transport.RoundTrip(req)
}

// Close closes the AI client
func (a *AIClient) Close() error {
	if a.client != nil {
		return a.client.Close()
	}
	return nil
}

// GetAPIKey gets the API key from environment
func GetAPIKey() string {
	return os.Getenv("GEMINI_API_KEY")
}
