package traffic

import (
	"bytes"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"

	"github.com/Autumn-27/artex/egress"
)

// TestProxyAcceptEncodingDecodesForClient: under a noise profile a curl-like
// client sent through the proxy with no Accept-Encoding must reach the target
// with the persona's (browser) value, and still get identity bytes back, both
// for a buffered body and for one past the stream threshold.
func TestProxyAcceptEncodingDecodesForClient(t *testing.T) {
	prev := egress.CurrentProfile()
	t.Cleanup(func() { egress.SetProfile(prev) })
	egress.SetProfile(egress.Profile{Name: "test", RPS: 100, Burst: 10, MaxPerHost: 2, MaxGlobal: 8})

	big := make([]byte, libraryStreamBody+(1<<20)) // random: stays over the threshold once compressed
	_, _ = rand.Read(big)
	small := []byte("hello world")

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ae := r.Header.Get("Accept-Encoding"); !strings.Contains(ae, "br") {
			t.Errorf("target saw Accept-Encoding %q, want the persona's", ae)
		}
		body := small
		if r.URL.Path == "/big" {
			body = big
		}
		var buf bytes.Buffer
		bw := brotli.NewWriterLevel(&buf, 0)
		_, _ = bw.Write(body)
		_ = bw.Close()
		w.Header().Set("Content-Encoding", "br")
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()
	target := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)

	tr, _, proxyURL := startProxy(t)
	client := proxyClient(t, tr, proxyURL)
	client.Transport.(*http.Transport).DisableCompression = true // send no Accept-Encoding, decode nothing: like curl

	for path, want := range map[string][]byte{"/small": small, "/big": big} {
		req, _ := http.NewRequest("GET", target+path, nil)
		req.Header.Set("User-Agent", "curl/8.5.0")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		got, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if ce := resp.Header.Get("Content-Encoding"); ce != "" {
			t.Errorf("%s: client got Content-Encoding %q it never asked for", path, ce)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: client got %d bytes, want the %d decoded", path, len(got), len(want))
		}
	}
}
