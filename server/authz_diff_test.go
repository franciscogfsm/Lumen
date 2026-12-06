package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Autumn-27/artex/egress"
)

// principalServer answers by Authorization: admin sees the owner body, user1 a
// different 200 body, anyone else 401. Timestamps make each response volatile.
func principalServer(t *testing.T, hits *int64) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			atomic.AddInt64(hits, 1)
		}
		switch r.Header.Get("Authorization") {
		case "Bearer admin":
			fmt.Fprintf(w, `{"id":42,"owner":"admin","ts":"2024-01-02T03:04:05Z"}`)
		case "Bearer user1":
			fmt.Fprintf(w, `{"id":42,"owner":"admin","leak":true,"ts":"2024-02-02T03:04:05Z"}`)
		default:
			w.WriteHeader(401)
			fmt.Fprintf(w, `{"error":"unauthorized"}`)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func cellByKey(cells []authzCell, url, session string) (authzCell, bool) {
	for _, c := range cells {
		if c.url == url && c.session == session {
			return c, true
		}
	}
	return authzCell{}, false
}

func TestRunAuthzMatrix(t *testing.T) {
	srv := principalServer(t, nil)
	sessions := []authzSession{
		{Name: "admin", Headers: map[string]string{"Authorization": "Bearer admin"}},
		{Name: "user1", Headers: map[string]string{"Authorization": "Bearer user1"}},
		{Name: "anon"},
	}
	url := srv.URL + "/orders/42"
	cells := runAuthzMatrix(context.Background(), srv.Client(), "GET", "", []string{url}, sessions)
	if len(cells) != 3 {
		t.Fatalf("want 3 cells, got %d", len(cells))
	}
	for name, want := range map[string]int{"admin": 200, "user1": 200, "anon": 401} {
		c, ok := cellByKey(cells, url, name)
		if !ok || c.status != want {
			t.Fatalf("%s: got %+v ok=%v, want status %d", name, c, ok, want)
		}
	}
	out := renderAuthzMatrix(cells, sessions, false)
	if !strings.Contains(out, "anon:401") {
		t.Fatalf("render missing anon:401:\n%s", out)
	}
	if !strings.Contains(out, "user1:200!=ref") {
		t.Fatalf("render should mark user1 body differs from ref:\n%s", out)
	}
	if strings.Contains(out, "admin:200!=") {
		t.Fatalf("ref session must not be marked against itself:\n%s", out)
	}
}

func TestAuthzMatrixCapsRequests(t *testing.T) {
	var hits int64
	srv := principalServer(t, &hits)
	var urls []string
	for i := 0; i < 20; i++ {
		urls = append(urls, fmt.Sprintf("%s/orders/%d", srv.URL, i))
	}
	var sessions []authzSession
	for i := 0; i < 5; i++ {
		sessions = append(sessions, authzSession{Name: fmt.Sprintf("s%d", i)})
	}
	cells := runAuthzMatrix(context.Background(), srv.Client(), "GET", "", urls, sessions)
	if len(cells) != authzMaxRequests {
		t.Fatalf("want %d cells (capped), got %d", authzMaxRequests, len(cells))
	}
	if got := atomic.LoadInt64(&hits); got != int64(authzMaxRequests) {
		t.Fatalf("want %d requests fired, got %d", authzMaxRequests, got)
	}
}

func TestNormalizeVolatileNoFalsePositive(t *testing.T) {
	a := `{"id":42,"owner":"admin","ts":"2024-01-02T03:04:05Z","token":"abc123deadbeefcafe","uuid":"550e8400-e29b-41d4-a716-446655440000","n":1700000000}`
	b := `{"id":42,"owner":"admin","ts":"2025-12-31T23:59:59Z","token":"f00dfeeddeadbeef99","uuid":"11112222-3333-4444-5555-666677778888","n":1699999999}`
	if normalizeBody(a) != normalizeBody(b) {
		t.Fatalf("volatile fields leaked into the normalized body:\n%q\n%q", normalizeBody(a), normalizeBody(b))
	}
	if sim := bodySimilarity(normalizeBody(a), normalizeBody(b)); sim != 1 {
		t.Fatalf("similarity after normalization = %.2f, want 1", sim)
	}
}

func TestOffProfileIsPassthroughNoCache(t *testing.T) {
	var hits int64
	srv := principalServer(t, &hits)
	// The off governor returns the base transport unchanged: no pacing, no
	// persona, and crucially no GET caching, so an identical request is re-sent.
	tr := egress.New(egress.Profile{}).Transport("authz_diff", http.DefaultTransport)
	client := &http.Client{Transport: tr}
	for i := 0; i < 2; i++ {
		resp, err := client.Get(srv.URL + "/orders/42")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if got := atomic.LoadInt64(&hits); got != 2 {
		t.Fatalf("off profile should pass through without caching: want 2 hits, got %d", got)
	}
}
