package traffic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Autumn-27/artex/egress"
)

// TestProxyPersonaScrub runs the persona scrub end to end through a real
// recording proxy: a curl-like marked client's requests reach the target with
// a stable browser persona instead of the client's own identity, the fills are
// present, and a second request carries the first page as its Referer.
func TestProxyPersonaScrub(t *testing.T) {
	prev := egress.CurrentProfile()
	t.Cleanup(func() { egress.SetProfile(prev) })
	// Fast profile, no jitter: the pacing itself is covered by TestBashPacing.
	egress.SetProfile(egress.Profile{Name: "test", RPS: 100, Burst: 10, MaxPerHost: 2, MaxGlobal: 8, Jitter: 0})

	var mu sync.Mutex
	seen := []map[string]string{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := map[string]string{}
		for k, vs := range r.Header {
			got[strings.ToLower(k)] = strings.Join(vs, ",")
		}
		mu.Lock()
		seen = append(seen, got)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><body>page</body></html>")
	})
	srv := httptest.NewTLSServer(handler)
	defer srv.Close()
	tlsURL := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)

	tr, _, proxyURL := startProxy(t)
	bash := proxyClient(t, tr, egress.MarkProxyURL(proxyURL))
	get(t, bash, tlsURL+"/first")
	get(t, bash, tlsURL+"/second")

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 {
		t.Fatalf("target saw %d requests, want 2", len(seen))
	}
	first, second := seen[0], seen[1]
	for k, got := range map[string]map[string]string{"first": first, "second": second} {
		if ua := got["user-agent"]; ua == "" || strings.Contains(strings.ToLower(ua), "go-http-client") {
			t.Fatalf("%s: user-agent %q, want a persona", k, ua)
		}
		if got["accept-language"] == "" || got["accept"] == "" {
			t.Fatalf("%s: persona fills missing: %v", k, got)
		}
		if ua := got["user-agent"]; strings.Contains(ua, "Chrome/") && got["sec-ch-ua"] == "" {
			t.Fatalf("%s: Chrome persona without client hints: %v", k, got)
		}
	}
	if first["user-agent"] != second["user-agent"] {
		t.Fatalf("persona varies between requests: %q vs %q", first["user-agent"], second["user-agent"])
	}
	if first["referer"] != "" {
		t.Fatalf("first request carries a referer: %q", first["referer"])
	}
	if second["referer"] != tlsURL+"/first" {
		t.Fatalf("second referer = %q, want %s/first", second["referer"], tlsURL)
	}
}
