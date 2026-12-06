package egress

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	utls "github.com/refraction-networking/utls"
)

// TLS impersonation. Go's crypto/tls ClientHello is one of the loudest
// remaining fingerprints a target's defenses can match on (JA3/JA4): it names
// the process as a Go program before any HTTP header is read. When TLS
// impersonation is active, the transports that dial targets directly
// (the http custom tools and the enrich probe under a gated scope) shake hands
// through uTLS with a browser's ClientHello — extensions, cipher order and key
// shares included.
//
// Scope and limits, stated plainly:
//   - This file covers direct dials (the http custom tools, the enrich probe).
//     The recording proxy's own upstream handshake is impersonated separately
//     (ProxyServerHello, wired into the vendored go-mitmproxy), so a request a
//     tool routes through the proxy (curl, WebFetch) is browser-coherent at the
//     TLS layer too. Transparently tunneled traffic is still the client's own
//     TLS (curl is curl) — the proxy never sees its ClientHello to replace it.
//   - The impersonated hello offers HTTP/1.1 in ALPN only. Go's HTTP/1
//     Transport cannot speak HTTP/2 over a custom TLS dial (verified), so
//     offering h2 would negotiate it and then fail; every major server still
//     accepts HTTP/1.1, and the ClientHello match is the gate most defenses
//     pass first. A browser User-Agent over HTTP/1.1 is a coherence
//     imperfection a strict h2-fingerprint check could notice.
//   - It does not reshape HTTP/2 SETTINGS or header order (no h2 is spoken
//     here; header order on h1 remains Go's sorted order).
//
// LUMEN_TLS_IMPERSONATE selects the hello: unset or "auto" follows the noise
// profile (a browser hello when a profile is active, none when it is off);
// "chrome", "firefox", "safari" or "ios" force that hello regardless of the
// profile; "off" disables it. A dial falls back to a plain crypto/tls
// handshake whenever impersonation is off, so the profile can be switched at
// runtime without rebuilding the transport.
const tlsImpersonateEnv = "LUMEN_TLS_IMPERSONATE"

var (
	tlsImpOnce sync.Once
	tlsImpMode string
)

func initTLSImpersonate() {
	tlsImpMode = strings.ToLower(strings.TrimSpace(os.Getenv(tlsImpersonateEnv)))
	switch tlsImpMode {
	case "", "auto", "chrome", "firefox", "safari", "ios", "off":
	default:
		log.Printf("[egress] %s=%q is not auto, chrome, firefox, safari, ios or off; using auto", tlsImpersonateEnv, tlsImpMode)
		tlsImpMode = "auto"
	}
}

// tlsImpersonate reports whether impersonation is on at all (not which hello).
// In auto mode it follows the noise profile. Use helloFor for the per-dial hello.
func tlsImpersonate() (id utls.ClientHelloID, ok bool) {
	tlsImpOnce.Do(initTLSImpersonate)
	switch tlsImpMode {
	case "chrome":
		return utls.HelloChrome_120, true
	case "firefox":
		return utls.HelloFirefox_120, true
	case "safari":
		return utls.HelloSafari_16_0, true
	case "ios":
		return utls.HelloIOS_14, true
	case "off":
		return utls.ClientHelloID{}, false
	default: // auto: follow the noise profile
		return utls.HelloChrome_120, CurrentProfile().RPS > 0
	}
}

// helloFor is the ClientHello for one handshake to host, under ctx. A forced
// LUMEN_TLS_IMPERSONATE wins; "off" disables; in auto mode the hello matches the
// browser family of the persona the header layer will use for this (task, host),
// so the JA3/JA4 and the User-Agent/client-hints agree.
func helloFor(ctx context.Context, host string) (utls.ClientHelloID, bool) {
	tlsImpOnce.Do(initTLSImpersonate)
	switch tlsImpMode {
	case "chrome", "firefox", "safari", "ios", "off":
		return tlsImpersonate()
	default: // auto
		if CurrentProfile().RPS <= 0 {
			return utls.ClientHelloID{}, false
		}
		return helloForFamily(personaFamilyFor(taskKey(ctx), host)), true
	}
}

// hostKeyForDial derives the persona host key from a dial addr, matching
// HostKey's rule (drop the default 443) so the TLS hello keys on the same persona
// the header layer picks for this host.
func hostKeyForDial(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return strings.ToLower(addr)
	}
	host = strings.ToLower(host)
	if port == "" || port == "443" {
		return host
	}
	return net.JoinHostPort(host, port)
}

// helloForFamily maps a persona browser family to its uTLS ClientHello.
func helloForFamily(family string) utls.ClientHelloID {
	switch family {
	case "firefox":
		return utls.HelloFirefox_120
	case "safari":
		return utls.HelloSafari_16_0
	default:
		return utls.HelloChrome_120
	}
}

// impersonatedSpec returns a fresh ClientHelloSpec of the hello id with the
// ALPN pinned to what the transport can actually speak (nextProtosOf:
// HTTP/1.1 only). The preset hellos bake h2 into their ALPN extension, and
// both applyPresetByID and ApplyConfig would copy that over any Config
// setting — so the spec itself is what gets patched. A fresh spec per dial,
// not a cached one: the hello builder mutates the spec's extensions in place
// (session tickets, key shares), and a reused spec hands the next dial broken
// handshake state.
func impersonatedSpec(id utls.ClientHelloID) (*utls.ClientHelloSpec, error) {
	spec, err := utls.UTLSIdToSpec(id)
	if err != nil {
		return nil, err
	}
	alpn := nextProtosOf(nil)
	for _, ext := range spec.Extensions {
		if a, ok := ext.(*utls.ALPNExtension); ok {
			a.AlpnProtocols = alpn
		}
	}
	return &spec, nil
}

// ImpersonateTLS installs the impersonating TLS dial on tr, replacing its
// DialContext path for https. It returns tr (for chaining). The caller keeps
// its own TLSClientConfig: its verification settings (root pool,
// InsecureSkipVerify) carry over to both the uTLS and the fallback handshake.
func ImpersonateTLS(tr *http.Transport) *http.Transport {
	if tr == nil {
		return tr
	}
	dial := tr.DialContext
	if dial == nil {
		d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
		dial = d.DialContext
	}
	base := tr.TLSClientConfig
	tr.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		raw, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		host, _, serr := net.SplitHostPort(addr)
		if serr != nil {
			host = addr
		}
		alpn := nextProtosOf(base)
		if id, ok := helloFor(ctx, hostKeyForDial(addr)); ok {
			spec, serr := impersonatedSpec(id)
			if serr != nil {
				_ = raw.Close()
				return nil, serr
			}
			cfg := &utls.Config{
				ServerName:         host,
				NextProtos:         alpn,
				RootCAs:            rootPoolOf(base),
				InsecureSkipVerify: insecureOf(base),
			}
			u := utls.UClient(raw, cfg, utls.HelloCustom)
			// HelloCustom leaves the extensions to us: apply the patched spec,
			// whose ALPN the later ApplyConfig then copies into the hello.
			if err := u.ApplyPreset(spec); err != nil {
				_ = raw.Close()
				return nil, err
			}
			if err := u.HandshakeContext(ctx); err != nil {
				_ = raw.Close()
				return nil, err
			}
			return u, nil
		}
		cfg := base.Clone()
		if cfg == nil {
			cfg = &tls.Config{}
		}
		if cfg.ServerName == "" {
			cfg.ServerName = host
		}
		cfg.NextProtos = alpn
		c := tls.Client(raw, cfg)
		if err := c.HandshakeContext(ctx); err != nil {
			_ = raw.Close()
			return nil, err
		}
		return c, nil
	}
	return tr
}

// nextProtosOf is the ALPN list of a dial through this transport: HTTP/1.1
// only. Go's HTTP/1 Transport cannot speak HTTP/2 over a custom TLS dial, so
// offering h2 would negotiate it and then fail on the first request; HTTP/1.1
// is universally served. The fallback dial uses the same list to stay coherent.
func nextProtosOf(base *tls.Config) []string {
	if base != nil && len(base.NextProtos) > 0 {
		for _, p := range base.NextProtos {
			if p == "http/1.1" {
				return []string{"http/1.1"}
			}
		}
	}
	return []string{"http/1.1"}
}

func rootPoolOf(base *tls.Config) *x509.CertPool {
	if base == nil {
		return nil
	}
	return base.RootCAs
}

func insecureOf(base *tls.Config) bool {
	return base != nil && base.InsecureSkipVerify
}

// Impersonating reports whether the next TLS handshake would use a browser
// ClientHello (LUMEN_TLS_IMPERSONATE, or auto under an active noise profile).
func Impersonating() bool {
	_, ok := tlsImpersonate()
	return ok
}

// ProxyServerHello is the capture proxy's upstream ClientHello chooser: when
// impersonation is active, the proxy's own TLS handshake to the target uses the
// hello of the persona for that host (keyed like ScrubRequest, on host only), so
// a curl/WebFetch request routed through the proxy shows the target a browser
// JA3/JA4 instead of the real client's. Off when not impersonating, so ordinary
// captured traffic keeps the stock handshake. Wired to the proxy at startup.
func ProxyServerHello(serverName string) (utls.ClientHelloID, bool) {
	if !Impersonating() {
		return utls.ClientHelloID{}, false
	}
	return helloForFamily(personaFamilyFor("", strings.ToLower(serverName))), true
}
