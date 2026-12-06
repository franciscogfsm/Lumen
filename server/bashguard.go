package server

import (
	"context"
	"encoding/json"
	"path"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/egress"
	"github.com/Autumn-27/artex/intercept"
	actool "github.com/Autumn-27/norma/tool"
)

// httpFetchCmds are the command-line HTTP clients a target probe would reach for.
// curl and httpie (http/https/xh) write the response to stdout by default, which
// is the probe pattern the governed http tool should carry instead. wget is left
// out: it writes a file by default, so it is a downloader far more often than a
// probe, and steering it would mostly block legitimate downloads.
var httpFetchCmds = map[string]bool{"curl": true, "http": true, "https": true, "httpie": true, "xh": true}

// curlValueFlags are curl's short flags that take a value: in a cluster the
// rest of the word (or the next word) is that value, not more flags.
const curlValueFlags = "AbcCdDeEFHKmoPQrTuUwxXyYz"

// httpieValueFlags are the httpie/xh short flags that take a value.
const httpieValueFlags = "aAops"

// writesFile reports whether a fetch's argv writes the response to a file
// rather than stdout, i.e. a download, not a probe. "-o -" is stdout.
func writesFile(curl bool, args []string) bool {
	valueFlags := httpieValueFlags
	if curl {
		valueFlags = curlValueFlags
	}
	for i := 0; i < len(args); i++ {
		a, next := args[i], ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		switch {
		case a == "--":
			return false
		case strings.HasPrefix(a, "--"):
			name, val, hasVal := strings.Cut(a[2:], "=")
			switch {
			case name == "output":
				if !hasVal {
					val = next
				}
				if val != "-" {
					return true
				}
			case curl && (name == "remote-name" || name == "remote-name-all"):
				return true
			case !curl && name == "download":
				return true
			}
		case len(a) > 1 && a[0] == '-':
			for j := 1; j < len(a); j++ {
				c := a[j]
				if curl && c == 'O' || !curl && c == 'd' {
					return true
				}
				if strings.IndexByte(valueFlags, c) < 0 {
					continue
				}
				val := a[j+1:]
				if val == "" {
					val, i = next, i+1 // the value is the next word: skip it
				}
				if c == 'o' && val != "-" {
					return true
				}
				break
			}
		}
	}
	return false
}

// steeredBash wraps the Bash tool and, before running a command, soft-blocks a
// simple HTTP fetch of an in-scope target host with a notice pointing at the
// governed http tool. Everything else runs unchanged.
type steeredBash struct {
	actool.CoreTool
	steer func(context.Context, json.RawMessage) (string, bool)
}

func (b *steeredBash) Call(ctx context.Context, input json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	if msg, block := b.steer(ctx, input); block {
		return actool.Errorf(msg), nil
	}
	return b.CoreTool.Call(ctx, input, tc)
}

// curlTargetSteer returns a steer message and true when a Bash call is a simple
// HTTP fetch of a URL whose host is in the current task's target scope. Such a
// probe must go through the governed http tool (persona, pacing, TLS, gate);
// curl/httpie bypass all of it. Pivots and non-target hosts,
// downloads, and piped or chained commands pass through untouched.
func (s *Server) curlTargetSteer(ctx context.Context, input json.RawMessage) (string, bool) {
	// With no noise profile and no TLS impersonation the http tool is a plain Go
	// client: no better than curl, so there is nothing to steer toward.
	if egress.CurrentProfile().RPS <= 0 && !egress.Impersonating() {
		return "", false
	}
	return curlSteerDecision(input, s.taskGoalHosts(ctx))
}

func curlSteerDecision(input json.RawMessage, scope map[string]bool) (string, bool) {
	if len(scope) == 0 {
		return "", false
	}
	var in struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(input, &in) != nil || strings.TrimSpace(in.Command) == "" {
		return "", false
	}
	words, err := intercept.ParseSimpleCommand(in.Command)
	if err != nil || len(words) == 0 || !words[0].Literal {
		return "", false // piped, chained, redirected or non-literal: a pivot or chain, not a target probe
	}
	cmd := path.Base(words[0].Value)
	if !httpFetchCmds[cmd] {
		return "", false
	}
	args := make([]string, len(words)-1)
	for i, w := range words[1:] {
		args[i] = w.Value
	}
	if writesFile(cmd == "curl", args) {
		return "", false // a download, not a probe
	}
	for _, t := range intercept.ExtractTargets("Bash", input) {
		if hostInScope(t.Host, scope) {
			return curlSteerMessage(cmd, t.Host), true
		}
	}
	return "", false
}

// taskGoalHosts is the set of target hosts the run's task declares in its goal,
// the canonical cheap scope source the gate derives targets from (ask_operator.go).
func (s *Server) taskGoalHosts(ctx context.Context) map[string]bool {
	id := agent.RunInfoFrom(ctx).TaskID
	if id <= 0 || s.m == nil {
		return nil
	}
	t, ok := s.m.Task(strconv.FormatInt(id, 10))
	if !ok {
		return nil
	}
	hosts := map[string]bool{}
	for _, g := range goalTargets(t.Goal) {
		if g.Host != "" {
			hosts[g.Host] = true
		}
	}
	return hosts
}

func hostInScope(host string, scope map[string]bool) bool {
	host = strings.ToLower(strings.Trim(strings.TrimSpace(host), "."))
	if host == "" {
		return false
	}
	if scope[host] {
		return true
	}
	for s := range scope {
		if strings.HasSuffix(host, "."+s) {
			return true
		}
	}
	return false
}

func curlSteerMessage(cmd, host string) string {
	return "Blocked: " + host + " is in this task's target scope, so probe it with the governed http tool, not " + cmd + ". " +
		"The http tool sends the task's persona browser headers and TLS fingerprint, paces the request, and passes the target gate; " + cmd + " sends its own fingerprint and bypasses all of it, so it measures " + cmd + ", not the target. " +
		"Re-issue the request with the http tool. " + cmd + " stays available for pivots, non-target hosts, downloads, and piped or chained commands."
}
