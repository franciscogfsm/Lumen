package traffic

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Autumn-27/artex/egress"
)

// isGREASE reports whether v is a GREASE value (RFC 8701): both bytes equal and
// the low nibble is 0xa. uTLS browser hellos include GREASE; Go's crypto/tls
// client never emits it, so its presence in the ClientHello the target sees
// proves the proxy's upstream handshake was browser-impersonated, not stock.
func isGREASE(v uint16) bool { return v&0x0f0f == 0x0a0a && v>>8 == v&0x00ff }

// TestProxyUpstreamTLSImpersonates drives a request through the real capture
// proxy and inspects the ClientHello the target receives. With a noise profile
// active the proxy must present a browser hello (GREASE present); with the
// profile off it falls back to the stock handshake that mirrors the real
// client's Go ClientHello (no GREASE).
func TestProxyUpstreamTLSImpersonates(t *testing.T) {
	prev := egress.CurrentProfile()
	t.Cleanup(func() { egress.SetProfile(prev) })

	var mu sync.Mutex
	var ciphers []uint16
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	srv.TLS = &tls.Config{GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
		mu.Lock()
		ciphers = append([]uint16(nil), chi.CipherSuites...)
		mu.Unlock()
		return nil, nil
	}}
	srv.StartTLS()
	defer srv.Close()
	target := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)

	tr, _, proxyURL := startProxy(t)
	client := proxyClient(t, tr, egress.MarkProxyURL(proxyURL))

	grease := func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range ciphers {
			if isGREASE(c) {
				return true
			}
		}
		return false
	}

	// Profile on: the proxy's upstream hello is a browser's.
	egress.SetProfile(egress.Profile{Name: "test", RPS: 100, Burst: 10, MaxPerHost: 2, MaxGlobal: 8})
	get(t, client, target+"/on")
	if !grease() {
		t.Fatalf("impersonating: target saw no GREASE in %v, want a browser ClientHello", ciphers)
	}

	// Profile off: stock handshake, mirrors the Go client. No GREASE.
	mu.Lock()
	ciphers = nil
	mu.Unlock()
	egress.SetProfile(egress.Profile{})
	get(t, client, target+"/off")
	if grease() {
		t.Fatalf("off: target saw GREASE in %v, want the stock ClientHello", ciphers)
	}
}
