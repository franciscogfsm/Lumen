package server

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
)

// httpToolDescription steers the agent to the governed client for target HTTP.
const httpToolDescription = "Governed HTTP client. Issues one request through Lumen's egress path: the target gate checks the URL and every redirect hop, and when the noise profile or TLS impersonation is on, the request also carries the task's persona browser (User-Agent and sec-ch-* headers), a browser TLS fingerprint (JA3/JA4), per-host pacing, and cookie and Referer handling. The response comes back condensed (status, interesting headers, body_bytes, and a trimmed body). Use this for every HTTP(S) request to the target instead of curl in Bash, which sends its own TLS fingerprint and headers and bypasses the gate and pacing. Reserve Bash curl for pivots, non-target hosts, and piped or chained commands."

func httpToolSchema() map[string]any {
	return objSchema(map[string]any{
		"url":     strParam("Absolute http(s) URL to request."),
		"method":  strParam("HTTP method; defaults to GET."),
		"body":    strParam("Optional request body."),
		"headers": map[string]any{"type": "object", "description": "Optional request headers as name/value string pairs."},
	}, "url")
}

// builtinHTTP marks the built-in http tool so chat runs can drop it without
// touching a user-defined tool of the same name (gateHTTPToolVisibility).
type builtinHTTP struct{ actool.CoreTool }

// builtinHTTPTool is the always-available governed http tool. It renders its
// params into the same httpExec runHTTPTool drives for custom http tools, so it
// shares one code path (gate, pacing, persona, TLS impersonation, condensed
// output). hostTools omits it when a user-defined http tool exists.
func (s *Server) builtinHTTPTool() actool.CoreTool {
	run := func(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
		var p struct {
			URL     string            `json:"url"`
			Method  string            `json:"method"`
			Body    string            `json:"body"`
			Headers map[string]string `json:"headers"`
		}
		if len(in) > 0 {
			if err := json.Unmarshal(in, &p); err != nil {
				return actool.Errorf("invalid input: " + err.Error()), nil
			}
		}
		if strings.TrimSpace(p.URL) == "" {
			return actool.Errorf("url is required"), nil
		}
		// nil params: renderTemplate is a no-op, so {placeholders} in a payload go out verbatim.
		execRaw, _ := json.Marshal(httpExec{Method: p.Method, URL: p.URL, Body: p.Body, Headers: p.Headers})
		return s.runHTTPTool(ctx, "http", execRaw, nil, tc)
	}
	return &builtinHTTP{actool.Build(actool.Spec{
		Name:        "http",
		Description: httpToolDescription,
		Schema:      httpToolSchema(),
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: run,
	})}
}
