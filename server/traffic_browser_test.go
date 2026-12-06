package server

import (
	"slices"
	"strings"
	"testing"
)

func TestNormalizeStartURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"  example.com ":         "https://example.com",
		"http://localhost:3000/": "http://localhost:3000/",
		"https://a.test/x?y=1":   "https://a.test/x?y=1",
	} {
		if got, err := normalizeStartURL(in); err != nil || got != want {
			t.Errorf("normalizeStartURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", "https://"} {
		if got, err := normalizeStartURL(bad); err == nil {
			t.Errorf("normalizeStartURL(%q) = %q, want an error", bad, got)
		}
	}
	// A flag-shaped value becomes an odd https host, never a browser switch.
	if got, _ := normalizeStartURL("--remote-debugging-port=9222"); strings.HasPrefix(got, "-") {
		t.Errorf("flag-shaped input passed through as %q", got)
	}
}

func TestBrowserArgs(t *testing.T) {
	args := browserArgs("http://127.0.0.1:8788", "/data/browser-profile", "https://a.test")
	for _, want := range []string{"--proxy-server=http://127.0.0.1:8788", "--user-data-dir=/data/browser-profile", "--ignore-certificate-errors"} {
		if !slices.Contains(args, want) {
			t.Errorf("args %v missing %q", args, want)
		}
	}
	if args[len(args)-1] != "https://a.test" {
		t.Errorf("start URL must be the last argument, got %v", args)
	}
	if slices.Contains(browserArgs("p", "d", ""), "") {
		t.Error("an empty start URL must not become an argument")
	}
}
