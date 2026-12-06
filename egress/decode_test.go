package egress

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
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
		case "zlib": // RFC 9110 "deflate"
			zw := zlib.NewWriter(&buf)
			_, _ = io.WriteString(zw, "hello world")
			_ = zw.Close()
			w.Header().Set("Content-Encoding", "deflate")
		case "raw": // raw deflate some servers send instead
			fw, _ := flate.NewWriter(&buf, flate.DefaultCompression)
			_, _ = io.WriteString(fw, "hello world")
			_ = fw.Close()
			w.Header().Set("Content-Encoding", "deflate")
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

	for _, enc := range []string{"gzip", "br", "zlib", "raw"} {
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

// TestDecodeBodyPassThrough: a body that is not what its Content-Encoding says
// reaches the caller byte for byte with the header kept, and a HEAD response
// keeps its Content-Encoding with an empty body that reads cleanly.
func TestDecodeBodyPassThrough(t *testing.T) {
	mk := func(method string, body string) *http.Response {
		req, _ := http.NewRequest(method, "http://x/", nil)
		return &http.Response{
			StatusCode: 200, Request: req,
			Header: http.Header{"Content-Encoding": {"gzip"}},
			Body:   io.NopCloser(strings.NewReader(body)),
		}
	}
	resp := mk("GET", "not gzip at all")
	decodeBody(resp)
	if b, err := io.ReadAll(resp.Body); err != nil || string(b) != "not gzip at all" {
		t.Errorf("mislabeled body = %q, %v; want it untouched", b, err)
	}
	if resp.Header.Get("Content-Encoding") != "gzip" {
		t.Error("mislabeled body lost its Content-Encoding")
	}
	resp = mk("HEAD", "")
	decodeBody(resp)
	if b, err := io.ReadAll(resp.Body); err != nil || len(b) != 0 {
		t.Errorf("HEAD body = %q, %v; want empty, no error", b, err)
	}
	if resp.Header.Get("Content-Encoding") != "gzip" {
		t.Error("HEAD response lost its Content-Encoding")
	}
}

// TestAcceptEncodingIdentities: the proxy scrub gives a tool UA the persona's
// Accept-Encoding (not on a Range request), ProxyDecodes then holds, and an
// operator browser UA gets its browser's codings on the governed transport.
func TestAcceptEncodingIdentities(t *testing.T) {
	prev := CurrentProfile()
	t.Cleanup(func() { SetProfile(prev) })
	SetProfile(open)

	h := http.Header{"User-Agent": {"curl/8.5.0"}}
	ScrubRequest(h, "example.com", http.MethodGet, "https://example.com/")
	if !strings.Contains(h.Get("Accept-Encoding"), "br") || !ProxyDecodes(h, "example.com") {
		t.Errorf("scrubbed curl: Accept-Encoding %q, ProxyDecodes %v", h.Get("Accept-Encoding"), ProxyDecodes(h, "example.com"))
	}
	h = http.Header{"User-Agent": {"curl/8.5.0"}, "Range": {"bytes=0-9"}}
	ScrubRequest(h, "example.com", http.MethodGet, "https://example.com/")
	if h.Get("Accept-Encoding") != "" || ProxyDecodes(h, "example.com") {
		t.Errorf("Range request: Accept-Encoding %q set, want the client's (none)", h.Get("Accept-Encoding"))
	}

	for ua, want := range map[string]string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36": "gzip, deflate, br, zstd",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.6 Safari/605.1.15": "gzip, deflate, br",
		"sqlmap/1.8": "",
	} {
		if got := browserEncodings(ua); got != want {
			t.Errorf("browserEncodings(%.30q) = %q, want %q", ua, got, want)
		}
	}
}
