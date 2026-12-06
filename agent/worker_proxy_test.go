package agent

import (
	"bytes"
	"log"
	"net"
	"strings"
	"testing"
)

// The worker resolves its proxy live, so toggling capture on/off changes the
// Bash subcommand env on the next run even though the bundle is built once.
func TestWorkerBashEnvFollowsCaptureToggle(t *testing.T) {
	// A reachable stand-in for the recording proxy, so the reachability check in
	// bashEnv passes (capture on) rather than logging an unreachable warning.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := "http://" + ln.Addr().String()

	captureOn := true
	w := &Worker{}
	w.SetProxyResolver(func() (string, string) {
		if captureOn {
			return addr, "/tmp/ca.pem"
		}
		return "", "" // capture off: ProxyAddr/ProxyCACert are empty
	})

	proxyAddr, caCert := w.proxy()
	captureOn = false
	env := strings.Join(bashEnv(proxyAddr, caCert), "\n")
	if !strings.Contains(env, "HTTP_PROXY=") || !strings.Contains(env, "SSL_CERT_FILE=/tmp/ca.pem") {
		t.Fatalf("current run: expected recording proxy and CA, got %q", env)
	}
	if env := bashEnv(w.proxy()); env != nil {
		t.Fatalf("next run: expected no proxy env, got %v", env)
	}
}

func TestBashEnvGlobalProxyWithoutPort(t *testing.T) {
	var warnings bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&warnings)

	const addr = "http://global-proxy.invalid"
	env := strings.Join(bashEnv(addr, ""), "\n")
	log.SetOutput(previous)
	if strings.Contains(warnings.String(), "global-proxy.invalid is unreachable") {
		t.Fatalf("global proxy generated a recording warning: %s", warnings.String())
	}
	if !strings.Contains(env, "HTTP_PROXY="+addr+"\n") || strings.Contains(env, "SSL_CERT_FILE=") {
		t.Fatalf("expected global proxy env without a recording CA, got %q", env)
	}
}

// With no resolver the worker falls back to the static SetProxy snapshot.
func TestWorkerProxyFallsBackToSnapshot(t *testing.T) {
	w := &Worker{}
	w.SetProxy("http://127.0.0.1:9999", "/tmp/ca.pem")
	if addr, ca := w.proxy(); addr != "http://127.0.0.1:9999" || ca != "/tmp/ca.pem" {
		t.Fatalf("proxy() = %q, %q; want the snapshot", addr, ca)
	}
}
