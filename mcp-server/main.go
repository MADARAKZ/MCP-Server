package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

const (
	ServerName    = "mcp-k8s-opa-server"
	ServerVersion = "1.0.0"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		log.Println("Received shutdown signal, cleaning up...")
		cancel()
	}()

	// Initialize K8s manager
	k8sManager, err := NewK8sManager()
	if err != nil {
		log.Fatalf("Failed to initialize K8s manager: %v", err)
	}

	// Create MCP server
	server := NewMCPServer(ServerName, ServerVersion, k8sManager)

	// Log to stderr (stdout is reserved for MCP protocol)
	log.SetOutput(os.Stderr)
	log.Printf("Starting %s v%s", ServerName, ServerVersion)

	// Read from stdin and write to stdout (MCP protocol)
	scanner := bufio.NewScanner(os.Stdin)
	
	// Increase buffer size for large YAML content
	buf := make([]byte, 1024*1024) // 1MB buffer
	scanner.Buffer(buf, len(buf))

	for scanner.Scan() {
		if ctx.Err() != nil {
			break
		}

		line := scanner.Text()
		if line == "" {
			continue
		}

		// Parse JSON-RPC request
		var request JSONRPCRequest
		if err := json.Unmarshal([]byte(line), &request); err != nil {
			log.Printf("Error parsing request: %v", err)
			continue
		}

		// Handle request
		response := server.HandleRequest(ctx, &request)

		// Write response to stdout
		responseJSON, err := json.Marshal(response)
		if err != nil {
			log.Printf("Error marshaling response: %v", err)
			continue
		}

		fmt.Println(string(responseJSON))
	}

	if err := scanner.Err(); err != nil {
		log.Printf("Error reading from stdin: %v", err)
	}

	log.Println("Server shutdown complete")
}
