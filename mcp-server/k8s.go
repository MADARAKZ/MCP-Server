package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
)

// K8sManager manages Kubernetes operations for OPA Gatekeeper
type K8sManager struct {
	clientset *kubernetes.Clientset
}

// NewK8sManager creates a new K8s manager
func NewK8sManager() (*K8sManager, error) {
	// Get kubeconfig path
	kubeconfigPath := os.Getenv("KUBECONFIG")
	if kubeconfigPath == "" {
		if home := homedir.HomeDir(); home != "" {
			kubeconfigPath = filepath.Join(home, ".kube", "config")
		}
	}

	// Build config
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to build kubeconfig: %w", err)
	}

	// Create clientset
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset: %w", err)
	}

	return &K8sManager{
		clientset: clientset,
	}, nil
}

// ApplyFromFile applies a YAML manifest from a file path
func (m *K8sManager) ApplyFromFile(ctx context.Context, filePath string) (string, error) {
	if filePath == "" {
		return "", fmt.Errorf("filePath is required")
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return "", fmt.Errorf("file not found: %s", filePath)
	}

	// Read file content for display
	content, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to read file: %w", err)
	}

	// Apply using kubectl
	cmd := exec.CommandContext(ctx, "kubectl", "apply", "-f", filePath)
	output, err := cmd.CombinedOutput()
	
	// Build result with kubectl output (including errors)
	result := ""
	if err != nil {
		// Partial or full failure - show what happened
		result += fmt.Sprintf("⚠️ kubectl apply completed with errors:\n\n")
		result += fmt.Sprintf("📁 File: %s\n", filePath)
		result += fmt.Sprintf("📋 kubectl output:\n%s\n", string(output))
		result += fmt.Sprintf("\n📄 Applied YAML:\n```yaml\n%s\n```", string(content))
		
		// Return as INFO, not error (to show user what was attempted)
		return result, nil
	}
	
	// Full success
	result = fmt.Sprintf("✅ Policy applied successfully!\n\n")
	result += fmt.Sprintf("📁 File: %s\n", filePath)
	result += fmt.Sprintf("📋 kubectl output:\n%s\n", string(output))
	result += fmt.Sprintf("\n📄 Applied YAML:\n```yaml\n%s\n```", string(content))

	return result, nil
}

// ListConstraintTemplates lists all ConstraintTemplates in the cluster
func (m *K8sManager) ListConstraintTemplates(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "get", "constrainttemplates", "-o", "wide")
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Check if CRD exists
		if strings.Contains(string(output), "the server doesn't have a resource type") {
			return "⚠️ OPA Gatekeeper is not installed. ConstraintTemplates CRD not found.\n\nInstall with:\n  kubectl apply -f https://raw.githubusercontent.com/open-policy-agent/gatekeeper/master/deploy/gatekeeper.yaml", nil
		}
		return "", fmt.Errorf("failed to list ConstraintTemplates: %s", string(output))
	}

	if strings.TrimSpace(string(output)) == "" || strings.Contains(string(output), "No resources found") {
		return "📋 No ConstraintTemplates found in the cluster.", nil
	}

	result := "📋 ConstraintTemplates in cluster:\n\n"
	result += string(output)
	return result, nil
}

// ListConstraints lists Constraints in the cluster
func (m *K8sManager) ListConstraints(ctx context.Context, kind string) (string, error) {
	var cmd *exec.Cmd
	if kind != "" {
		cmd = exec.CommandContext(ctx, "kubectl", "get", strings.ToLower(kind), "-o", "wide")
	} else {
		// Get all constraints by listing all CRDs with constraints.gatekeeper.sh
		cmd = exec.CommandContext(ctx, "kubectl", "get", "constraints", "-o", "wide")
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "the server doesn't have a resource type") {
			if kind != "" {
				return fmt.Sprintf("⚠️ Constraint kind '%s' not found. Make sure the ConstraintTemplate is applied first.", kind), nil
			}
			return "⚠️ No Constraints found. Apply ConstraintTemplates first.", nil
		}
		return "", fmt.Errorf("failed to list Constraints: %s", string(output))
	}

	if strings.TrimSpace(string(output)) == "" || strings.Contains(string(output), "No resources found") {
		return "📋 No Constraints found in the cluster.", nil
	}

	result := "📋 Constraints in cluster:\n\n"
	result += string(output)
	return result, nil
}

// DeletePolicy deletes an OPA policy (ConstraintTemplate or Constraint)
func (m *K8sManager) DeletePolicy(ctx context.Context, kind, name string) (string, error) {
	if kind == "" || name == "" {
		return "", fmt.Errorf("kind and name are required")
	}

	cmd := exec.CommandContext(ctx, "kubectl", "delete", strings.ToLower(kind), name)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to delete policy: %s", string(output))
	}

	result := fmt.Sprintf("✅ Policy deleted successfully!\n\n")
	result += fmt.Sprintf("📋 Deleted: %s/%s\n", kind, name)
	result += fmt.Sprintf("📋 kubectl output:\n%s", string(output))

	return result, nil
}

// TestPolicy tests a manifest against OPA policies using dry-run
// Accepts either filePath OR manifest (inline YAML)
func (m *K8sManager) TestPolicy(ctx context.Context, filePath, manifest string) (string, error) {
	var testFilePath string
	var tempFile *os.File
	var err error

	if manifest != "" {
		// Create temp file for inline manifest
		tempFile, err = os.CreateTemp("", "opa-test-*.yaml")
		if err != nil {
			return "", fmt.Errorf("failed to create temp file: %w", err)
		}
		defer os.Remove(tempFile.Name())
		defer tempFile.Close()

		if _, err := tempFile.WriteString(manifest); err != nil {
			return "", fmt.Errorf("failed to write manifest to temp file: %w", err)
		}
		tempFile.Close() // Close before kubectl reads it
		testFilePath = tempFile.Name()
	} else if filePath != "" {
		// Check if file exists
		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			return "", fmt.Errorf("file not found: %s", filePath)
		}
		testFilePath = filePath
	} else {
		return "", fmt.Errorf("either filePath or manifest is required")
	}

	// Apply with dry-run to test against policies
	cmd := exec.CommandContext(ctx, "kubectl", "apply", "-f", testFilePath, "--dry-run=server")
	output, err := cmd.CombinedOutput()
	
	outputStr := string(output)
	
	// Determine display name
	displayName := filePath
	if manifest != "" {
		displayName = "(inline manifest)"
	}
	
	if err != nil {
		// Check if it's a policy violation
		if strings.Contains(outputStr, "denied") || strings.Contains(outputStr, "violation") {
			result := "🚫 Policy Violation Detected!\n\n"
			result += fmt.Sprintf("📁 Tested: %s\n\n", displayName)
			result += fmt.Sprintf("❌ Violations:\n%s", outputStr)
			return result, nil
		}
		return "", fmt.Errorf("dry-run failed: %s", outputStr)
	}

	result := "✅ Policy Test Passed!\n\n"
	result += fmt.Sprintf("📁 Tested: %s\n", displayName)
	result += fmt.Sprintf("📋 Result:\n%s", outputStr)
	result += "\n\n💡 The manifest complies with all OPA policies."

	return result, nil
}

// GetViolations gets current policy violations in the cluster
func (m *K8sManager) GetViolations(ctx context.Context, namespace string) (string, error) {
	// Get all constraints and check their violations
	cmd := exec.CommandContext(ctx, "kubectl", "get", "constraints", "-o", "json")
	output, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "the server doesn't have a resource type") {
			return "⚠️ No Constraints found. OPA Gatekeeper may not be installed or no policies are applied.", nil
		}
		return "", fmt.Errorf("failed to get constraints: %s", string(output))
	}

	// For now, return raw output. Can be parsed for better formatting later.
	result := "🔍 Current Policy Violations:\n\n"
	
	// Also get gatekeeper audit results if available
	auditCmd := exec.CommandContext(ctx, "kubectl", "get", "constraintpodstatuses", "-A", "-o", "wide")
	auditOutput, _ := auditCmd.CombinedOutput()
	
	if len(auditOutput) > 0 && !strings.Contains(string(auditOutput), "No resources found") {
		result += "📊 Constraint Pod Statuses:\n"
		result += string(auditOutput) + "\n\n"
	}

	result += "📋 To see detailed violations, check each constraint:\n"
	result += "   kubectl describe <constraint-kind> <constraint-name>\n"

	return result, nil
}
