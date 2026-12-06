// Package egress is the governor the platform-owned HTTP requests to a target
// pass through (WebFetch, the http custom tools, the enrich probe). A noise
// profile (the noise_profile setting, else LUMEN_NOISE_PROFILE; SetProfile
// changes it at runtime) sets every lever: a token bucket, a jitter and a
// concurrency cap per host, a global concurrency cap, backoff on 429/503, and,
// for the GET requests of one task, coalescing and a short cache. The default
// profile, off, is a strict passthrough: requests and timing are unchanged.
package egress

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"

	"github.com/Autumn-27/artex/intercept"
)

// Profile is one noise level. The zero Profile is off. Later levers (scanner
// flags, proxy throttle) are new fields here.
type Profile struct {
	Name        string
	RPS         float64       // token refill per host, requests per second; 0 = off
	Burst       int           // bucket size per host
	MaxPerHost  int           // requests in flight per host
	MaxGlobal   int           // requests in flight across all hosts
	Jitter      float64       // each send waits an exponential sample of [0, min(Jitter/RPS, MaxJitter)]
	PauseChance float64       // chance a send also waits one human pause (2-12 base spacings)
	CacheTTL    time.Duration // per-task cache of identical GETs; 0 = coalescing only
	MaxRetries  int           // retries after a 429/503 (bodiless GET/HEAD/OPTIONS only)
	BaseDelay   time.Duration // backoff without Retry-After, doubled per retry
	MaxDelay    time.Duration // cap of one backoff; a longer Retry-After is not retried
	UserAgent   string        // LUMEN_TARGET_USER_AGENT, set on every request when non-empty; "" = persona decides
}

// MaxJitter caps the jitter of one send.
const MaxJitter = 250 * time.Millisecond

// Profiles are the values of LUMEN_NOISE_PROFILE besides off (the default).
// PauseChance scales with the profile's tempo: the pause spans 2-12 base
// spacings (2/RPS to 12/RPS), so quiet reads a page for seconds while
// aggressive merely breathes.
var Profiles = map[string]Profile{
	"quiet":      {Name: "quiet", RPS: 2, Burst: 4, MaxPerHost: 1, MaxGlobal: 8, Jitter: 0.5, PauseChance: 0.04, CacheTTL: time.Minute, MaxRetries: 3, BaseDelay: 2 * time.Second, MaxDelay: time.Minute},
	"balanced":   {Name: "balanced", RPS: 5, Burst: 10, MaxPerHost: 2, MaxGlobal: 16, Jitter: 0.2, PauseChance: 0.02, CacheTTL: 30 * time.Second, MaxRetries: 3, BaseDelay: time.Second, MaxDelay: 30 * time.Second},
	"aggressive": {Name: "aggressive", RPS: 20, Burst: 40, MaxPerHost: 4, MaxGlobal: 32, Jitter: 0.1, PauseChance: 0.008, CacheTTL: 10 * time.Second, MaxRetries: 2, BaseDelay: 500 * time.Millisecond, MaxDelay: 10 * time.Second},
}

// ProfileByName returns the profile name names (off, quiet, balanced or
// aggressive, any case); ok is false for any other name, "" included. A profile
// other than off carries LUMEN_TARGET_USER_AGENT; off stays a strict passthrough.
func ProfileByName(name string) (p Profile, ok bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "off" {
		return Profile{Name: "off"}, true
	}
	if p, ok = Profiles[name]; !ok {
		return Profile{Name: "off"}, false
	}
	if ua := strings.TrimSpace(os.Getenv("LUMEN_TARGET_USER_AGENT")); strings.ContainsFunc(ua, unicode.IsControl) {
		log.Printf("[egress] LUMEN_TARGET_USER_AGENT contains a control character; ignored")
	} else {
		p.UserAgent = ua
	}
	return p, true
}

// ProfileFromEnv returns the profile LUMEN_NOISE_PROFILE names; unset, "off" or
// unknown is off.
func ProfileFromEnv() Profile {
	name := strings.TrimSpace(os.Getenv("LUMEN_NOISE_PROFILE"))
	p, ok := ProfileByName(name)
	if !ok && name != "" {
		log.Printf("[egress] LUMEN_NOISE_PROFILE=%q is not off, quiet, balanced or aggressive; using off", name)
	}
	return p
}

// current is the governor new requests use. SetProfile replaces it; a request
// already in flight keeps the governor it started on, so its slots are
// released where they were taken.
var (
	current      atomic.Pointer[Governor]
	initCurrent  sync.Once
	reporterOnce sync.Once
)

// Current returns the governor of the process: the one SetProfile published
// last, or, before any SetProfile, one built from the environment on first use.
// WebFetch, the http custom tools and the enrich probe resolve it per request.
func Current() *Governor {
	if g := current.Load(); g != nil {
		return g
	}
	initCurrent.Do(func() {
		g := New(ProfileFromEnv())
		if current.CompareAndSwap(nil, g) {
			log.Printf("[egress] noise profile: %s", g.p.Name)
		}
		startReporter()
	})
	return current.Load()
}

// CurrentProfile is the profile of Current.
func CurrentProfile() Profile { return Current().p }

// SetProfile builds a governor for p and publishes it: new requests use it,
// requests in flight finish on the previous one. The counters start afresh.
func SetProfile(p Profile) *Governor {
	g := New(p)
	current.Store(g)
	log.Printf("[egress] noise profile: %s", g.p.Name)
	startReporter()
	return g
}

// startReporter starts the one package-level ticker that logs, once a minute,
// the noise counter of each host of the current governor. SetProfile never
// starts another.
func startReporter() {
	reporterOnce.Do(func() {
		go func() {
			t := time.NewTicker(time.Minute)
			defer t.Stop()
			for range t.C {
				for _, l := range Current().report() {
					log.Print(l)
				}
			}
		}()
	})
}

// Governor holds the per-host state and the per-task response cache, plus the
// persona state (recent pages per host for Referer, cookies per task+host).
type Governor struct {
	p       Profile
	global  chan struct{}
	mu      sync.Mutex
	hosts   map[string]*hostState
	flights map[string]*flight
	pages   map[string][]pageRef
	cookies map[string]*cookieJar
}

type hostState struct {
	slots     chan struct{}
	tokens    float64
	last      time.Time
	notBefore time.Time // end of a 429/503 backoff
	// politeness: 1 at rest, grows on every 429/503, halves every
	// politeDecay without one. It multiplies the spacing a host gets.
	polite       float64
	lastThrottle time.Time
	// noise counter of the current minute, and the peak per minute so far
	sent, dupes, inflight, peakInflight, peakRPM int
}

// Politeness bounds and decay: one 429/503 multiplies the spacing by
// politeStep (capped at politeMax); after politeDecay without pressure it
// halves back toward 1.
const (
	politeStep  = 1.75
	politeMax   = 8
	politeDecay = 2 * time.Minute
)

type flight struct {
	done chan struct{}
	val  any
	err  error
	exp  time.Time // zero until cached
}

// New builds a Governor for p.
func New(p Profile) *Governor {
	return &Governor{p: p, global: make(chan struct{}, max(p.MaxGlobal, 1)), hosts: map[string]*hostState{}, flights: map[string]*flight{}, pages: map[string][]pageRef{}, cookies: map[string]*cookieJar{}}
}

func (g *Governor) off() bool { return g.p.RPS <= 0 }

// Profile is the profile g was built for.
func (g *Governor) Profile() Profile { return g.p }

// HostKey is the lowercased host, with the port when it is not the default.
func HostKey(u *url.URL) string {
	h, p := strings.ToLower(u.Hostname()), u.Port()
	if p == "" || (u.Scheme == "http" && p == "80") || (u.Scheme == "https" && p == "443") {
		return h
	}
	return net.JoinHostPort(h, p)
}

func (g *Governor) jitterBound() time.Duration {
	return min(time.Duration(g.p.Jitter/g.p.RPS*float64(time.Second)), MaxJitter)
}

// spread is the extra wait of one send, in place of a uniform jitter: a
// capped exponential sample (many short gaps, a long tail — real browsing
// arrivals are bursty, not metronomic, and uniform intervals are the first
// thing an interval-distribution check flags), plus, with PauseChance, one
// human pause of 2-12 base spacings (reading a page, following a thought).
func (g *Governor) spread() time.Duration {
	d := g.expPart()
	if g.p.PauseChance > 0 && rand.Float64() < g.p.PauseChance {
		d += g.pausePart()
	}
	return d
}

// expPart is the jitter component of spread: an exponential sample capped at
// the jitter bound.
func (g *Governor) expPart() time.Duration {
	b := g.jitterBound()
	d := time.Duration(-math.Log(1-rand.Float64()) * 0.5 * float64(b))
	return min(d, b)
}

// pausePart is one human pause: 2-12 base spacings of the host (2/RPS to
// 12/RPS), so it scales with the profile's tempo.
func (g *Governor) pausePart() time.Duration {
	return time.Duration((2 + 10*rand.Float64()) / g.p.RPS * float64(time.Second))
}

func (g *Governor) host(key string) *hostState {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.hostLocked(key)
}

// hostLocked is host for callers already holding g.mu.
func (g *Governor) hostLocked(key string) *hostState {
	h := g.hosts[key]
	if h == nil {
		h = &hostState{slots: make(chan struct{}, max(g.p.MaxPerHost, 1)), tokens: float64(g.p.Burst), last: time.Now(), polite: 1}
		g.hosts[key] = h
	}
	return h
}

// acquire waits for a host slot, a token of the host's bucket (or the end of
// its backoff) plus the jitter, then a global slot, taken last so a waiting
// host holds no global slot. release frees both; it may be called twice.
func (g *Governor) acquire(ctx context.Context, key string) (release func(), err error) {
	h := g.host(key)
	select {
	case h.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err = sleep(ctx, g.reserve(h)+g.spread()); err == nil {
		select {
		case g.global <- struct{}{}:
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	if err != nil {
		<-h.slots
		return nil, err
	}
	g.mu.Lock()
	h.sent++
	h.inflight++
	h.peakInflight = max(h.peakInflight, h.inflight)
	g.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() { g.mu.Lock(); h.inflight--; g.mu.Unlock(); <-g.global; <-h.slots })
	}, nil
}

// reserve takes a token from h and returns how long to wait for it. When the
// host is being impolite (it answered 429/503 recently), the wait also enforces
// a minimum spacing of polite/RPS since the previous send, so a lone client
// slows down too, not just concurrent ones; the politeness halves toward 1
// after politeDecay without pressure.
func (g *Governor) reserve(h *hostState) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	since := now.Sub(h.last)
	h.tokens = min(float64(g.p.Burst), h.tokens+since.Seconds()*g.p.RPS) - 1
	h.last = now
	if h.polite > 1 && now.Sub(h.lastThrottle) >= politeDecay {
		h.polite = max(1, h.polite/2)
		h.lastThrottle = now
	}
	wait := max(time.Duration(-h.tokens/g.p.RPS*float64(time.Second)), h.notBefore.Sub(now), 0)
	if h.polite > 1 && g.p.RPS > 0 {
		gap := time.Duration(float64(time.Second) * h.polite / g.p.RPS)
		if extra := gap - since; extra > 0 {
			wait += extra
		}
	}
	return wait
}

// throttle records that host pushed back with a 429/503: its spacing grows.
func (g *Governor) throttle(host string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.hostLocked(host)
	h.polite = min(h.polite*politeStep, politeMax)
	h.lastThrottle = time.Now()
}

// backoff is the wait after a 429/503: Retry-After (seconds or HTTP date), else
// BaseDelay doubled per retry, capped at MaxDelay. ok is false when Retry-After
// asks for more than MaxDelay.
func (g *Governor) backoff(h http.Header, attempt int) (d time.Duration, ok bool) {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
		maxSec := int64(g.p.MaxDelay / time.Second)
		if maxSec < 0 {
			maxSec = 0
		}
		if n > maxSec {
			return 0, false
		}
		return time.Duration(n) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(time.Until(t), 0), time.Until(t) <= g.p.MaxDelay
	}
	if d = g.p.BaseDelay << attempt; d <= 0 || d > g.p.MaxDelay {
		d = g.p.MaxDelay
	}
	return d, true
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// report returns one noise line per active host and starts a new minute.
func (g *Governor) report() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for key, h := range g.hosts {
		if h.sent == 0 && h.dupes == 0 {
			continue
		}
		h.peakRPM = max(h.peakRPM, h.sent)
		out = append(out, fmt.Sprintf("[egress] noise profile=%s host=%s rpm=%d peak_rpm=%d peak_inflight=%d duplicates_avoided=%d politeness=%.2f",
			g.p.Name, key, h.sent, h.peakRPM, h.peakInflight, h.dupes, h.polite))
		h.sent, h.dupes, h.peakInflight = 0, 0, h.inflight
	}
	sort.Strings(out)
	return out
}

// HostNoise is the noise counter of one host: the current minute (RPM,
// DuplicatesAvoided, PeakInflight), the peak per minute so far, the requests
// in flight now, and the host's politeness (1 at rest, higher under pressure).
type HostNoise struct {
	Host              string  `json:"host"`
	RPM               int     `json:"rpm"`
	PeakRPM           int     `json:"peak_rpm"`
	PeakInflight      int     `json:"peak_inflight"`
	Inflight          int     `json:"inflight"`
	DuplicatesAvoided int     `json:"duplicates_avoided"`
	Politeness        float64 `json:"politeness"`
}

// Snapshot returns the counter of every host that has sent or deduplicated a
// request, sorted by host. Unlike report it starts no new minute.
func (g *Governor) Snapshot() []HostNoise {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := []HostNoise{}
	for key, h := range g.hosts {
		if h.sent == 0 && h.dupes == 0 && h.inflight == 0 && h.peakRPM == 0 {
			continue
		}
		out = append(out, HostNoise{Host: key, RPM: h.sent, PeakRPM: max(h.peakRPM, h.sent),
			PeakInflight: h.peakInflight, Inflight: h.inflight, DuplicatesAvoided: h.dupes, Politeness: h.polite})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Host < out[j].Host })
	return out
}

var errNotShared = errors.New("egress: response not shared")

// share runs fn once for the concurrent callers of key and keeps its value for
// the ttl fn returns. A caller that waited on a flight that failed for a reason
// of the leader's own (its context, a response too large to share) runs fn
// itself, uncached; fn paces its own send (transport.send goes through
// acquire), so that request is paced like any other.
func (g *Governor) share(ctx context.Context, host, key string, fn func() (any, time.Duration, error)) (any, error) {
	g.mu.Lock()
	f := g.flights[key]
	if f != nil && !f.exp.IsZero() && time.Now().After(f.exp) {
		f = nil
	}
	if f != nil {
		g.mu.Unlock()
		select {
		case <-f.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if errors.Is(f.err, errNotShared) || errors.Is(f.err, context.Canceled) || errors.Is(f.err, context.DeadlineExceeded) {
			v, _, err := fn()
			return v, err
		}
		h := g.host(host)
		g.mu.Lock()
		h.dupes++
		g.mu.Unlock()
		return f.val, f.err
	}
	f = &flight{done: make(chan struct{})}
	g.flights[key] = f
	for k, o := range g.flights {
		if !o.exp.IsZero() && time.Now().After(o.exp) {
			delete(g.flights, k)
		}
	}
	g.mu.Unlock()
	v, ttl, err := fn()
	f.val, f.err = v, err
	g.mu.Lock()
	if err == nil && ttl > 0 {
		f.exp = time.Now().Add(ttl)
	} else if g.flights[key] == f {
		delete(g.flights, key)
	}
	close(f.done)
	g.mu.Unlock()
	return v, err
}

// taskKey identifies the task (or conversation) of ctx; "" when there is none,
// and then nothing is coalesced or cached.
func taskKey(ctx context.Context) string {
	s, _ := intercept.TargetScopeFromContext(ctx)
	if s.TaskID != "" {
		return "task:" + s.TaskID
	}
	if s.ConversationID != 0 {
		return "conv:" + strconv.FormatInt(s.ConversationID, 10)
	}
	return ""
}

// Do runs fn as one send to u for a caller whose HTTP client is not ours
// (WebFetch): only the rate, jitter and concurrency of u's host. Nothing is
// coalesced or cached: each WebFetch call carries its own proxy and its own
// redirect and dial gate, which a shared key would have to fingerprint
// completely; running every call keeps every gate decision, at the cost of a
// duplicate request now and then. fn hides the response, so a 429/503 is not
// retried here. Off, fn just runs.
func Do[T any](g *Governor, ctx context.Context, u *url.URL, fn func() (T, error)) (T, error) {
	if g.off() {
		return fn()
	}
	release, err := g.acquire(ctx, HostKey(u))
	if err != nil {
		var zero T
		return zero, err
	}
	defer release()
	return fn()
}

// Transport returns base (nil: http.DefaultTransport) governed by g; off, base
// itself. namespace names the client (a custom tool's key, "enrich"): it is
// part of the cache key, so clients with other proxies, gates or pins never
// share a response.
func (g *Governor) Transport(namespace string, base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	if g.off() {
		return base
	}
	return &transport{g, namespace, base}
}

type transport struct {
	g         *Governor
	namespace string
	base      http.RoundTripper
}

// Dynamic returns base (nil: http.DefaultTransport) governed by the governor
// current at each request, for a client built once and kept: a later
// SetProfile applies to its next request. Off, the request goes to base as is.
func Dynamic(namespace string, base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return dynamicTransport{namespace, base}
}

type dynamicTransport struct {
	namespace string
	base      http.RoundTripper
}

func (d dynamicTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return Current().Transport(d.namespace, d.base).RoundTrip(req)
}

const maxSharedBody = 2 << 20 // a larger response is neither coalesced nor cached

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = t.shape(req)
	task := taskKey(req.Context())
	if task == "" || req.Method != http.MethodGet || (req.Body != nil && req.Body != http.NoBody) {
		return t.send(req)
	}
	// The key holds the headers: a request with other credentials is its own.
	// The Referer is excluded: it changes as the persona browses, while a GET's
	// response does not depend on it, and churn here would defeat the dedup.
	var hdr bytes.Buffer
	if req.Header.Get("Referer") != "" {
		kh := req.Header.Clone()
		kh.Del("Referer")
		_ = kh.Write(&hdr)
	} else {
		_ = req.Header.Write(&hdr)
	}
	var own *http.Response // the leader's response when too large to share
	key := t.namespace + "\x00" + task + "\x00GET " + req.URL.String() + "\x00" + hdr.String()
	v, err := t.g.share(req.Context(), HostKey(req.URL), key, func() (any, time.Duration, error) {
		resp, err := t.send(req)
		if err != nil {
			return nil, 0, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxSharedBody+1))
		if err != nil || len(body) > maxSharedBody {
			resp.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(body), resp.Body), resp.Body}
			own = resp
			return nil, 0, errNotShared
		}
		resp.Body.Close()
		ttl := t.g.p.CacheTTL
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			ttl = 0 // coalesced, never cached
		}
		return &stored{resp, body}, ttl, nil
	})
	if own != nil {
		return own, nil // too large to share: this caller's own response
	}
	if err != nil {
		return nil, err
	}
	s := v.(*stored)
	r := *s.resp
	r.Header, r.Body, r.ContentLength, r.Request = s.resp.Header.Clone(), io.NopCloser(bytes.NewReader(s.body)), int64(len(s.body)), req
	return &r, nil
}

// stored is a shared response; each caller gets a copy.
type stored struct {
	resp *http.Response
	body []byte
}

// decodeBody transparently decompresses a response whose Content-Encoding the
// Go transport did not handle itself. When shape sends a browser Accept-Encoding
// (gzip, deflate, br, zstd), net/http stops auto-decoding gzip and leaves the
// body compressed, so callers (and the shared-body cache) would see bytes they
// cannot read. A present Content-Encoding is the signal: Go strips it when it
// decodes, so anything left is ours to handle. Unknown codings are left as is.
func decodeBody(resp *http.Response) {
	enc := resp.Header.Get("Content-Encoding")
	if !Decodable(enc) {
		return
	}
	// A HEAD/204/304 carries the header with no body: decoding would turn the
	// empty body into a read error and hide the header from the caller.
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified ||
		(resp.Request != nil && resp.Request.Method == http.MethodHead) {
		return
	}
	r, ok := NewDecoder(enc, resp.Body)
	resp.Body = &decodedBody{r, resp.Body}
	if !ok {
		return // empty or not the declared coding: the bytes pass through untouched
	}
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("Content-Length")
	resp.ContentLength = -1
	resp.Uncompressed = true
}

// Decodable reports whether enc is a single content-coding NewDecoder handles.
func Decodable(enc string) bool {
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "gzip", "br", "zstd", "deflate":
		return true
	}
	return false
}

// NewDecoder returns a reader of body decoded per enc (gzip, br, zstd, deflate)
// and true. It returns false with a reader of body's bytes untouched when enc is
// not one of those, or body is empty or does not start like the declared coding:
// peeking (not reading) the magic bytes means a mislabeled body loses nothing.
// Closing the reader does not close body. Shared by the governed transport and
// the capture proxy, which decodes for clients whose Accept-Encoding it replaced.
func NewDecoder(enc string, body io.Reader) (io.ReadCloser, bool) {
	enc = strings.ToLower(strings.TrimSpace(enc))
	br := bufio.NewReader(body)
	h, _ := br.Peek(2)
	switch {
	case enc == "gzip" && len(h) == 2 && h[0] == 0x1f && h[1] == 0x8b:
		zr, err := gzip.NewReader(br)
		if err != nil {
			return io.NopCloser(errReader{err}), true
		}
		return zr, true
	case enc == "br" && len(h) > 0:
		return io.NopCloser(brotli.NewReader(br)), true
	case enc == "zstd" && len(h) > 0:
		// One goroutine and the browsers' 8 MB window cap (RFC 9659): the target
		// controls this stream, and the defaults would let it claim far more memory.
		zr, err := zstd.NewReader(br, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(8<<20))
		if err != nil {
			return io.NopCloser(errReader{err}), true
		}
		return zr.IOReadCloser(), true
	case enc == "deflate" && len(h) == 2:
		// HTTP "deflate" is zlib-wrapped (RFC 9110), but some servers send raw
		// deflate; accept both, as browsers do, by checking for a zlib header.
		if h[0]&0x0f == 8 && (uint16(h[0])<<8|uint16(h[1]))%31 == 0 {
			zr, err := zlib.NewReader(br)
			if err != nil {
				return io.NopCloser(errReader{err}), true
			}
			return zr, true
		}
		return flate.NewReader(br), true
	}
	return io.NopCloser(br), false
}

// decodedBody closes both the decompressor and the underlying body (which
// carries the governor's release); the decompressor's own Close does not.
type decodedBody struct {
	io.ReadCloser
	orig io.Closer
}

// errReader reports a decoder that failed after consuming the body's header, so
// the caller sees the error rather than silently truncated bytes.
type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func (d *decodedBody) Close() error {
	d.ReadCloser.Close()
	return d.orig.Close()
}

// shape applies the profile's request identity to req, cloning it only when a
// header changes (RoundTrip must not modify the caller's request). The
// operator's User-Agent (LUMEN_TARGET_USER_AGENT) replaces whatever the client
// stamped, including a tool default. Otherwise the task's persona replaces a
// tool-default or absent User-Agent and fills the browser headers a real
// client would send, a recent same-host page becomes the Referer, and the
// task's cookies for the host are added. Headers the caller set deliberately
// are kept.
func (t *transport) shape(req *http.Request) *http.Request {
	host := HostKey(req.URL)
	task := taskKey(req.Context())
	var add http.Header
	set := func(k, v string) {
		if add == nil {
			add = make(http.Header)
		}
		if v == "" {
			add.Del(k)
		} else {
			add.Set(k, v)
		}
	}
	if ua := t.g.p.UserAgent; ua != "" {
		if req.Header.Get("User-Agent") != ua {
			set("User-Agent", ua)
		}
		// A browser UA from the operator needs a browser Accept-Encoding too, not
		// Go's bare "gzip"; send decodes it like the persona's.
		if ae := browserEncodings(ua); ae != "" && req.Header.Get("Accept-Encoding") == "" {
			set("Accept-Encoding", ae)
		}
	} else {
		p := personaFor(personaKeyForTask(task, host))
		personified := false
		if ua := req.Header.Get("User-Agent"); ua == "" || isToolUserAgent(ua) {
			set("User-Agent", p.UserAgent)
			p.setClientHints(set)
			personified = true
		}
		// Match Accept to the identity: fill when missing, and when we replaced a
		// tool UA also replace the tool-generic */* (a */* next to a Chrome UA is a
		// tell). A deliberate Accept is left alone.
		if req.Method == http.MethodGet {
			if a := req.Header.Get("Accept"); a == "" || (personified && a == "*/*") {
				set("Accept", p.Accept)
			}
		}
		// Accept-Encoding must match the identity too (Go sends only "gzip"). We own
		// the response here, so send the browser's codings and decode them in send.
		// (The proxy does the same in ScrubRequest and decodes for its client.)
		if personified && p.AcceptEncoding != "" && req.Header.Get("Accept-Encoding") == "" {
			set("Accept-Encoding", p.AcceptEncoding)
		}
		if req.Header.Get("Accept-Language") == "" {
			set("Accept-Language", p.AcceptLanguage)
		}
	}
	if req.Header.Get("Referer") == "" {
		if ref := t.g.referer(host, req.URL.String()); ref != "" {
			set("Referer", ref)
		}
	}
	if req.Header.Get("Cookie") == "" {
		if c := t.g.cookieHeader(task, host); c != "" {
			set("Cookie", c)
		}
	}
	if add == nil {
		return req
	}
	r2 := req.Clone(req.Context())
	maps.Copy(r2.Header, add)
	return r2
}

// absorb records what one completed send teaches the persona state: an HTML
// page becomes Referer material, Set-Cookie values join the task's jar, and a
// 429/503 makes the host's spacing grow. Header reads only; the body is untouched.
func (t *transport) absorb(req *http.Request, resp *http.Response) {
	host := HostKey(req.URL)
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") && resp.StatusCode < 400 {
		t.g.notePage(host, req.URL.String())
	}
	if cookies := resp.Cookies(); len(cookies) > 0 {
		t.g.storeCookies(taskKey(req.Context()), host, cookies)
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		t.g.throttle(host)
	}
}

// send makes one request within the host's limits. A 429/503 pauses the host
// and, for a bodiless GET/HEAD/OPTIONS, is retried up to MaxRetries times; a
// request that may change state is never retried. The slots are held until
// the response body is closed.
func (t *transport) send(req *http.Request) (*http.Response, error) {
	host := HostKey(req.URL)
	for attempt := 0; ; attempt++ {
		release, err := t.g.acquire(req.Context(), host)
		if err != nil {
			return nil, err
		}
		resp, err := t.base.RoundTrip(req)
		if err != nil {
			release()
			return nil, err
		}
		resp.Body = &releaseBody{resp.Body, release}
		decodeBody(resp)
		t.absorb(req, resp)
		if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable {
			return resp, nil
		}
		d, ok := t.g.backoff(resp.Header, attempt)
		t.g.mu.Lock()
		h := t.g.hosts[host]
		if until := time.Now().Add(min(d, t.g.p.MaxDelay)); until.After(h.notBefore) {
			h.notBefore = until
		}
		t.g.mu.Unlock()
		idempotent := req.Method == http.MethodGet || req.Method == http.MethodHead || req.Method == http.MethodOptions
		if !ok || !idempotent || (req.Body != nil && req.Body != http.NoBody) || attempt >= t.g.p.MaxRetries {
			return resp, nil
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
	}
}

type releaseBody struct {
	io.ReadCloser
	release func()
}

func (b *releaseBody) Close() error {
	err := b.ReadCloser.Close()
	b.release()
	return err
}
