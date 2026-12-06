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

// TestRecordingGateGovernsWithoutStoring drives a request through the real proxy
// with a noise profile active but recording OFF (capture toggle off). The target
// must still see the browser persona (governance stays on), the client must still
// get a 200 (traffic is forwarded), and nothing must be stored. With recording ON
// the same request is stored — the before/after that proves capture, not
// governance, is what the gate controls.
func TestRecordingGateGovernsWithoutStoring(t *testing.T) {
	prev := egress.CurrentProfile()
	t.Cleanup(func() { egress.SetProfile(prev) })
	egress.SetProfile(egress.Profile{Name: "test", RPS: 100, Burst: 10, MaxPerHost: 2, MaxGlobal: 8, Jitter: 0})

	var mu sync.Mutex
	var seenUA string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenUA = r.Header.Get("User-Agent")
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><body>ok</body></html>")
	}))
	defer srv.Close()
	target := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)

	tr, _, proxyURL := startProxy(t)
	client := proxyClient(t, tr, egress.MarkProxyURL(proxyURL))

	// Recording off: govern-only. Persona applied, forwarded, but not stored.
	tr.SetRecording(false)
	get(t, client, target+"/govern")
	mu.Lock()
	ua := seenUA
	mu.Unlock()
	if ua == "" || strings.Contains(strings.ToLower(ua), "go-http-client") {
		t.Fatalf("govern-only: target saw %q, want a browser persona", ua)
	}
	if n := recordedExchanges(t, tr, "GET", target+"/govern"); n != 0 {
		t.Fatalf("govern-only: stored %d exchanges, want 0", n)
	}

	// Recording on: the same request is now stored.
	tr.SetRecording(true)
	get(t, client, target+"/capture")
	if n := recordedExchanges(t, tr, "GET", target+"/capture"); n != 1 {
		t.Fatalf("recording on: stored %d exchanges, want 1", n)
	}
}
