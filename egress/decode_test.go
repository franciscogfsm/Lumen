package egress

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
)

// TestPersonaAcceptEncodingDecodes drives a GET through the governed transport
// with a profile active: the target must see a browser Accept-Encoding (not Go's
// bare "gzip"), and a gzip- or br-encoded response must come back decoded with no
// Content-Encoding left for the caller to handle.
func TestPersonaAcceptEncodingDecodes(t *testing.T) {
	prev := CurrentProfile()
	t.Cleanup(func() { SetProfile(prev) })
	g := SetProfile(open)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ae := r.Header.Get("Accept-Encoding")
		if !strings.Contains(ae, "br") {
			t.Errorf("target saw Accept-Encoding %q, want a browser value with br", ae)
		}
		var buf bytes.Buffer
		switch r.URL.Query().Get("enc") {
		case "br":
			bw := brotli.NewWriter(&buf)
			_, _ = io.WriteString(bw, "hello world")
			_ = bw.Close()
			w.Header().Set("Content-Encoding", "br")
		default:
			gw := gzip.NewWriter(&buf)
			_, _ = io.WriteString(gw, "hello world")
			_ = gw.Close()
			w.Header().Set("Content-Encoding", "gzip")
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(buf.Bytes())
	}))
	t.Cleanup(srv.Close)

	for _, enc := range []string{"gzip", "br"} {
		req, _ := http.NewRequestWithContext(task("t1"), "GET", srv.URL+"?enc="+enc, nil)
		resp, err := (&http.Client{Transport: g.Transport("test", nil)}).Do(req)
		if err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != "hello world" {
			t.Errorf("%s: body = %q, want decoded %q", enc, body, "hello world")
		}
		if ce := resp.Header.Get("Content-Encoding"); ce != "" {
			t.Errorf("%s: Content-Encoding %q left on the response, want stripped", enc, ce)
		}
	}
}
