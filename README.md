# MCP Kubernetes OPA Server & Client

![Version](https://img.shields.io/badge/version-1.0.0-blue.svg)
![Go Version](https://img.shields.io/badge/Go-1.23-00ADD8.svg)

Hệ thống quản lý OPA Gatekeeper policy cho Kubernetes thông qua Model Context Protocol (MCP), được tích hợp AI (Gemini) để xử lý lệnh bằng ngôn ngữ tự nhiên.

## 📋 Mục Lục

- [Kiến Trúc](#-kiến-trúc)
- [Tính Năng](#-tính-năng)
- [Yêu Cầu](#-yêu-cầu)
- [Cài Đặt](#-cài-đặt)
- [Sử Dụng](#-sử-dụng)
- [API Reference](#-api-reference)
- [Cấu Trúc Dự Án](#-cấu-trúc-dự-án)

## 🏗 Kiến Trúc

```
┌─────────────────────┐     JSON-RPC 2.0     ┌─────────────────────┐
│     MCP Client      │◄───────────────────►│     MCP Server       │
│  (AI + User Input)  │       stdio          │  (K8s + OPA Tools)   │
└─────────────────────┘                      └──────────┬───────────┘
         │                                              │
         │ Gemini API                                   │ kubectl
         ▼                                              ▼
┌─────────────────────┐                      ┌─────────────────────┐
│   Google Gemini AI  │                      │   Kubernetes Cluster│
│   (Gemini 2.5 Flash)│                      │   (OPA Gatekeeper)  │
└─────────────────────┘                      └─────────────────────┘
```

Hệ thống gồm 2 thành phần chính:

- **MCP Server**: Cung cấp các công cụ quản lý OPA Gatekeeper qua giao thức MCP
- **MCP Client**: Giao diện người dùng với tích hợp AI để xử lý lệnh tự nhiên

## ✨ Tính Năng

### MCP Server Tools

| Tool | Mô tả |
|------|-------|
| `opa_apply_policy` | Apply OPA policy từ file YAML |
| `opa_list_constraint_templates` | Liệt kê tất cả ConstraintTemplates |
| `opa_list_constraints` | Liệt kê tất cả Constraints |
| `opa_delete_policy` | Xóa ConstraintTemplate hoặc Constraint |
| `opa_test_policy` | Test manifest với dry-run |
| `opa_get_violations` | Lấy danh sách vi phạm policy |

### MCP Client Features

- 🤖 **AI Mode**: Xử lý lệnh bằng ngôn ngữ tự nhiên với Google Gemini
- 📝 **Manual Mode**: Dùng lệnh trực tiếp nếu không có API key
- 🔄 **Auto-Apply**: Tự động apply policy sau khi AI tạo
- 💬 **Chat Session**: Duy trì ngữ cảnh hội thoại

## 📦 Yêu Cầu

- **Go**: >= 1.23
- **Kubernetes**: Cluster với OPA Gatekeeper đã cài đặt
- **kubectl**: Đã cấu hình và kết nối cluster
- **GEMINI_API_KEY** (tùy chọn): Cho tính năng AI

## 🚀 Cài Đặt

### 1. Clone Repository

```bash
git clone <repository-url>
cd MCP-Server
```

### 2. Build MCP Server

```bash
cd mcp-server
go build -o mcp-server.exe .
```

### 3. Build MCP Client

```bash
cd ../mcp-client
go build -o mcp-client.exe .
```

### 4. Cài đặt OPA Gatekeeper (nếu chưa có)

```bash
kubectl apply -f https://raw.githubusercontent.com/open-policy-agent/gatekeeper/master/deploy/gatekeeper.yaml
```

## 📖 Sử Dụng

### Khởi Chạy Client

```bash
# Linux/Mac
export GEMINI_API_KEY="your-api-key"
./mcp-client -server ./mcp-server

# Windows
set GEMINI_API_KEY=your-api-key
mcp-client.exe -server .\mcp-server.exe
```

### AI Mode (với API Key)

```
💬 You: List all constraint templates
💭 Checking existing ConstraintTemplates in the cluster...
📋 ConstraintTemplates in cluster:
NAME                        AGE
k8spspprivilegedcontainer   2d

💬 You: Create a policy to block privileged containers
💭 Creating policy to disallow privileged containers...
💾 Saved generated policy to: k8sdenyprivilege.yaml
🔄 Automatically applying policy...
✅ constrainttemplate.templates.gatekeeper.sh/k8sdenyprivilege created
```

### Manual Mode (không có API Key)

```
mcp-k8s> help
╔══════════════════════════════════════════════════════════════════════╗
║  Manual Mode Commands                                                 ║
╠══════════════════════════════════════════════════════════════════════╣
║    apply <file>             - Apply policy from YAML file             ║
║    list-templates           - List all ConstraintTemplates            ║
║    list-constraints [kind]  - List all Constraints                    ║
║    delete <kind> <name>     - Delete a policy                         ║
║    test <file>              - Test manifest against policies          ║
║    violations [namespace]   - Get policy violations                   ║
╚══════════════════════════════════════════════════════════════════════╝

mcp-k8s> apply ./policies/disallow-privileged-template.yaml
✅ Policy applied successfully!
```

## 🔧 API Reference

### JSON-RPC Methods

| Method | Mô tả |
|--------|-------|
| `initialize` | Khởi tạo kết nối MCP |
| `initialized` | Xác nhận đã khởi tạo |
| `tools/list` | Liệt kê các tools có sẵn |
| `tools/call` | Gọi một tool với arguments |

### Tool Call Example

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "opa_apply_policy",
    "arguments": {
      "filePath": "./policies/disallow-privileged-template.yaml"
    }
  }
}
```

## 📁 Cấu Trúc Dự Án

```
MCP-Server/
├── mcp-server/                  # MCP Server
│   ├── main.go                  # Entry point, JSON-RPC handler
│   ├── server.go                # MCP protocol implementation
│   ├── k8s.go                   # Kubernetes/kubectl operations
│   ├── go.mod                   # Go module definition
│   └── policies/                # Sample OPA policies
│       ├── disallow-privileged-template.yaml
│       ├── disallow-privileged-constraint.yaml
│       └── test-privileged-pod.yaml
│
└── mcp-client/                  # MCP Client với AI
    ├── main.go                  # Entry point, CLI interface
    ├── client.go                # MCP client implementation
    ├── ai.go                    # Gemini AI integration
    └── go.mod                   # Go module definition
```

## 📄 Sample Policies

### ConstraintTemplate (disallow-privileged-template.yaml)

```yaml
apiVersion: templates.gatekeeper.sh/v1
kind: ConstraintTemplate
metadata:
  name: k8spspprivilegedcontainer
spec:
  crd:
    spec:
      names:
        kind: K8sPSPPrivilegedContainer
  targets:
    - target: admission.k8s.gatekeeper.sh
      rego: |
        package k8spspprivilegedcontainer
        violation[{"msg": msg}] {
          container := input.review.object.spec.containers[_]
          container.securityContext.privileged == true
          msg := sprintf("Privileged container is not allowed: %v", [container.name])
        }
```

### Constraint (disallow-privileged-constraint.yaml)

```yaml
apiVersion: constraints.gatekeeper.sh/v1beta1
kind: K8sPSPPrivilegedContainer
metadata:
  name: psp-privileged-container
spec:
  match:
    kinds:
      - apiGroups: [""]
        kinds: ["Pod"]
    excludedNamespaces:
      - kube-system
      - gatekeeper-system
```

## 🛠 Dependencies

### MCP Server
- `k8s.io/client-go` - Kubernetes Go client

### MCP Client  
- `github.com/google/generative-ai-go` - Google Gemini SDK
- `google.golang.org/api` - Google API client

## 📝 License

MIT License

## 🤝 Contributing

1. Fork the repository
2. Create feature branch (`git checkout -b feature/amazing-feature`)
3. Commit changes (`git commit -m 'Add amazing feature'`)
4. Push to branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request
