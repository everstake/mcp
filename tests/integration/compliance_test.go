package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	mcp_server "mcp-server"
	"mcp-server/internal/config"
	"mcp-server/internal/server/mcp"
	"mcp-server/pkg/everstake/dashboard"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

const fixtureDir = "../testdata"

// Call arguments for every registered tool. A tool added to the server without
// an entry here fails TestEveryToolIsCovered.
var toolCalls = map[string]map[string]any{
	"get_company_profile":     nil,
	"get_developer_docs":      nil,
	"get_contact_information": nil,
	"get_uptime_metrics":      nil,
	"get_chains":              nil,
	"get_products":            nil,
	"get_solutions":           nil,
	"get_security_profile":    nil,
	"get_integrations":        nil,
	"staking_calculator":      {"network": "Ethereum", "amount": 32},
	"request_integration": {
		"first_name":    "Ada",
		"last_name":     "Lovelace",
		"work_email":    "ada@example.com",
		"agree_privacy": true,
	},
}

var emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)

// Matched case-sensitively: "ASSISTANT" lowercased would collide with ordinary
// prose such as "assistance".
var prohibitedStrings = []string{"STAKE NOW", "ASSISTANT", "b2_text", "b3_text"}

// newStubFeed stands in for dashboard-api, so tests need no network and no credentials.
func newStubFeed(t *testing.T) string {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/chains", serveFixture(t, "chains.json"))
	mux.HandleFunc("/datafeed/global-stats", serveFixture(t, "global_stats.json"))
	mux.HandleFunc("/pd/lead", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return srv.URL
}

func serveFixture(t *testing.T, name string) http.HandlerFunc {
	t.Helper()

	body, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
}

// newSession serves the MCP server over HTTP and connects a real client to it,
// so assertions run against the payloads a directory reviewer would receive.
func newSession(t *testing.T) *sdkmcp.ClientSession {
	t.Helper()

	cfg, err := config.LoadMCPConfig()
	if err != nil {
		t.Fatalf("load tools.yaml: %v", err)
	}

	srv, err := mcp.New(cfg, dashboard.NewDashboard(newStubFeed(t), ""))
	if err != nil {
		t.Fatalf("build mcp server: %v", err)
	}

	api := httptest.NewServer(srv.Handler())
	t.Cleanup(api.Close)

	ctx := context.Background()
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "compliance-test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{Endpoint: api.URL}, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	return session
}

func listTools(t *testing.T, session *sdkmcp.ClientSession) []*sdkmcp.Tool {
	t.Helper()

	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(res.Tools) == 0 {
		t.Fatal("server registered no tools")
	}
	return res.Tools
}

func TestEveryToolIsCovered(t *testing.T) {
	session := newSession(t)

	registered := make(map[string]bool)
	for _, tool := range listTools(t, session) {
		registered[tool.Name] = true
		if _, ok := toolCalls[tool.Name]; !ok {
			t.Errorf("tool %q is registered but not covered by toolCalls", tool.Name)
		}
	}
	for name := range toolCalls {
		if !registered[name] {
			t.Errorf("toolCalls lists %q, which the server does not register", name)
		}
	}
}

func TestEveryToolHasTitle(t *testing.T) {
	session := newSession(t)

	for _, tool := range listTools(t, session) {
		t.Run(tool.Name, func(t *testing.T) {
			if tool.Title == "" {
				t.Error("title is empty")
			}
			if tool.Annotations == nil || tool.Annotations.Title == "" {
				t.Error("annotations.title is empty, breaking pre-2025-06-18 clients")
			}
		})
	}
}

func TestEveryToolExposesDestructiveHint(t *testing.T) {
	session := newSession(t)

	for _, tool := range listTools(t, session) {
		t.Run(tool.Name, func(t *testing.T) {
			if tool.Annotations == nil || tool.Annotations.DestructiveHint == nil {
				t.Error("destructiveHint is absent from the wire payload")
			}
		})
	}
}

// readOnlyHint is a bool with omitempty in the SDK, so a false value never
// reaches the wire. tools.yaml is the only place the declaration survives.
func TestEveryToolDeclaresHints(t *testing.T) {
	var file struct {
		Tools map[string]map[string]any `yaml:"tools"`
	}
	if err := yaml.Unmarshal(mcp_server.MCPConfig, &file); err != nil {
		t.Fatalf("parse tools.yaml: %v", err)
	}
	if len(file.Tools) == 0 {
		t.Fatal("tools.yaml declares no tools")
	}

	for name, tool := range file.Tools {
		t.Run(name, func(t *testing.T) {
			for _, hint := range []string{"readonly_hint", "destructive_hint"} {
				if _, ok := tool[hint]; !ok {
					t.Errorf("%s is not declared", hint)
				}
			}
		})
	}
}

func TestGetChainsReturnsTextContent(t *testing.T) {
	session := newSession(t)

	res, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{Name: "get_chains"})
	if err != nil {
		t.Fatalf("call get_chains: %v", err)
	}

	text := textContent(res)
	if text == "" {
		t.Fatal("no text content: clients that ignore structuredContent would see nothing")
	}

	var payload struct {
		Data []dashboard.Chain `json:"data"`
	}
	if err = json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("text content is not the structured payload: %v", err)
	}
	if len(payload.Data) == 0 {
		t.Fatal("no chains returned")
	}
}

func TestNoProhibitedContentInResponses(t *testing.T) {
	session := newSession(t)

	for name, args := range toolCalls {
		t.Run(name, func(t *testing.T) {
			res, err := session.CallTool(context.Background(),
				&sdkmcp.CallToolParams{Name: name, Arguments: args})
			if err != nil {
				t.Fatalf("call %s: %v", name, err)
			}

			// Covers Content and StructuredContent at once, so a value cannot
			// escape the check by moving from one into the other.
			body, err := json.Marshal(res)
			if err != nil {
				t.Fatalf("marshal tool result: %v", err)
			}

			if leaked := emailPattern.Find(body); leaked != nil {
				t.Errorf("response leaks an email address: %s", leaked)
			}
			for _, prohibited := range prohibitedStrings {
				if strings.Contains(string(body), prohibited) {
					t.Errorf("response contains prohibited string %q", prohibited)
				}
			}
		})
	}
}

func textContent(res *sdkmcp.CallToolResult) string {
	var sb strings.Builder
	for _, content := range res.Content {
		if text, ok := content.(*sdkmcp.TextContent); ok {
			sb.WriteString(text.Text)
		}
	}
	return sb.String()
}
