package egress

import (
	"hash/fnv"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A persona is one coherent browser identity: a User-Agent plus the headers a
// real client of that family sends alongside it. Under a noise profile the
// governed transports and the capture proxy stamp every target-bound request
// with one persona, so the traffic a target sees looks like one browser session
// instead of a mix of tool defaults (Go-http-client, norma, curl,
// python-requests), which is the easiest content-layer fingerprint there is.
//
// What a persona deliberately does not cover: the TLS ClientHello (Go's stack
// keeps its own JA3/JA4 unless a uTLS-style impersonation is wired in) and
// header order (net/http writes headers in sorted order). Those remain
// transport-level tells; the persona removes the application-layer ones.
//
// The table is static on purpose: coherence matters more than freshness. Keep
// the versions roughly current; LUMEN_TARGET_USER_AGENT stays the way to pin an
// exact identity for an engagement.
type Persona struct {
	UserAgent       string
	SecChUA         string // empty: this family sends no client hints (Firefox, Safari)
	SecChUAMobile   string
	SecChUAPlatform string
	Accept          string
	AcceptEncoding  string // the browser's content-codings; the transport decodes the response
	AcceptLanguage  string
	// Family is the browser family ("chrome", "firefox", "safari"), used to pick a
	// matching TLS ClientHello (tlsimp.go) so the JA3/JA4 agrees with the headers.
	Family string
}

var personas = []Persona{
	{
		UserAgent:       "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		SecChUA:         `"Google Chrome";v="131", "Chromium";v="131", "Not?A_Brand";v="24"`,
		SecChUAMobile:   "?0",
		SecChUAPlatform: `"Windows"`,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7",
		AcceptEncoding:  "gzip, deflate, br, zstd",
		AcceptLanguage:  "en-US,en;q=0.9",
		Family:          "chrome",
	},
	{
		UserAgent:       "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36",
		SecChUA:         `"Google Chrome";v="130", "Chromium";v="130", "Not?A_Brand";v="99"`,
		SecChUAMobile:   "?0",
		SecChUAPlatform: `"Linux"`,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7",
		AcceptEncoding:  "gzip, deflate, br, zstd",
		AcceptLanguage:  "en-US,en;q=0.9",
		Family:          "chrome",
	},
	{
		UserAgent:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0",
		Accept:         "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		AcceptEncoding: "gzip, deflate, br, zstd",
		AcceptLanguage: "en-US,en;q=0.5",
		Family:         "firefox",
	},
	{
		UserAgent:      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.6 Safari/605.1.15",
		Accept:         "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		AcceptEncoding: "gzip, deflate, br",
		AcceptLanguage: "en-US,en;q=0.9",
		Family:         "safari",
	},
}

// personaFamilyFor is the browser family of the persona chosen for a request's
// (task, host) — the same selection the header layer uses — so the TLS hello can
// match the HTTP identity.
func personaFamilyFor(task, host string) string {
	return personaFor(personaKeyForTask(task, host)).Family
}

// toolUserAgent matches the User-Agent values that announce an automated tool:
// the defaults of Go's net/http, of the fetch tool, and of the clients Bash
// commands typically reach for. A request carrying one gets the persona's
// instead; a User-Agent that does not match (the operator configured one in a
// custom tool, or a rule set it) is kept.
var toolUserAgent = regexp.MustCompile(`(?i)^(go-http-client|norma|artex|lumen|curl|wget|python-(?:requests|urllib|http)|libwww|java/|apache-httpclient|okhttp|axios|node-fetch|undici|scrapy|aiohttp|httpx|gobuster|ffuf|feroxbuster|dirsearch)\b`)

// browserEncodings is the Accept-Encoding the browser behind ua sends, or ""
// when ua is not a browser's (a non-browser UA keeps the client's own value).
// Safari has no zstd; Chromium and Firefox do, as the personas say.
func browserEncodings(ua string) string {
	if !strings.HasPrefix(ua, "Mozilla/") {
		return ""
	}
	if strings.Contains(ua, "Safari/") && !strings.Contains(ua, "Chrome/") && !strings.Contains(ua, "Chromium/") {
		return "gzip, deflate, br"
	}
	return "gzip, deflate, br, zstd"
}

// isToolUserAgent reports whether ua is a known tool default rather than a
// deliberate identity.
func isToolUserAgent(ua string) bool { return toolUserAgent.MatchString(strings.TrimSpace(ua)) }

// personaFor picks the persona for a key: stable per key, uniform across the
// table. Transport callers key on the task (one task, one browser); callers
// without a task context key on host and hour, so proxied requests stay
// consistent within a session and vary across hosts and time.
func personaFor(key string) Persona {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return personas[int(h.Sum64()%uint64(len(personas)))]
}

// personaKeyForTask is the persona key of a governed request: the task when the
// context carries one, else the host and the current hour.
func personaKeyForTask(task, host string) string {
	if task != "" {
		return "task:" + task
	}
	return host + "@" + strconv.FormatInt(time.Now().Unix()/3600, 10)
}

// setClientHints writes the persona's client-hint headers (Chrome) or clears
// any stale ones (families that send none).
func (p Persona) setClientHints(set func(k, v string)) {
	if p.SecChUA == "" {
		set("Sec-CH-UA", "")
		set("Sec-CH-UA-Mobile", "")
		set("Sec-CH-UA-Platform", "")
		return
	}
	set("Sec-CH-UA", p.SecChUA)
	set("Sec-CH-UA-Mobile", p.SecChUAMobile)
	set("Sec-CH-UA-Platform", p.SecChUAPlatform)
}

// applyPersona shapes h in place: a tool-default User-Agent becomes the
// persona's (with coherent client hints), missing browser headers are filled on
// document-like GETs, and Accept-Language is filled everywhere. Headers the
// caller set deliberately are never overwritten. Idempotent.
func applyPersona(h http.Header, p Persona, method string) (personified bool) {
	set := func(k, v string) {
		if v == "" {
			h.Del(k)
		} else {
			h.Set(k, v)
		}
	}
	if ua := h.Get("User-Agent"); ua == "" || isToolUserAgent(ua) {
		h.Set("User-Agent", p.UserAgent)
		p.setClientHints(set)
		personified = true
	}
	// Accept must match the identity we present: fill it when missing, and when we
	// took over a tool UA also replace the tool-generic */* (curl/wget/requests all
	// send it) — a */* beside a Chrome UA is a fingerprint tell. A deliberate Accept
	// the caller set (e.g. application/json) is left as their intent.
	if method == http.MethodGet {
		if a := h.Get("Accept"); a == "" || (personified && a == "*/*") {
			h.Set("Accept", p.Accept)
		}
	}
	if h.Get("Accept-Language") == "" {
		h.Set("Accept-Language", p.AcceptLanguage)
	}
	return personified
}

// ScrubRequest shapes one proxied request's headers under the current noise
// profile: the persona of its host (personaKeyForTask with no task), a Referer
// from a recent page of the same host, and nothing else. The capture proxy
// calls it for every intercepted request before rewrite rules run, so a rule
// can still override anything; Authorization, Cookie and body headers are
// never touched. No-op headers keep their values.
func ScrubRequest(h http.Header, hostKey, method, targetURL string) {
	p := personaFor(personaKeyForTask("", hostKey))
	// A tool's Accept-Encoding (curl: none, or its own --compressed list) beside
	// a browser UA is a tell: send the persona's, and the proxy decodes the
	// response back to identity for the client (ProxyDecodes), which every client
	// accepts. A Range request keeps the client's: its offsets name encoded bytes.
	if applyPersona(h, p, method) && p.AcceptEncoding != "" && h.Get("Range") == "" {
		h.Set("Accept-Encoding", p.AcceptEncoding)
	}
	if h.Get("Referer") == "" {
		if ref := Current().referer(hostKey, targetURL); ref != "" {
			h.Set("Referer", ref)
		}
	}
}

// ProxyDecodes reports whether the capture proxy must decode a response to
// identity before the client gets it: the request (h, as sent upstream) carries
// the Accept-Encoding ScrubRequest put there, so the client may not handle the
// coding. A client that sent that same value itself just gets identity, which
// it accepts too.
func ProxyDecodes(h http.Header, hostKey string) bool {
	if CurrentProfile().RPS <= 0 {
		return false
	}
	ae := personaFor(personaKeyForTask("", hostKey)).AcceptEncoding
	return ae != "" && h.Get("Accept-Encoding") == ae
}

// TrackPage records that rawURL on hostKey returned an HTML page, so later
// requests to the same host can carry it as their Referer. The capture proxy
// calls it from its response hook; the governed transports record their own.
func TrackPage(hostKey, rawURL string) { Current().notePage(hostKey, rawURL) }

// NoteThrottle records a 429/503 from hostKey: the governor widens its spacing
// for that host (politeness) until the pressure has been gone for a while.
func NoteThrottle(hostKey string) { Current().throttle(hostKey) }

// pageRef is one recent HTML page of a host, for the Referer memory.
type pageRef struct {
	url string
	at  time.Time
}

// pageTTL bounds how long a page stays referer-worthy; recentPages caps the
// ring per host.
const (
	pageTTL     = 15 * time.Minute
	recentPages = 8
)

// notePage records url as a recent page of host, newest last.
func (g *Governor) notePage(host, url string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	pages := g.pages[host]
	if n := len(pages); n > 0 && pages[n-1].url == url {
		pages[n-1].at = time.Now()
	} else {
		pages = append(pages, pageRef{url: url, at: time.Now()})
		if len(pages) > recentPages {
			pages = pages[len(pages)-recentPages:]
		}
	}
	if len(g.pages) > 128 { // opportunistic sweep so idle hosts do not pile up
		for k, v := range g.pages {
			if len(v) == 0 || time.Since(v[len(v)-1].at) > pageTTL {
				delete(g.pages, k)
			}
		}
	}
	g.pages[host] = pages
}

// referer returns the newest non-expired page of host that is not the target
// URL itself, or "".
func (g *Governor) referer(host, target string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	pages := g.pages[host]
	for i := len(pages) - 1; i >= 0; i-- {
		if p := pages[i]; p.url != target && time.Since(p.at) <= pageTTL {
			return p.url
		}
	}
	return ""
}

// cookieEntry is one stored cookie value with its expiry.
type cookieEntry struct {
	value string
	exp   time.Time
}

// cookieJar holds the cookies one task's requests set on one host, in the
// order they arrived. Deliberately not RFC 6265: host-scoped (no domain or
// path matching), last value wins, expiry capped — enough for the realistic
// cookie echo a fingerprinter looks for, with none of the sharps.
type cookieJar struct {
	order []string
	vals  map[string]cookieEntry
}

const (
	maxCookiesPerJar = 32
	maxCookieAge     = time.Hour
	maxCookieJars    = 512
)

// storeCookies merges resp's Set-Cookie values into the task+host jar.
func (g *Governor) storeCookies(task, host string, cookies []*http.Cookie) {
	if task == "" || len(cookies) == 0 {
		return
	}
	key := task + "\x00" + host
	g.mu.Lock()
	defer g.mu.Unlock()
	jar := g.cookies[key]
	if jar == nil {
		if len(g.cookies) >= maxCookieJars {
			g.sweepCookies()
			if len(g.cookies) >= maxCookieJars {
				return // give up rather than grow without bound
			}
		}
		jar = &cookieJar{vals: map[string]cookieEntry{}}
		g.cookies[key] = jar
	}
	now := time.Now()
	for _, c := range cookies {
		if c.Name == "" {
			continue
		}
		exp := now.Add(maxCookieAge)
		if c.MaxAge > 0 {
			exp = now.Add(time.Duration(c.MaxAge) * time.Second)
		} else if c.MaxAge < 0 {
			exp = now // expired: dropped below
		} else if !c.Expires.IsZero() {
			exp = c.Expires
		}
		if _, ok := jar.vals[c.Name]; !ok {
			jar.order = append(jar.order, c.Name)
		}
		jar.vals[c.Name] = cookieEntry{value: c.Value, exp: exp}
	}
	for len(jar.order) > maxCookiesPerJar {
		old := jar.order[0]
		jar.order = jar.order[1:]
		delete(jar.vals, old)
	}
}

// cookieHeader returns "n=v; n2=v2" for the task+host jar, dropping expired
// entries, or "" when there is none.
func (g *Governor) cookieHeader(task, host string) string {
	if task == "" {
		return ""
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	jar := g.cookies[task+"\x00"+host]
	if jar == nil {
		return ""
	}
	now := time.Now()
	var b strings.Builder
	for _, name := range jar.order {
		e, ok := jar.vals[name]
		if !ok || now.After(e.exp) {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("; ")
		}
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(e.value)
	}
	if b.Len() == 0 {
		return ""
	}
	return b.String()
}

// sweepCookies drops jars with nothing left in them; called under g.mu.
func (g *Governor) sweepCookies() {
	now := time.Now()
	for key, jar := range g.cookies {
		live := jar.order[:0]
		for _, name := range jar.order {
			if e, ok := jar.vals[name]; ok && now.Before(e.exp) {
				live = append(live, name)
				continue
			}
			delete(jar.vals, name)
		}
		if len(live) == 0 {
			delete(g.cookies, key)
			continue
		}
		jar.order = live
	}
}

// personaNames returns the sorted UA list, for tests.
func personaNames() []string {
	out := make([]string, 0, len(personas))
	for _, p := range personas {
		out = append(out, p.UserAgent)
	}
	sort.Strings(out)
	return out
}
