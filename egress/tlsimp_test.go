package egress

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// tlsEchoServer starts a TLS server that answers with its protocol and method.
func tlsEchoServer(t *testing.T, h2 bool) *httptest.Server {
	t.Helper()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Proto)
	})
	if h2 {
		s := httptest.NewUnstartedServer(h)
		s.EnableHTTP2 = true
		s.StartTLS()
		t.Cleanup(s.Close)
		return s
	}
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	return s
}

// tlsClient builds a client whose transport dials directly (the impersonation
// path) and trusts only the server's own certificate.
func tlsClient(t *testing.T, srv *httptest.Server) *http.Client {
	t.Helper()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	ImpersonateTLS(tr)
	return &http.Client{Transport: tr}
}

// TestImpersonateTLSHandshakes pins that an impersonated direct dial works end
// to end: under an active profile the hello is a browser's, the handshake
// verifies the certificate, and HTTP/1.1 is spoken.
func TestImpersonateTLSHandshakes(t *testing.T) {
	keepProfile(t)
	SetProfile(open)
	srv := tlsEchoServer(t, false)
	resp, err := tlsClient(t, srv).Get(srv.URL)
	if err != nil {
		t.Fatalf("impersonated handshake: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if string(b) != "HTTP/1.1" {
		t.Fatalf("proto = %q, want HTTP/1.1", string(b))
	}
}

// TestImpersonateTLSDropsToH1 pins the ALPN contract: the impersonated hello
// offers HTTP/1.1 only, so even an HTTP/2-capable server is spoken to over
// HTTP/1.1 — a broken negotiation would otherwise fail every request to an
// h2-preferred site.
func TestImpersonateTLSDropsToH1(t *testing.T) {
	keepProfile(t)
	SetProfile(open)
	srv := tlsEchoServer(t, true) // h2-capable server
	resp, err := tlsClient(t, srv).Get(srv.URL)
	if err != nil {
		t.Fatalf("impersonated dial to an h2 server: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if string(b) != "HTTP/1.1" {
		t.Fatalf("proto = %q, want HTTP/1.1 (h2 is not offered)", string(b))
	}
}

// TestImpersonateTLSOff pins the fallback: with impersonation off the same
// transport dials with a plain crypto/tls handshake and still works, so the
// profile can be switched at runtime without rebuilding the transport.
func TestImpersonateTLSOff(t *testing.T) {
	keepProfile(t)
	t.Setenv("LUMEN_TLS_IMPERSONATE", "off")
	SetProfile(open)
	srv := tlsEchoServer(t, false)
	// Control: a vanilla transport against the same server must work.
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	if resp, err := (&http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}).Get(srv.URL); err != nil {
		t.Fatalf("vanilla control dial: %v", err)
	} else {
		resp.Body.Close()
	}
	resp, err := tlsClient(t, srv).Get(srv.URL)
	if err != nil {
		t.Fatalf("fallback dial: %v", err)
	}
	resp.Body.Close()
}

// TestImpersonateTLSVerifies pins that impersonation keeps certificate
// verification: a root pool that does not cover the server must fail.
func TestImpersonateTLSVerifies(t *testing.T) {
	keepProfile(t)
	SetProfile(open)
	srv := tlsEchoServer(t, false)
	pool := x509.NewCertPool() // empty on purpose
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	ImpersonateTLS(tr)
	if _, err := (&http.Client{Transport: tr}).Get(srv.URL); err == nil {
		t.Fatal("impersonated dial verified a certificate against an empty pool")
	}
}

// TestHelloMatchesPersona: in auto mode the TLS ClientHello family agrees with
// the persona the header layer picks for the same host, and across hosts it is
// not always the same family (the coherence this guards).
func TestHelloMatchesPersona(t *testing.T) {
	prev := CurrentProfile()
	t.Cleanup(func() { SetProfile(prev) })
	SetProfile(Profile{Name: "test", RPS: 10, Burst: 2, MaxPerHost: 1, MaxGlobal: 2})

	ctx := context.Background()
	seen := map[string]bool{}
	for _, host := range []string{"a.example", "b.example", "c.example", "d.example", "e.example", "f.example", "g.example", "h.example"} {
		fam := personaFamilyFor("", host)
		id, ok := helloFor(ctx, host)
		if !ok {
			t.Fatalf("%s: impersonation off under an active profile", host)
		}
		if id != helloForFamily(fam) {
			t.Fatalf("%s: hello %v does not match persona family %q", host, id, fam)
		}
		seen[fam] = true
	}
	if len(seen) < 2 {
		t.Fatalf("expected the hello to vary by persona family across hosts, saw only %v", seen)
	}
}

// TestHelloOffWithoutProfile: no profile, no forced mode → no impersonation.
func TestHelloOffWithoutProfile(t *testing.T) {
	prev := CurrentProfile()
	t.Cleanup(func() { SetProfile(prev) })
	SetProfile(Profile{Name: "off"}) // RPS 0
	if _, ok := helloFor(context.Background(), "x.example"); ok {
		t.Fatal("impersonation on with no profile and no forced mode")
	}
}
