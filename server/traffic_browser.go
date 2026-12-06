package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// openTrafficBrowser launches a Chromium-family browser on the Lumen host, on
// its own profile and routed through the recording proxy, so every request the
// operator makes shows up in the traffic list as it happens. A host with no
// browser or no display (Docker, a headless server) answers 501, and the UI
// then hands the operator the same launch command to run on their own machine.
func (s *Server) openTrafficBrowser(w http.ResponseWriter, r *http.Request) {
	tr := s.m.Traffic()
	if tr == nil {
		writeErr(w, 404, "the recording proxy is not running")
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, 400, err.Error())
		return
	}
	start, err := normalizeStartURL(req.URL)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	bin := findBrowser()
	if bin == "" {
		writeErr(w, 501, "no browser can be opened on the Lumen host")
		return
	}
	cmd := exec.Command(bin, browserArgs(tr.ProxyAddr(), filepath.Join(s.m.dir, "browser-profile"), start)...)
	if err := cmd.Start(); err != nil {
		writeErr(w, 500, fmt.Sprintf("launch %s: %v", filepath.Base(bin), err))
		return
	}
	go func() { _ = cmd.Wait() }() // reap it; the browser outlives this request
	writeJSON(w, 200, map[string]any{"browser": filepath.Base(bin), "url": start})
}

// normalizeStartURL accepts "example.com" as well as a full http(s) URL. Only
// http(s) gets through, so the value can never be read as a browser flag.
func normalizeStartURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("start URL must be an http(s) address, got %q", raw)
	}
	return u.String(), nil
}

// browserArgs keeps the operator's everyday profile untouched: the session
// lives in its own user-data-dir. Certificate errors are ignored because the
// MITM proxy signs every site; that profile only ever talks through it.
func browserArgs(proxy, profile, start string) []string {
	args := []string{
		"--proxy-server=" + proxy,
		"--proxy-bypass-list=<-loopback>", // record localhost targets too
		"--user-data-dir=" + profile,
		"--ignore-certificate-errors",
		"--no-first-run",
		"--no-default-browser-check",
	}
	if start != "" {
		args = append(args, start)
	}
	return args
}

// findBrowser returns the first installed Chromium-family browser (they all
// take the flags above), or "" when none is installed or there is no display.
func findBrowser() string {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return ""
	}
	for _, c := range browserCandidates() {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

func browserCandidates() []string {
	switch runtime.GOOS {
	case "windows":
		var out []string
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			if root == "" {
				continue
			}
			out = append(out,
				filepath.Join(root, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(root, `Microsoft\Edge\Application\msedge.exe`),
				filepath.Join(root, `BraveSoftware\Brave-Browser\Application\brave.exe`),
				filepath.Join(root, `Chromium\Application\chrome.exe`),
			)
		}
		return out
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	}
	return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}
}
