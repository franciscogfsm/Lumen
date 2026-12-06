package server

import (
	"encoding/json"
	"testing"
)

func bashInput(cmd string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"command": cmd})
	return b
}

func TestCurlSteerDecision(t *testing.T) {
	scope := map[string]bool{"target.example.com": true, "10.0.0.5": true}
	cases := []struct {
		name  string
		cmd   string
		block bool
	}{
		{"probe in-scope host", "curl https://target.example.com/api/users", true},
		{"probe in-scope subdomain", "curl -s https://api.target.example.com/v1", true},
		{"probe in-scope ip", "curl http://10.0.0.5:8080/", true},
		{"httpie probe in-scope", "http https://target.example.com/login", true},
		{"out-of-scope download", "curl https://github.com/tool/raw/main/x.sh", false},
		{"in-scope download to file", "curl -o loot.bin https://target.example.com/backup", false},
		{"piped to jq is a pivot chain", "curl https://target.example.com/api | jq .", false},
		{"redirected output", "curl https://target.example.com/api > out.json", false},
		{"chained command", "curl https://target.example.com/a && echo done", false},
		{"loopback pivot", "curl http://127.0.0.1:8000/", false},
		{"non-fetch command", "echo https://target.example.com", false},
		{"clustered output flag is a download", "curl -sSo loot.bin https://target.example.com/backup", false},
		{"remote-name download", "curl -O https://target.example.com/backup.zip", false},
		{"output to stdout is a probe", "curl -o - https://target.example.com/api", true},
		{"-XPOST is not -O", "curl -XPOST https://target.example.com/api", true},
		{"header value is not a flag", "curl -H 'X-o: 1' https://target.example.com/api", true},
		{"httpie download", "http --download https://target.example.com/file", false},
		{"httpie -d is download", "http -d https://target.example.com/file", false},
		{"curl -d is data, still a probe", "curl -d a=1 https://target.example.com/api", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, block := curlSteerDecision(bashInput(c.cmd), scope)
			if block != c.block {
				t.Fatalf("cmd %q: block=%v, want %v", c.cmd, block, c.block)
			}
		})
	}
}

func TestCurlSteerDecisionNoScope(t *testing.T) {
	// With no target scope (non-task run or empty goal) nothing is steered.
	if _, block := curlSteerDecision(bashInput("curl https://target.example.com/"), nil); block {
		t.Fatal("empty scope must never block")
	}
}

func TestHostInScope(t *testing.T) {
	scope := map[string]bool{"example.com": true}
	if !hostInScope("EXAMPLE.COM.", scope) {
		t.Fatal("case/trailing-dot host should match")
	}
	if !hostInScope("app.example.com", scope) {
		t.Fatal("subdomain should match")
	}
	if hostInScope("notexample.com", scope) {
		t.Fatal("suffix without dot boundary must not match")
	}
}
