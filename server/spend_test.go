package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchOpenRouterKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/key" || r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"data":{"usage":12.5,"usage_daily":0.42,"usage_monthly":3.1,"limit":null}}`))
	}))
	defer srv.Close()

	got, err := fetchOpenRouterKey(srv.Client(), srv.URL+"/api/v1/", "sk-test")
	if err != nil {
		t.Fatal(err)
	}
	if got.Usage != 12.5 || got.Daily != 0.42 || got.Monthly != 3.1 {
		t.Fatalf("got %+v", got)
	}
	if _, err := fetchOpenRouterKey(srv.Client(), srv.URL+"/api/v1", "bad"); err == nil {
		t.Fatal("want error on 401")
	}
	for base, want := range map[string]bool{"https://openrouter.ai/api/v1": true, "https://api.anthropic.com": false, "https://openrouter.ai.evil.com/v1": false} {
		if isOpenRouter(base) != want {
			t.Fatalf("isOpenRouter(%q) != %v", base, want)
		}
	}
}
