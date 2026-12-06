package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/egress"
	"github.com/Autumn-27/artex/guard"
	"github.com/Autumn-27/artex/intercept"
	actool "github.com/Autumn-27/norma/tool"
)

// authz_diff mechanizes IDOR/BOLA checks: it replays one request as several
// stored sessions (plus anonymous) across a list of URLs whose IDs vary, and
// reports, per URL, each session's status and whether its response body differs
// from a reference session's. The output is EVIDENCE, never a verdict: the
// agent reads the matrix and decides, then confirms through the normal flow
// (report_finding, coverage marks access-control). The requests go through the
// same egress-governed client as the http tool, so pacing, politeness, persona
// and TLS impersonation are inherited with no stealth logic of its own.

// authzMaxRequests caps the URL x session matrix per call, so one call cannot fan
// out without bound.
const authzMaxRequests = 64

// authzBodyCap bounds how much of each response body is read for the diff.
const authzBodyCap = 64 << 10

// authzSession is one principal the matrix replays as. Anonymous is a session
// with no headers.
type authzSession struct {
	Name    string
	Headers map[string]string
}

// authzCell is one URL x session result.
type authzCell struct {
	url     string
	session string
	status  int
	body    string
	err     error
}

// runAuthzMatrix fires method+body against every url as every session. Pairs are
// built url-major, capped at authzMaxRequests, then fired in a randomized order
// (so arrivals are not a predictable per-session sweep); the governed client
// paces them. It is pure over its client: tests drive it with an httptest client
// and need no server, DB or gate.
func runAuthzMatrix(ctx context.Context, client *http.Client, method, body string, urls []string, sessions []authzSession) []authzCell {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = http.MethodGet
	}
	var pairs []authzCell
	for _, u := range urls {
		for _, s := range sessions {
			if len(pairs) >= authzMaxRequests {
				break
			}
			pairs = append(pairs, authzCell{url: u, session: s.Name})
		}
	}
	byName := map[string]authzSession{}
	for _, s := range sessions {
		byName[s.Name] = s
	}
	order := rand.Perm(len(pairs))
	for _, i := range order {
		c := &pairs[i]
		var reader io.Reader
		if body != "" {
			reader = strings.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.url, reader)
		if err != nil {
			c.err = err
			continue
		}
		for k, v := range byName[c.session].Headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			c.err = err
			continue
		}
		c.status = resp.StatusCode
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, authzBodyCap))
		resp.Body.Close()
		c.body = string(raw)
	}
	return pairs
}

var authzVolatile = []*regexp.Regexp{
	// ISO-8601 timestamps.
	regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?`),
	// UUIDs.
	regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`),
	// csrf / nonce / token / request-id fields (JSON "k":"v" or form k=v).
	regexp.MustCompile(`(?i)"(?:csrf|xsrf|_?token|nonce|request[_-]?id|trace[_-]?id|sid)"\s*:\s*"[^"]*"`),
	regexp.MustCompile(`(?i)\b(?:csrf|xsrf|token|nonce|request[_-]?id|trace[_-]?id|sid)=[^&\s"']+`),
	// Long hex / epoch blobs (session ids, nonces).
	regexp.MustCompile(`\b[0-9a-fA-F]{16,}\b`),
	regexp.MustCompile(`\b\d{10,13}\b`),
}

// normalizeBody strips the volatile parts (timestamps, nonces, csrf/request ids,
// long hex/epoch) and collapses whitespace, so two responses that differ only in
// such fields compare equal: otherwise every pair would look different and the
// matrix would be useless.
func normalizeBody(s string) string {
	for _, re := range authzVolatile {
		s = re.ReplaceAllString(s, "_")
	}
	return strings.Join(strings.Fields(s), " ")
}

// bodySimilarity is the Jaccard overlap of the two normalized bodies' token
// sets, 0..1. Cheap and good enough as evidence; two empty bodies are identical.
func bodySimilarity(a, b string) float64 {
	ta, tb := tokenSet(a), tokenSet(b)
	if len(ta) == 0 && len(tb) == 0 {
		return 1
	}
	inter := 0
	for t := range ta {
		if tb[t] {
			inter++
		}
	}
	union := len(ta) + len(tb) - inter
	if union == 0 {
		return 1
	}
	return float64(inter) / float64(union)
}

func tokenSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, t := range strings.Fields(s) {
		out[t] = true
	}
	return out
}

// renderAuthzMatrix renders the cells as a compact evidence table, grouped by
// URL, each session shown as "name:status" with a "!=ref(sim)" marker when its
// normalized body differs from the reference session (the first session). It is
// deliberately terse: one engagement's IDOR sweep costs ~150 tokens to read.
func renderAuthzMatrix(cells []authzCell, sessions []authzSession, truncated bool) string {
	ref := ""
	if len(sessions) > 0 {
		ref = sessions[0].Name
	}
	order := make([]string, 0, len(sessions))
	for _, s := range sessions {
		order = append(order, s.Name)
	}
	// Group cells by URL, preserving first-seen URL order.
	byURL := map[string][]authzCell{}
	var urls []string
	for _, c := range cells {
		if _, ok := byURL[c.url]; !ok {
			urls = append(urls, c.url)
		}
		byURL[c.url] = append(byURL[c.url], c)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "authz matrix (ref=%s): evidence only; you decide and verify. marker !=ref(sim)=normalized body differs from ref\n", ref)
	for _, u := range urls {
		row := byURL[u]
		bySess := map[string]authzCell{}
		for _, c := range row {
			bySess[c.session] = c
		}
		refNorm := ""
		if rc, ok := bySess[ref]; ok {
			refNorm = normalizeBody(rc.body)
		}
		fmt.Fprintf(&b, "%s ", u)
		for _, name := range order {
			c, ok := bySess[name]
			if !ok {
				continue
			}
			if c.err != nil {
				fmt.Fprintf(&b, " %s:ERR", name)
				continue
			}
			marker := ""
			if name != ref {
				norm := normalizeBody(c.body)
				if norm != refNorm {
					marker = fmt.Sprintf("!=ref(%.2f)", bodySimilarity(norm, refNorm))
				}
			}
			fmt.Fprintf(&b, " %s:%d%s", name, c.status, marker)
		}
		b.WriteByte('\n')
	}
	if truncated {
		fmt.Fprintf(&b, "(capped at %d requests; narrow urls or sessions for full coverage)\n", authzMaxRequests)
	}
	return strings.TrimRight(b.String(), "\n")
}

// authzDiffSchema is the tool's input schema.
func authzDiffSchema() map[string]any {
	return objSchema(map[string]any{
		"urls": map[string]any{
			"type": "array", "items": map[string]any{"type": "string"},
			"description": "URLs to probe, with the ID(s) you want to test varied across them (e.g. /api/orders/1044, /api/orders/1045). Required.",
		},
		"method":       strParam("HTTP method (default GET). Use a safe/idempotent method for authz probing."),
		"sessions":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Session names from the task's session bank to replay as (default: all). The first is the reference the others are compared against."},
		"include_anon": map[string]any{"type": "boolean", "description": "Also probe with no credentials (default true)."},
		"body":         strParam("Optional request body (for non-GET methods)."),
	}, "urls")
}

type authzDiffInput struct {
	URLs        []string `json:"urls"`
	Method      string   `json:"method"`
	Sessions    []string `json:"sessions"`
	IncludeAnon *bool    `json:"include_anon"`
	Body        string   `json:"body"`
}

// authzDiffDescription is the tool description. It names the signals it pairs
// with so the agent uses it at the right moment.
const authzDiffDescription = "Mechanized IDOR/BOLA check: replays the same request as each session in the task's session bank (plus anonymous) across a list of URLs whose IDs vary, and returns a compact per-URL table of each session's status and whether its response body differs from a reference session. Pair it with the param-rich endpoints from graph_overview's surface digest: an endpoint that returns 200 with different bodies for different principals, or 200 where it should be 403, is an access-control lead. Output is EVIDENCE, not a verdict: confirm the lead through the normal request flow and record the result with report_finding (vulnclass access-control). Requests inherit the task's egress pacing/persona/TLS settings."

// authzDiffTool builds the authz_diff CoreTool. It is only advertised when the
// task has >=2 sessions (wired in the assembly gate); here it still loads the
// sessions at call time so a late-created session is picked up.
func (s *Server) authzDiffTool() actool.CoreTool {
	return wrTool("authz_diff", authzDiffDescription, authzDiffSchema(), func(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
		var in authzDiffInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return actool.Errorf("bad input: " + err.Error()), nil
		}
		urls := make([]string, 0, len(in.URLs))
		for _, u := range in.URLs {
			if u = strings.TrimSpace(u); u != "" {
				urls = append(urls, u)
			}
		}
		if len(urls) == 0 {
			return actool.Errorf("urls is required"), nil
		}
		taskID, ok := authzTaskID(ctx)
		if !ok {
			return actool.Errorf("authz_diff needs a task context"), nil
		}
		sessions, err := s.authzSessions(taskID, in.Sessions, in.IncludeAnon)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if len(sessions) < 2 {
			return actool.Errorf("authz_diff needs at least 2 principals (sessions and/or anonymous); create sessions in the task's session bank"), nil
		}
		// Gate each distinct URL once (same URL for every session); drop blocked ones.
		var allowed, blocked []string
		var lastBlock string
		for _, u := range urls {
			if res := intercept.GateRenderedURL(ctx, "authz_diff", u); res.Code != "" {
				blocked = append(blocked, u)
				lastBlock = guard.TargetBlockMessage(res)
				continue
			}
			allowed = append(allowed, u)
		}
		if len(allowed) == 0 {
			return actool.Errorf("all URLs blocked by the target gate: " + lastBlock), nil
		}
		truncated := len(allowed)*len(sessions) > authzMaxRequests
		client := s.authzClient(ctx)
		cells := runAuthzMatrix(ctx, client, in.Method, in.Body, allowed, sessions)
		out := renderAuthzMatrix(cells, sessions, truncated)
		if len(blocked) > 0 {
			out += "\nblocked by gate: " + strings.Join(blocked, " ")
		}
		return actool.Text(out), nil
	})
}

// authzClient builds the egress-governed client the matrix fires through: the
// same construction as the http tool (gated direct dial + persona/TLS via the
// governor's transport), so authz_diff carries no stealth logic of its own.
func (s *Server) authzClient(ctx context.Context) *http.Client {
	var base http.RoundTripper = http.DefaultTransport
	if tr := s.httpToolTransport(ctx, "authz_diff", httpExec{}); tr != nil {
		base = tr
	}
	return &http.Client{
		Timeout:       30 * time.Second,
		Transport:     egress.Current().Transport("authz_diff", base),
		CheckRedirect: intercept.RedirectCheck("authz_diff"),
	}
}

// authzSessions resolves the requested session names (or all when none given)
// against the task's bank, appends anonymous unless disabled, and keeps the
// reference (first) deterministic. Sessions are read per task, so one task's
// credentials never appear for another.
func (s *Server) authzSessions(taskID int64, want []string, includeAnon *bool) ([]authzSession, error) {
	stored, err := s.m.PG().ListTaskSessions(taskID)
	if err != nil {
		return nil, err
	}
	byName := map[string]authzSession{}
	var all []string
	for _, st := range stored {
		byName[st.Name] = authzSession{Name: st.Name, Headers: st.Headers}
		all = append(all, st.Name)
	}
	names := want
	if len(names) == 0 {
		names = all
	}
	var out []authzSession
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		sess, ok := byName[n]
		if !ok {
			return nil, fmt.Errorf("session %q is not in this task's session bank", n)
		}
		seen[n] = true
		out = append(out, sess)
	}
	if includeAnon == nil || *includeAnon {
		out = append(out, authzSession{Name: db.AnonSessionName})
	}
	return out, nil
}

// authzTaskID reads the task id from the request context's target scope.
func authzTaskID(ctx context.Context) (int64, bool) {
	sc, ok := intercept.TargetScopeFromContext(ctx)
	if !ok || sc.TaskID == "" {
		return 0, false
	}
	var id int64
	if _, err := fmt.Sscan(sc.TaskID, &id); err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// seedTaskSessions is a best-effort operator convenience: it reads the headers
// the capture proxy already recorded for the task's in-scope hosts (Authorization
// on requests, Set-Cookie on responses) and creates one session per host that
// carries credentials. It writes under "seed:<host>" names, so operator-named
// sessions are never touched (a re-seed refreshes the seed: ones), and returns
// how many it wrote.
func (s *Server) seedTaskSessions(taskID int64) (int, error) {
	if s.m.Traffic() == nil {
		return 0, nil
	}
	scopes, err := s.m.Assets().ListTaskScopeWithSources(taskID)
	if err != nil {
		return 0, err
	}
	hosts := map[string]bool{}
	for _, sc := range scopes {
		for _, h := range []string{sc.Domain, sc.Value} {
			if h = seedHost(h); h != "" {
				hosts[h] = true
			}
		}
	}
	written := 0
	for host := range hosts {
		headers := s.seedHeadersForHost(host)
		if len(headers) == 0 {
			continue
		}
		if _, err := s.m.PG().UpsertTaskSession(taskID, "seed:"+host, headers); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

// seedHeadersForHost extracts the newest Authorization and Cookie (request
// Cookie, else a response's Set-Cookie) the capture store holds for host.
func (s *Server) seedHeadersForHost(host string) map[string]string {
	metas, err := s.m.Traffic().Search(host, 0, 20)
	if err != nil {
		return nil
	}
	headers := map[string]string{}
	for _, m := range metas {
		req, resp, err := s.m.Traffic().Get(m.ID)
		if err != nil {
			continue
		}
		if _, ok := headers["Authorization"]; !ok {
			if v := headerValue(req, "Authorization"); v != "" {
				headers["Authorization"] = v
			}
		}
		if _, ok := headers["Cookie"]; !ok {
			// The request's Cookie is the full jar the client sent while logged in;
			// one response's Set-Cookie often holds only a tracking cookie.
			if c := headerValue(req, "Cookie"); c != "" {
				headers["Cookie"] = c
			} else if c := cookieFromSetCookie(resp); c != "" {
				headers["Cookie"] = c
			}
		}
		if len(headers) == 2 {
			break
		}
	}
	return headers
}

// seedHost reduces a scope value to a bare host, or "" when it is not host-like.
func seedHost(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	v = strings.TrimPrefix(strings.TrimPrefix(v, "https://"), "http://")
	if i := strings.IndexAny(v, "/?#"); i >= 0 {
		v = v[:i]
	}
	if strings.ContainsAny(v, " *,") || v == "" {
		return ""
	}
	return v
}

// headerValue reads one header value from a raw HTTP head block.
func headerValue(head, name string) string {
	lower := strings.ToLower(name) + ":"
	for _, line := range strings.Split(head, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(strings.ToLower(line), lower) {
			return strings.TrimSpace(line[len(lower):])
		}
	}
	return ""
}

// cookieFromSetCookie turns a response head's Set-Cookie lines into a Cookie
// request header ("n=v; n2=v2"), newest value per name.
func cookieFromSetCookie(head string) string {
	seen := map[string]string{}
	var order []string
	for _, line := range strings.Split(head, "\n") {
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(strings.ToLower(line), "set-cookie:") {
			continue
		}
		nv := strings.TrimSpace(line[len("set-cookie:"):])
		if i := strings.IndexByte(nv, ';'); i >= 0 {
			nv = nv[:i]
		}
		name, val, ok := strings.Cut(nv, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		if _, dup := seen[name]; !dup {
			order = append(order, name)
		}
		seen[name] = strings.TrimSpace(val)
	}
	var b strings.Builder
	for _, name := range order {
		if b.Len() > 0 {
			b.WriteString("; ")
		}
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(seen[name])
	}
	return b.String()
}
