package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// The condenser keeps the finding-relevant parts of an HTML page — forms,
// comments, links, visible text — and drops the markup bulk: script bodies,
// style rules and tag noise never reach the model.
func TestCondenseHTML(t *testing.T) {
	page := `<!doctype html><html><head><title>ACME Admin</title>
<style>body{color:red}</style><script>var secretBuilderPath="/opt/build";</script></head>
<body>
<!-- build: 2024.1.3 (internal) -->
<h1>Welcome</h1>
<p>Signed in as admin.</p>
<form action="/login" method="post">
  <input type="text" name="user">
  <input type="password" name="pass">
  <input type="hidden" name="csrf" value="abc123">
  <select name="role"><option>admin</option><option>user</option></select>
  <textarea name="notes"></textarea>
  <input type="submit" value="go">
</form>
<a href="/admin/users">Users</a>
<a href="/admin/users">Users again</a>
<a href="https://cdn.example.com/x.js">js</a>
<a href="#top">top</a>
</body></html>`
	got, cut := condenseHTML([]byte(page), httpHTMLBudget, mustURL(t, "https://target.test/admin/"))
	if cut {
		t.Fatalf("small page reported cut: %q", got)
	}
	for _, want := range []string{
		"title: ACME Admin",
		`form: action=/login method=post user[text] pass[password] csrf[hidden=abc123] role[select=admin|user] notes[textarea]`,
		"comments: build: 2024.1.3 (internal)",
		"https://target.test/admin/users", // relative links resolved against the page
		"text: Welcome Signed in as admin.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("condensed page misses %q:\n%s", want, got)
		}
	}
	for _, gone := range []string{"secretBuilderPath", "color:red", "<h1>"} {
		if strings.Contains(got, gone) {
			t.Fatalf("condensed page keeps %q:\n%s", gone, got)
		}
	}
	if strings.Count(got, "https://target.test/admin/users") != 1 {
		t.Fatalf("links not deduped:\n%s", got)
	}
}

// A huge page condenses into the budget: the cut is reported, not silent, and
// the structured sections survive the text cap.
func TestCondenseHTMLBudget(t *testing.T) {
	var b strings.Builder
	b.WriteString("<html><body>")
	for i := range 40 {
		b.WriteString(`<form action="/f`)
		b.WriteString(strconv.Itoa(i))
		b.WriteString(`" method="post"><input name="a"><input type="hidden" name="h" value="x">`)
		b.WriteString(`<input type="submit"></form>`)
	}
	b.WriteString("<p>")
	b.WriteString(strings.Repeat("filler ", 3000))
	b.WriteString("</p></body></html>")
	got, cut := condenseHTML([]byte(b.String()), httpHTMLBudget, nil)
	if !cut {
		t.Fatal("oversized page did not report the cut")
	}
	if strings.Count(got, "form: ") != 8 {
		t.Fatalf("want 8 forms, got %d:\n%s", strings.Count(got, "form: "), got)
	}
	if !strings.Contains(got, "more chars") {
		t.Fatalf("cut not marked:\n%s", got)
	}
}

// Non-HTML bodies keep their former ceiling: JSON passes through (cut only far
// out), and binary content is marked, never dumped.
func TestCondenseResponseBody(t *testing.T) {
	body, cut := condenseResponseBody("application/json", []byte(`{"a":1}`), nil)
	if body != `{"a":1}` || cut {
		t.Fatalf("json: %q cut=%v", body, cut)
	}
	// Pretty-printed JSON is compacted losslessly: fewer tokens, same data.
	body, cut = condenseResponseBody("application/json; charset=utf-8", []byte("{\n  \"a\": [1, 2],\n  \"b\": \"x\"\n}"), nil)
	if body != `{"a":[1,2],"b":"x"}` || cut {
		t.Fatalf("json compact: %q cut=%v", body, cut)
	}
	// A body that lies about being JSON is returned unchanged, not dropped.
	if body, _ = condenseResponseBody("application/json", []byte("not json"), nil); body != "not json" {
		t.Fatalf("invalid json: %q", body)
	}
	long := strings.Repeat("x", httpTextBudget+500)
	body, cut = condenseResponseBody("text/plain", []byte(long), nil)
	if !cut || len(body) > httpTextBudget+64 {
		t.Fatalf("text cut=%v len=%d", cut, len(body))
	}
	body, _ = condenseResponseBody("application/octet-stream", []byte{0, 1, 2, 0}, nil)
	if !strings.Contains(body, "[binary") {
		t.Fatalf("binary not marked: %q", body)
	}
	if body, _ = condenseResponseBody("", []byte("plain text body"), nil); body != "plain text body" {
		t.Fatalf("untyped text: %q", body)
	}
}

// The interesting headers are the ones that say something about the target:
// identity, navigation, auth challenge, CORS and cookie names.
func TestHTTPInterestingHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Server", "nginx/1.24")
	h.Set("X-Powered-By", "PHP/8.2")
	h.Add("Set-Cookie", "session=abc; HttpOnly")
	h.Add("Set-Cookie", "csrf=xyz")
	h.Add("Set-Cookie", "session=dup; Path=/")
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Content-Security-Policy", strings.Repeat("default-src 'self' ", 30))
	got := httpInterestingHeaders(h)
	if got["server"] != "nginx/1.24" || got["x_powered_by"] != "PHP/8.2" {
		t.Fatalf("identity headers missing: %+v", got)
	}
	if names, ok := got["set_cookie"].([]string); !ok || len(names) != 2 || names[0] != "session" || names[1] != "csrf" {
		t.Fatalf("set_cookie names: %+v", got["set_cookie"])
	}
	if s, _ := got["content_security_policy"].(string); len(s) > 220 {
		t.Fatalf("csp not trimmed: %d chars", len(s))
	}
	if httpInterestingHeaders(http.Header{}) != nil {
		t.Fatal("empty headers must yield nothing")
	}
}

// redirectHops walks the client's redirect chain earliest first: one followed
// hop renders as "302 <the URL that redirected>".
func TestRedirectHops(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/end" {
			w.WriteHeader(200)
			return
		}
		http.Redirect(w, r, "/end", http.StatusFound)
	}))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/start")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	got := redirectHops(resp)
	if len(got) != 1 || !strings.HasPrefix(got[0], "302 ") || !strings.Contains(got[0], "/start") {
		t.Fatalf("hops: %v", got)
	}
}

// The http tool's result carries the condensed view: status, final URL,
// selected headers, and a body the model can actually read.
func TestRunHTTPToolCondensed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Server", "unit-test")
		w.Header().Add("Set-Cookie", "sid=1")
		_, _ = w.Write([]byte("<html><head><title>Hi</title></head><body><form action='/go' method='post'><input name='q'></form><p>Hello</p></body></html>"))
	}))
	defer srv.Close()
	execRaw, _ := json.Marshal(map[string]any{"method": "GET", "url": srv.URL})
	res, err := (&Server{}).runHTTPTool(t.Context(), "probe", execRaw, map[string]any{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Status     int            `json:"status"`
		URL        string         `json:"url"`
		Headers    map[string]any `json:"headers"`
		BodyBytes  int            `json:"body_bytes"`
		Body       string         `json:"body"`
		Truncated  bool           `json:"body_truncated"`
		Redirects  []string       `json:"redirects"`
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), &out); err != nil {
		t.Fatal(err)
	}
	if out.Status != 200 || out.URL != srv.URL || out.BodyBytes == 0 {
		t.Fatalf("envelope wrong: %+v", out)
	}
	if out.Headers["server"] != "unit-test" {
		t.Fatalf("headers: %+v", out.Headers)
	}
	for _, want := range []string{"title: Hi", "form: action=/go method=post q[text]", "text: Hello"} {
		if !strings.Contains(out.Body, want) {
			t.Fatalf("body misses %q:\n%s", want, out.Body)
		}
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
