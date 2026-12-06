package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
)

func TestBuiltinHTTPToolRequest(t *testing.T) {
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"id":7}`))
	}))
	defer srv.Close()

	tool := (&Server{}).builtinHTTPTool()
	if tool.Name() != "http" {
		t.Fatalf("name = %q, want http", tool.Name())
	}
	in, _ := json.Marshal(map[string]any{"url": srv.URL, "method": "GET"})
	out, isErr := callTool(t, tool, context.Background(), string(in), nil)
	if isErr {
		t.Fatalf("unexpected error result: %q", out)
	}
	var parsed struct {
		Status int    `json:"status"`
		Body   string `json:"body"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("result not JSON: %v (%q)", err, out)
	}
	if parsed.Status != 200 {
		t.Fatalf("status = %d, want 200", parsed.Status)
	}
	if !strings.Contains(parsed.Body, `"ok":true`) {
		t.Fatalf("missing condensed body in %q", parsed.Body)
	}
	if gotMethod != "GET" {
		t.Fatalf("method = %q, want GET", gotMethod)
	}
}

func TestBuiltinHTTPToolRequiresURL(t *testing.T) {
	tool := (&Server{}).builtinHTTPTool()
	out, isErr := callTool(t, tool, context.Background(), `{}`, nil)
	if !isErr || !strings.Contains(out, "url is required") {
		t.Fatalf("expected url-required error, got %q (isErr=%v)", out, isErr)
	}
}

func TestBuiltinHTTPToolBadInput(t *testing.T) {
	tool := (&Server{}).builtinHTTPTool()
	out, isErr := callTool(t, tool, context.Background(), `{"url":"http://x/","headers":{"X":1}}`, nil)
	if !isErr || !strings.Contains(out, "invalid input") {
		t.Fatalf("expected invalid-input error, got %q (isErr=%v)", out, isErr)
	}
}

func TestGateHTTPToolVisibility(t *testing.T) {
	builtin := (&Server{}).builtinHTTPTool()
	custom := actool.Build(actool.Spec{Name: "http", Description: "user http", Schema: httpToolSchema(),
		Run: func(context.Context, json.RawMessage, *actool.ToolContext) (actool.Result, error) {
			return actool.Text("ok"), nil
		}})
	if got := gateHTTPToolVisibility(0, []actool.CoreTool{builtin, custom}); len(got) != 1 || got[0] != custom {
		t.Fatalf("chat run must drop only the built-in http tool, got %d tools", len(got))
	}
	if got := gateHTTPToolVisibility(7, []actool.CoreTool{builtin}); len(got) != 1 {
		t.Fatal("task run must keep the built-in http tool")
	}
}
