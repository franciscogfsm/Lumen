package egress

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// headerEcho answers every request as an HTML page and records the request
// headers the server saw. read pops them in arrival order; a test that issues
// one real send must read exactly one entry (cached sends record nothing).
func headerEcho(t *testing.T) (*server, func() map[string]string) {
	t.Helper()
	store := make(chan map[string]string, 64)
	s := newServer(t, 0, func(_ int64, w http.ResponseWriter, r *http.Request) {
		got := map[string]string{}
		for k, vs := range r.Header {
			got[strings.ToLower(k)] = strings.Join(vs, ",")
		}
		store <- got
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc123"})
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><body>page</body></html>")
	})
	read := func() map[string]string {
		t.Helper()
		select {
		case got := <-store:
			return got
		case <-time.After(2 * time.Second):
			t.Fatal("no request reached the server")
			return nil
		}
	}
	return s, read
}

// TestToolUserAgent pins the tool-UA list: the defaults of the fetch tool, of
// Go's net/http and of common Bash clients are recognized; browser and custom
// identities are not.
func TestToolUserAgent(t *testing.T) {
	for _, ua := range []string{
		"norma/0.4", "Go-http-client/1.1", "curl/8.5.0", "Wget/1.21.2",
		"python-requests/2.31.0", "Python-urllib/3.12", "libwww-perl/6.68",
		"okhttp/4.12.0", "axios/1.6.7", "scrapy/2.11", "httpx/0.26",
	} {
		if !isToolUserAgent(ua) {
			t.Errorf("isToolUserAgent(%q) = false, want true", ua)
		}
	}
	for _, ua := range []string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0",
		"my-scanner/2", "engagement-ua", "",
	} {
		if isToolUserAgent(ua) {
			t.Errorf("isToolUserAgent(%q) = true, want false", ua)
		}
	}
}

// TestPersonaCoherence pins the persona table: every persona is internally
// consistent (a client-hint family carries matching hints) and stable per key.
func TestPersonaCoherence(t *testing.T) {
	for _, p := range personas {
		if p.UserAgent == "" || p.Accept == "" || p.AcceptLanguage == "" {
			t.Fatalf("incomplete persona %q", p.UserAgent)
		}
		chrome := strings.Contains(p.UserAgent, "Chrome/")
		if chrome != (p.SecChUA != "") {
			t.Fatalf("persona %q: Chrome=%v but client hints %q", p.UserAgent, chrome, p.SecChUA)
		}
	}
	if len(personaNames()) != len(personas) {
		t.Fatal("personaNames does not cover every persona")
	}
	if personaFor("task:7") != personaFor("task:7") {
		t.Fatal("personaFor is not stable per key")
	}
}

// TestApplyPersona pins the header rules: tool UAs are replaced (with coherent
// client hints), deliberate identities are kept, fills are absent-only, and
// the shape is idempotent.
func TestApplyPersona(t *testing.T) {
	p := personas[0] // the Chrome persona

	h := http.Header{}
	h.Set("User-Agent", "norma/0.4")
	applyPersona(h, p, http.MethodGet)
	if h.Get("User-Agent") != p.UserAgent || h.Get("Sec-CH-UA") != p.SecChUA ||
		h.Get("Sec-CH-UA-Mobile") != p.SecChUAMobile || h.Get("Sec-CH-UA-Platform") != p.SecChUAPlatform {
		t.Fatalf("tool UA not replaced coherently: %v", h)
	}
	if h.Get("Accept") != p.Accept || h.Get("Accept-Language") != p.AcceptLanguage {
		t.Fatalf("fills missing: %v", h)
	}
	before := h.Clone()
	applyPersona(h, p, http.MethodGet) // idempotent
	if h.Get("User-Agent") != before.Get("User-Agent") || h.Get("Accept") != before.Get("Accept") {
		t.Fatalf("not idempotent: %v -> %v", before, h)
	}

	// A deliberate UA is kept and gains no client hints; only gaps are filled.
	h = http.Header{}
	h.Set("User-Agent", "my-scanner/2")
	applyPersona(h, p, http.MethodGet)
	if h.Get("User-Agent") != "my-scanner/2" || h.Get("Sec-CH-UA") != "" {
		t.Fatalf("deliberate identity overwritten: %v", h)
	}
	if h.Get("Accept") != p.Accept || h.Get("Accept-Language") != p.AcceptLanguage {
		t.Fatalf("fills missing for a deliberate identity: %v", h)
	}

	// A non-hint persona replaces the tool UA and removes stale hints.
	f := personas[2]
	h = http.Header{}
	h.Set("User-Agent", "curl/8.5.0")
	h.Set("Sec-CH-UA", `"Stale";v="1"`)
	applyPersona(h, f, http.MethodGet)
	if h.Get("User-Agent") != f.UserAgent || h.Get("Sec-CH-UA") != "" {
		t.Fatalf("non-hint persona: %v", h)
	}

	// A tool's generic */* is a tell beside a Chrome UA: replace it when we take
	// over the identity.
	h = http.Header{}
	h.Set("User-Agent", "curl/8.5.0")
	h.Set("Accept", "*/*")
	applyPersona(h, p, http.MethodGet)
	if h.Get("Accept") != p.Accept {
		t.Fatalf("tool */* not replaced with persona Accept: %v", h)
	}

	// A deliberate Accept is the caller's intent, kept even while the UA is personified.
	h = http.Header{}
	h.Set("User-Agent", "curl/8.5.0")
	h.Set("Accept", "application/json")
	applyPersona(h, p, http.MethodGet)
	if h.Get("Accept") != "application/json" {
		t.Fatalf("deliberate Accept overwritten: %v", h)
	}

	// Non-GET keeps its own Accept.
	h = http.Header{}
	h.Set("User-Agent", "norma/0.4")
	applyPersona(h, p, http.MethodPost)
	if h.Get("Accept") != "" {
		t.Fatalf("Accept filled on POST: %v", h)
	}
}

// TestTransportPersona runs the shaping end to end through a governor
// transport: a tool UA is replaced by the task's persona, the fills are
// present, one task keeps one persona, and a deliberate identity survives.
func TestTransportPersona(t *testing.T) {
	s, read := headerEcho(t)
	tr := New(open).Transport("test", nil)

	get := func(taskID, ua string) map[string]string {
		t.Helper()
		req, _ := http.NewRequestWithContext(task(taskID), "GET", s.URL+"/p", nil)
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		resp, err := (&http.Client{Transport: tr}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return read()
	}

	h1 := get("t1", "norma/0.4")
	if !slices.Contains(personaNames(), h1["user-agent"]) {
		t.Fatalf("user-agent = %q, want a persona", h1["user-agent"])
	}
	if h1["accept-language"] == "" || h1["accept"] == "" {
		t.Fatalf("persona fills missing: %v", h1)
	}
	if h1["sec-ch-ua"] == "" && strings.Contains(h1["user-agent"], "Chrome/") {
		t.Fatalf("Chrome persona without client hints: %v", h1)
	}
	if h2 := get("t1", ""); h2["user-agent"] != h1["user-agent"] {
		t.Fatalf("persona varies within a task: %q vs %q", h1["user-agent"], h2["user-agent"])
	}
	if h3 := get("t1", "my-scanner/2"); h3["user-agent"] != "my-scanner/2" {
		t.Fatalf("deliberate UA replaced: %q", h3["user-agent"])
	}
}

// TestRefererAndCookies pins the persona memory: an HTML page becomes the
// Referer of later same-host requests (never of itself), the task echoes the
// cookies the host set, and another task shares nothing.
func TestRefererAndCookies(t *testing.T) {
	s, read := headerEcho(t)
	tr := New(open).Transport("test", nil)
	client := &http.Client{Transport: tr}

	get := func(taskID, path string) map[string]string {
		t.Helper()
		req, _ := http.NewRequestWithContext(task(taskID), "GET", s.URL+path, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return read()
	}

	get("t1", "/a") // real send; its response notes the page and sets the cookie
	h := get("t1", "/b")
	if h["referer"] != s.URL+"/a" {
		t.Fatalf("referer = %q, want %s/a", h["referer"], s.URL)
	}
	if !strings.Contains(h["cookie"], "sid=abc123") {
		t.Fatalf("cookie not echoed: %v", h)
	}
	// A different task has its own cache key (a real send) but shares the
	// host's page memory: the newest page that is not the target is /b.
	if h := get("t2", "/a"); h["referer"] != s.URL+"/b" || h["cookie"] != "" {
		t.Fatalf("other task: referer %q cookie %q, want %s/b and none", h["referer"], h["cookie"], s.URL)
	}
}

// TestPoliteness pins the adaptive spacing: a 429 grows the host's politeness
// (visible in the snapshot), the exported hook does the same for proxied
// traffic, and the growth caps at politeMax.
func TestPoliteness(t *testing.T) {
	p := open
	p.MaxRetries = 0
	s := newServer(t, 0, func(_ int64, w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	g := New(p)
	do(t, g, context.Background(), "GET", s.URL)
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	host := HostKey(u)
	// The 429 itself bumped politeness once; two explicit throttles add two more.
	g.throttle(host)
	g.throttle(host)
	found := false
	for _, h := range g.Snapshot() {
		if h.Host != host {
			continue
		}
		found = true
		if want := politeStep * politeStep * politeStep; h.Politeness != want {
			t.Fatalf("politeness = %v, want %v (one 429, two throttles)", h.Politeness, want)
		}
		if h.Politeness > politeMax {
			t.Fatalf("politeness %v exceeds the cap", h.Politeness)
		}
	}
	if !found {
		t.Fatal("throttled host not in the snapshot")
	}
	// A host that only ever pushed back (proxy path, no governed send) still
	// carries its politeness in the governor state.
	keepProfile(t)
	SetProfile(open)
	NoteThrottle("note.example")
	if h := Current().hosts["note.example"]; h == nil || h.polite != politeStep {
		t.Fatalf("NoteThrottle: %+v, want politeness %.2f", h, politeStep)
	}
}

// TestWaitPoliteSpacing pins that a polite host also slows a lone (Wait-paced)
// proxy client: with politeness p the minimum spacing is p/RPS, enforced even
// when the token bucket itself is full.
func TestWaitPoliteSpacing(t *testing.T) {
	g := New(Profile{Name: "test", RPS: 100, Burst: 10})
	u, _ := url.Parse("http://slow.example/")
	host := HostKey(u)
	g.throttle(host) // polite 1.75: minimum spacing 17.5ms
	start := time.Now()
	if err := g.Wait(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 15*time.Millisecond {
		t.Fatalf("polite Wait spacing = %s, want >= 15ms", d)
	}
	// An impolite host does not add spacing beyond the token bucket.
	g2 := New(Profile{Name: "test", RPS: 100, Burst: 10})
	start = time.Now()
	if err := g2.Wait(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 10*time.Millisecond {
		t.Fatalf("plain Wait spacing = %s, want ~0 with a full bucket", d)
	}
}
