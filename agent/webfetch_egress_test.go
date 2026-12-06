package agent

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/Autumn-27/artex/egress"
	"github.com/Autumn-27/artex/intercept"
	actool "github.com/Autumn-27/norma/tool"
)

// pinNoiseOff runs t with the off noise profile, whatever LUMEN_NOISE_PROFILE says.
func pinNoiseOff(t *testing.T) {
	old := egressGovernor
	egressGovernor = func() *egress.Governor { return egress.New(egress.Profile{Name: "off"}) }
	t.Cleanup(func() { egressGovernor = old })
}

// Under a profile, a repeated WebFetch call for the same URL in one task is
// served from the cache within fetchCacheTTL: one fetch, one gate check. A
// different task re-fetches — scopes never share — and with the profile off
// nothing is cached (the strict passthrough).
func TestWebFetchProfileCachesWithinTask(t *testing.T) {
	pair := newRedirectPair(t)
	var checks atomic.Int64
	inner := actool.NewWebFetch(actool.WebFetchConfig{CheckRedirect: func(*http.Request, []*http.Request) error {
		checks.Add(1)
		return nil
	}})
	balanced := egress.New(egress.Profiles["balanced"])
	old := egressGovernor
	egressGovernor = func() *egress.Governor { return balanced }
	t.Cleanup(func() { egressGovernor = old })
	fresh := newFetchCache()
	oldCache := fetchCache
	fetchCache = fresh
	t.Cleanup(func() { fetchCache = oldCache })
	tool := governedFetch{inner}
	ctxA := intercept.WithTargetScope(t.Context(), intercept.TargetScope{TaskID: "7"})
	ctxB := intercept.WithTargetScope(t.Context(), intercept.TargetScope{TaskID: "8"})
	for range 2 {
		res, err := tool.Call(ctxA, json.RawMessage(fetchInputJSON(pair.start)), &actool.ToolContext{})
		if err != nil || res.IsError {
			t.Fatalf("WebFetch: err=%v result=%q", err, res.Flatten())
		}
	}
	if checks.Load() != 1 || pair.startHits.Load() != 1 || pair.finalHits.Load() != 1 {
		t.Fatalf("redirect checks %d, start hits %d, final hits %d; want 1 each (cache hit)",
			checks.Load(), pair.startHits.Load(), pair.finalHits.Load())
	}
	if _, err := tool.Call(ctxB, json.RawMessage(fetchInputJSON(pair.start)), &actool.ToolContext{}); err != nil {
		t.Fatalf("other-task call: %v", err)
	}
	if pair.startHits.Load() != 2 {
		t.Fatalf("start hits %d after the other task's call; want 2 (no cross-scope reuse)", pair.startHits.Load())
	}
}

// With the profile off the WebFetch passthrough runs every call: two calls on
// the same URL are two fetches.
func TestWebFetchOffDoesNotCache(t *testing.T) {
	pinNoiseOff(t)
	pair := newRedirectPair(t)
	inner := actool.NewWebFetch(actool.WebFetchConfig{})
	tool := governedFetch{inner}
	fresh := newFetchCache()
	oldCache := fetchCache
	fetchCache = fresh
	t.Cleanup(func() { fetchCache = oldCache })
	ctx := intercept.WithTargetScope(t.Context(), intercept.TargetScope{TaskID: "7"})
	for range 2 {
		if _, err := tool.Call(ctx, json.RawMessage(fetchInputJSON(pair.start)), &actool.ToolContext{}); err != nil {
			t.Fatalf("WebFetch: %v", err)
		}
	}
	if pair.startHits.Load() != 2 {
		t.Fatalf("start hits %d; want 2 (off profile must not cache)", pair.startHits.Load())
	}
}
