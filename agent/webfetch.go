package agent

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/Autumn-27/artex/egress"
	"github.com/Autumn-27/artex/intercept"
	actool "github.com/Autumn-27/norma/tool"
)

// withWebFetch returns tools plus the WebFetch tool of an agent session. Every
// agent kind builds WebFetch here, one tool per run, so that its configuration
// can depend on the run: every redirect hop goes through the target gate
// (intercept.RedirectCheck), and every connection through the pinned dialer
// (intercept.PinnedDialer), on the client that uses proxy and on the direct
// retry client alike. ctx is the context of the run: when it carries a target
// scope the dialer never connects without one, and when that scope's gate is
// on the direct retry is turned off for the run, since it would leave without
// the proxy. The tool is added after the session's own tools, where agentcore
// adds it, so the tool list keeps its order. caCert is the recording proxy's
// CA, trusted to verify the HTTPS it re-signs. Each call goes through the shared
// egress governor (see governedFetch). tools is not modified.
func withWebFetch(ctx context.Context, tools []actool.CoreTool, proxy, caCert string) []actool.CoreTool {
	scope, scoped := intercept.TargetScopeFromContext(ctx)
	gated := scoped && scope.Enabled != nil && scope.Enabled()
	webFetch := actool.NewWebFetch(actool.WebFetchConfig{Proxy: proxy, CACert: caCert, CheckRedirect: intercept.RedirectCheck("WebFetch"),
		DialContext: intercept.PinnedDialer("WebFetch", scoped), DisableDirectRetry: gated})
	return append(tools[:len(tools):len(tools)], governedFetch{webFetch})
}

// egressGovernor resolves the governor of a WebFetch call, once per call so a
// changed noise profile applies to the next call; a test may pin it.
var egressGovernor = egress.Current

// governedFetch runs each WebFetch call as one send under the egress governor
// (off by default; then the call runs unchanged). Under a noise profile it
// paces the call by the rate, jitter and concurrency of the URL's host, and it
// serves a repeated call for the same URL within fetchCacheTTL from a cache:
// re-reading a page the run just read re-spends its tokens and re-fires its
// request for nothing. The cache is profile-gated (off stays a strict
// passthrough) and short, so a page that changed under the run is re-read on
// the next call. Norma owns the HTTP client, so redirect hops are not paced
// separately and a 429/503 is not retried.
type governedFetch struct {
	actool.CoreTool
}

// fetchCacheTTL bounds how long a WebFetch result is reused; a target page can
// change, so the reuse window is deliberately short.
const (
	fetchCacheTTL = 60 * time.Second
	fetchCacheMax = 32
)

// fetchCache is the reuse window of WebFetch results. The key is the caller's
// task/conversation plus the request URL: two runs of one task share entries
// (within the TTL a re-fetch returns the same bytes, so skipping it saves both
// tokens and a request to the target), while scopes never share, so a page a
// gate allowed for one target can never answer a call another gate would
// refuse.
var fetchCache = newFetchCache()

type fetchEntry struct {
	result actool.Result
	at     time.Time
}

type fetchCacheT struct {
	mu      sync.Mutex
	entries map[string]fetchEntry
}

func newFetchCache() *fetchCacheT { return &fetchCacheT{entries: map[string]fetchEntry{}} }

func (c *fetchCacheT) get(key string) (actool.Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Since(e.at) >= fetchCacheTTL {
		if ok {
			delete(c.entries, key)
		}
		return actool.Result{}, false
	}
	return e.result, true
}

func (c *fetchCacheT) put(key string, r actool.Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= fetchCacheMax { // evict the oldest entry
		oldest, at := "", time.Now().Add(fetchCacheTTL)
		for k, e := range c.entries {
			if e.at.Before(at) {
				oldest, at = k, e.at
			}
		}
		delete(c.entries, oldest)
	}
	c.entries[key] = fetchEntry{result: r, at: time.Now()}
}

// fetchCacheKey scopes the cache key to the caller's task or conversation.
func fetchCacheKey(ctx context.Context, u *url.URL) string {
	s, _ := intercept.TargetScopeFromContext(ctx)
	scope := "conv:0"
	switch {
	case s.TaskID != "":
		scope = "task:" + s.TaskID
	case s.ConversationID != 0:
		scope = "conv:" + strconv.FormatInt(s.ConversationID, 10)
	}
	return scope + "\x00" + u.String()
}

func (f governedFetch) Call(ctx context.Context, input json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	var in struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(input, &in) != nil {
		return f.CoreTool.Call(ctx, input, tc)
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Host == "" {
		return f.CoreTool.Call(ctx, input, tc) // the tool reports the bad URL
	}
	if egressGovernor().Profile().RPS <= 0 { // off: a strict passthrough
		return f.CoreTool.Call(ctx, input, tc)
	}
	key := fetchCacheKey(ctx, u)
	if r, ok := fetchCache.get(key); ok {
		return r, nil
	}
	r, err := egress.Do(egressGovernor(), ctx, u, func() (actool.Result, error) {
		return f.CoreTool.Call(ctx, input, tc)
	})
	if err == nil && !r.IsError {
		fetchCache.put(key, r)
	}
	return r, err
}
