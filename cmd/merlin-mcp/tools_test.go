package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const token = "test-token-that-is-long-enough"

// connect returns an MCP session against a server backed by a fake merlin-api,
// and a function giving the requests that API received.
func connect(t *testing.T) (*mcp.ClientSession, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		mu.Unlock()
		if r.URL.Path == "/v1/campaigns/camp_missing" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"no such campaign"}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(api.Close)

	c, err := newClient(api.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := newServer(c).Connect(ctx, serverSide, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

func call(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error(), true
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestToolsCallTheRightRoutes(t *testing.T) {
	cases := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_campaigns", nil, "GET /v1/campaigns"},
		{"get_campaign", map[string]any{"id": "camp_1"}, "GET /v1/campaigns/camp_1"},
		{"get_task", map[string]any{"id": "camp_1.write-brief"}, "GET /v1/tasks/camp_1.write-brief"},
		{"task_events", map[string]any{"id": "task_1"}, "GET /v1/tasks/task_1/events"},
		{"read_artifact", map[string]any{"id": "art_1"}, "GET /v1/artifacts/art_1/content"},
		{"start_campaign", map[string]any{"workflow": "first-release", "input": map[string]any{"topic": "x"}},
			`POST /v1/campaigns {"input":{"topic":"x"},"workflow":"first-release"}`},
		{"retry_campaign", map[string]any{"id": "camp_1"}, "POST /v1/campaigns/camp_1/retry"},
		{"decide", map[string]any{"taskId": "task_1", "seq": 2, "approve": false, "reason": "no"},
			`POST /v1/tasks/task_1/decision {"approve":false,"reason":"no","seq":2}`},
		{"cancel_task", map[string]any{"id": "task_1"}, "POST /v1/tasks/task_1/cancel"},
		{"set_paused", map[string]any{"paused": true}, `POST /v1/control {"paused":true}`},
	}
	session, seen := connect(t)
	for _, tc := range cases {
		before := len(seen())
		if out, isError := call(t, session, tc.tool, tc.args); isError {
			t.Fatalf("%s: %s", tc.tool, out)
		}
		got := seen()[before:]
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("%s sent %q, want %q", tc.tool, got, tc.want)
		}
	}
}

func TestStatusGathersControlConfigAndBudget(t *testing.T) {
	session, seen := connect(t)
	out, isError := call(t, session, "status", nil)
	if isError || len(seen()) != 3 || !strings.Contains(out, `"budget"`) {
		t.Fatalf("status: error=%v, requests=%q, output=%s", isError, seen(), out)
	}
}

func TestBadCallsAreRefused(t *testing.T) {
	session, seen := connect(t)
	for _, id := range []string{"", "..", "../control", "a/b", "a?x=1", "a%2F"} {
		if _, isError := call(t, session, "cancel_task", map[string]any{"id": id}); !isError {
			t.Errorf("cancel_task accepted the ID %q", id)
		}
	}
	// A decision that does not say which action, or which answer, is not one.
	for _, args := range []map[string]any{{"taskId": "task_1", "approve": true}, {"taskId": "task_1", "seq": 1}} {
		if _, isError := call(t, session, "decide", args); !isError {
			t.Errorf("decide accepted %v", args)
		}
	}
	if got := seen(); len(got) != 0 {
		t.Errorf("refused calls still reached the API: %q", got)
	}
	out, isError := call(t, session, "get_campaign", map[string]any{"id": "camp_missing"})
	if !isError || !strings.Contains(out, "no such campaign") {
		t.Errorf("the API's error was not passed on: %s", out)
	}
}

func TestOnlyReadToolsAreMarkedReadOnly(t *testing.T) {
	session, _ := connect(t)
	list, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	changes := map[string]bool{"start_campaign": true, "retry_campaign": true, "decide": true, "cancel_task": true, "set_paused": true}
	for _, tool := range list.Tools {
		if tool.Annotations.ReadOnlyHint == changes[tool.Name] {
			t.Errorf("%s: readOnlyHint is %v", tool.Name, tool.Annotations.ReadOnlyHint)
		}
	}
}

func TestTokenIsNotSentUnencrypted(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://merlin.example.com": true, "http://localhost:8080": true, "http://127.0.0.1:8080": true,
		"http://merlin.example.com": false, "localhost:8080": false,
	} {
		if _, err := newClient(url, token); (err == nil) != ok {
			t.Errorf("newClient(%q): %v", url, err)
		}
	}
}
