package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	// Parse flags
	serverPath := flag.String("server", "", "Path to MCP server executable")
	flag.Parse()

	if *serverPath == "" {
		*serverPath = "../mcp-server/mcp-server.exe"
		if _, err := os.Stat(*serverPath); os.IsNotExist(err) {
			*serverPath = "./mcp-server.exe"
		}
	}

	ctx := context.Background()

	fmt.Println("╔══════════════════════════════════════════════════════════════╗")
	fmt.Println("║     MCP Kubernetes OPA Client v1.0.0                         ║")
	fmt.Println("║     AI-Powered by Gemini                                     ║")
	fmt.Println("║     Type 'help' for commands, 'exit' to quit                 ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Create MCP client
	mcpClient, err := NewMCPClient(*serverPath)
	if err != nil {
		fmt.Printf("❌ Failed to connect to MCP server: %v\n", err)
		fmt.Println("Make sure mcp-server is built and accessible.")
		os.Exit(1)
	}
	defer mcpClient.Close()

	// Initialize MCP connection
	if err := mcpClient.Initialize(); err != nil {
		fmt.Printf("❌ Failed to initialize MCP: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ Connected to MCP Server")

	// Get available tools
	tools, err := mcpClient.ListTools()
	if err != nil {
		fmt.Printf("❌ Failed to list tools: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("🔧 Loaded %d tools\n", len(tools))

	// Initialize AI client
	apiKey := GetAPIKey()
	var aiClient *AIClient
	if apiKey != "" {
		aiClient, err = NewAIClient(ctx, apiKey, tools)
		if err != nil {
			fmt.Printf("⚠️ AI not available: %v\n", err)
			fmt.Println("   Falling back to manual mode. Set GEMINI_API_KEY for AI features.")
		} else {
			fmt.Println("🤖 AI Assistant ready (Gemini)")
		}
	} else {
		fmt.Println("⚠️ GEMINI_API_KEY not set. Running in manual mode.")
		fmt.Println("   Set environment variable for AI features.")
	}
	defer func() {
		if aiClient != nil {
			aiClient.Close()
		}
	}()

	fmt.Println()

	// Interactive loop
	scanner := bufio.NewScanner(os.Stdin)
	for {
		if aiClient != nil {
			fmt.Print("💬 You: ")
		} else {
			fmt.Print("mcp-k8s> ")
		}

		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		// Handle special commands
		switch strings.ToLower(input) {
		case "exit", "quit":
			fmt.Println("Goodbye! 👋")
			return
		case "help":
			printHelp(aiClient != nil)
			continue
		case "tools", "list-tools":
			listToolsCmd(tools)
			continue
		}

		// Process with AI or manual mode
		if aiClient != nil {
			processWithAI(ctx, input, aiClient, mcpClient)
		} else {
			processManual(input, mcpClient)
		}

		fmt.Println()
	}
}

func printHelp(aiMode bool) {
	if aiMode {
		fmt.Println(`
╔══════════════════════════════════════════════════════════════════════╗
║  🤖 AI Mode - Natural Language Commands                              ║
╠══════════════════════════════════════════════════════════════════════╣
║  Just type what you want in natural language:                        ║
║                                                                       ║
║  "Apply policy from file ./policies/disallow-privileged.yaml"        ║
║  "List all constraint templates"                                      ║
║  "Show me all constraints"                                            ║
║  "Delete the constraint named psp-privileged"                         ║
║  "Test if my-pod.yaml violates any policies"                          ║
║  "Are there any policy violations?"                                   ║
║                                                                       ║
║  SPECIAL COMMANDS:                                                    ║
║    help       - Show this help                                        ║
║    tools      - List available MCP tools                              ║
║    exit       - Exit the client                                       ║
╚══════════════════════════════════════════════════════════════════════╝
`)
	} else {
		fmt.Println(`
╔══════════════════════════════════════════════════════════════════════╗
║  Manual Mode Commands                                                 ║
╠══════════════════════════════════════════════════════════════════════╣
║    apply <file>             - Apply policy from YAML file             ║
║    list-templates           - List all ConstraintTemplates            ║
║    list-constraints [kind]  - List all Constraints                    ║
║    delete <kind> <name>     - Delete a policy                         ║
║    test <file>              - Test manifest against policies          ║
║    violations [namespace]   - Get policy violations                   ║
║    help                     - Show this help                          ║
║    exit                     - Exit the client                         ║
╚══════════════════════════════════════════════════════════════════════╝
`)
	}
}

func listToolsCmd(tools []Tool) {
	fmt.Println("\n🔧 Available MCP Tools:")
	fmt.Println("─────────────────────────────────────────────────────")
	for _, tool := range tools {
		fmt.Printf("  • %s\n", tool.Name)
		fmt.Printf("    %s\n\n", tool.Description)
	}
}

func processWithAI(ctx context.Context, input string, ai *AIClient, mcp *MCPClient) {
	fmt.Println("\n🤔 Thinking...")

	// Get AI response
	aiResp, err := ai.ProcessInput(ctx, input)
	if err != nil {
		fmt.Printf("❌ AI Error: %v\n", err)
		return
	}

	// Show AI's thought
	fmt.Printf("💭 %s\n\n", aiResp.Thought)

	// If no tool call, just chat
	if aiResp.Tool == nil || *aiResp.Tool == "" {
		return
	}

	// Execute the tool
	toolName := *aiResp.Tool
	fmt.Printf("🔧 Calling tool: %s\n", toolName)
	if aiResp.Arguments != nil {
		fmt.Printf("📝 Arguments: %v\n", aiResp.Arguments)
	}
	fmt.Println()

	// Special handling for local tool: save_policy
	autoApplied := false
	if toolName == "save_policy" {
		fileName, ok1 := aiResp.Arguments["fileName"].(string)
		content, ok2 := aiResp.Arguments["content"].(string)
		if !ok1 || !ok2 {
			fmt.Println("❌ Error: Invalid arguments for save_policy")
			return
		}

		// Save content to file
		if err := os.WriteFile(fileName, []byte(content), 0644); err != nil {
			fmt.Printf("❌ Error saving file: %v\n", err)
			return
		}
		fmt.Printf("💾 Saved generated policy to: %s\n", fileName)
		
		// Auto-apply the policy
		toolName = "opa_apply_policy"
		aiResp.Arguments = map[string]interface{}{
			"filePath": fileName,
		}
		fmt.Printf("🔄 Automatically applying policy...\n")
		autoApplied = true
	}

	result, err := mcp.CallTool(toolName, aiResp.Arguments)
	if err != nil {
		fmt.Printf("❌ Tool Error: %v\n", err)
		return
	}

	// For auto-applied policies, only show kubectl output
	if autoApplied {
		// Extract just the kubectl output line
		if idx := strings.Index(result, "kubectl output:"); idx != -1 {
			// Find the end of kubectl output (before "Applied YAML:")
			endIdx := strings.Index(result[idx:], "\n\n")
			if endIdx != -1 {
				kubectlOutput := strings.TrimSpace(result[idx+15 : idx+endIdx])
				fmt.Printf("✅ %s\n", kubectlOutput)
				
				// If applied a Constraint (not ConstraintTemplate), wait for OPA to sync
				if strings.Contains(kubectlOutput, "constraints.gatekeeper.sh") {
					fmt.Printf("⏳ Waiting 3s for OPA Gatekeeper to sync...\n")
					time.Sleep(3 * time.Second)
					fmt.Printf("✅ Ready to test policies!\n")
				}
			} else {
				fmt.Printf("✅ Policy applied successfully!\n")
			}
		} else {
			fmt.Printf("✅ Policy applied successfully!\n")
		}
		return
	}

	fmt.Println(result)
}

func processManual(input string, mcp *MCPClient) {
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return
	}

	cmd := strings.ToLower(parts[0])

	switch cmd {
	case "apply":
		if len(parts) < 2 {
			fmt.Println("Usage: apply <file>")
			return
		}
		result, err := mcp.CallTool("opa_apply_policy", map[string]interface{}{
			"filePath": parts[1],
		})
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			return
		}
		fmt.Println(result)

	case "list-templates", "templates":
		result, err := mcp.CallTool("opa_list_constraint_templates", map[string]interface{}{})
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			return
		}
		fmt.Println(result)

	case "list-constraints", "constraints":
		kind := ""
		if len(parts) > 1 {
			kind = parts[1]
		}
		result, err := mcp.CallTool("opa_list_constraints", map[string]interface{}{
			"kind": kind,
		})
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			return
		}
		fmt.Println(result)

	case "delete":
		if len(parts) < 3 {
			fmt.Println("Usage: delete <kind> <name>")
			return
		}
		result, err := mcp.CallTool("opa_delete_policy", map[string]interface{}{
			"kind": parts[1],
			"name": parts[2],
		})
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			return
		}
		fmt.Println(result)

	case "test":
		if len(parts) < 2 {
			fmt.Println("Usage: test <file>")
			return
		}
		result, err := mcp.CallTool("opa_test_policy", map[string]interface{}{
			"filePath": parts[1],
		})
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			return
		}
		fmt.Println(result)

	case "violations":
		namespace := ""
		if len(parts) > 1 {
			namespace = parts[1]
		}
		result, err := mcp.CallTool("opa_get_violations", map[string]interface{}{
			"namespace": namespace,
		})
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			return
		}
		fmt.Println(result)

	default:
		fmt.Printf("Unknown command: %s\n", cmd)
		fmt.Println("Type 'help' for available commands.")
	}
}
