package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Real billed spend, fetched from the provider (not estimated from token counts).
// Only OpenRouter exposes per-key spend to a normal API key (GET /api/v1/key);
// Anthropic/OpenAI need an org admin key, so their profiles are skipped.

type spendTotals struct {
	Usage   float64 `json:"usage"`
	Daily   float64 `json:"usage_daily"`
	Monthly float64 `json:"usage_monthly"`
}

type spendState struct {
	mu       sync.Mutex
	at       time.Time
	cached   map[string]any
	baseline map[string]float64 // per key: total usage at the first fetch since start
}

var spend = spendState{baseline: map[string]float64{}}

func isOpenRouter(base string) bool {
	u, err := url.Parse(base)
	return err == nil && (u.Hostname() == "openrouter.ai" || strings.HasSuffix(u.Hostname(), ".openrouter.ai"))
}

// fetchOpenRouterKey reads GET <base>/key with the profile's key.
func fetchOpenRouterKey(client *http.Client, base, key string) (spendTotals, error) {
	var out struct {
		Data spendTotals `json:"data"`
	}
	req, err := http.NewRequest("GET", strings.TrimRight(base, "/")+"/key", nil)
	if err != nil {
		return out.Data, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return out.Data, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return out.Data, fmt.Errorf("openrouter /key: HTTP %d", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&out)
	return out.Data, err
}

// llmSpend returns today / this month / since-start spend in USD summed over
// distinct OpenRouter keys. {"supported": false} when no profile can report it.
func (s *Server) llmSpend(w http.ResponseWriter, r *http.Request) {
	spend.mu.Lock()
	defer spend.mu.Unlock()
	if spend.cached != nil && time.Since(spend.at) < 30*time.Second {
		writeJSON(w, 200, spend.cached)
		return
	}
	pg := s.m.PG()
	if pg == nil {
		writeJSON(w, 200, map[string]any{"supported": false})
		return
	}
	profiles, err := pg.ListProfiles()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	var today, month, session float64
	seen := map[string]bool{}
	for _, lp := range profiles {
		if !isOpenRouter(lp.BaseURL) {
			continue
		}
		p, err := pg.ProfileByID(lp.ID)
		if err != nil || p == nil || p.APIKey == "" || seen[p.APIKey] {
			continue
		}
		seen[p.APIKey] = true
		client := &http.Client{Timeout: 10 * time.Second}
		if p.Proxy != "" {
			if pu, err := url.Parse(p.Proxy); err == nil {
				client.Transport = &http.Transport{Proxy: http.ProxyURL(pu)}
			}
		}
		t, err := fetchOpenRouterKey(client, p.BaseURL, p.APIKey)
		if err != nil {
			writeErr(w, 502, err.Error())
			return
		}
		if _, ok := spend.baseline[p.APIKey]; !ok {
			spend.baseline[p.APIKey] = t.Usage
		}
		today += t.Daily
		month += t.Monthly
		session += t.Usage - spend.baseline[p.APIKey]
	}
	out := map[string]any{"supported": len(seen) > 0, "currency": "USD", "today": today, "month": month, "session": session}
	spend.cached, spend.at = out, time.Now()
	writeJSON(w, 200, out)
}
