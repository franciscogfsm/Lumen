package db

import (
	"fmt"
	"testing"
)

// The surface digest aggregates the recorded attack surface of a task: the
// parameter-rich endpoints, the technologies, the ports and the auth markers,
// over the same scope+anchor denominator the coverage view uses.
func TestTaskSurfaceWithSourcesDigest(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	current, err := d.CreateTaskWithOptions("surface digest", "digest goal", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	assets := d.Assets()
	host := fmt.Sprintf("surface-%d.invalid", current.ID)
	svcID, err := assets.UpsertHTTPService(UpsertHTTPServiceReq{
		URL:          "https://" + host + ":8443/app",
		Technologies: []string{"nginx", "shiro"},
		Auth:         []map[string]any{{"type": "basic", "realm": "admin"}},
		TaskID:       current.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	epID, err := assets.UpsertEndpoint(UpsertEndpointReq{
		URL:    "https://" + host + "/api/users",
		Method: "POST",
		Params: []map[string]any{
			{"location": "body", "name": "user"},
			{"location": "body", "name": "role"},
			{"location": "query", "name": "id"},
		},
		TaskID: current.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	ipID, err := assets.UpsertIP(UpsertIPReq{
		IP:        "10.10.0.53",
		OpenPorts: []PortService{{Port: 8080, Service: "http"}, {Port: 22, Service: "ssh"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupErr(t, "current task", d.DeleteTask(current.ID))
		_, err := assets.DeleteByIDs([]int64{svcID, epID, ipID})
		cleanupErr(t, "assets", err)
	})
	if _, err := assets.AddAgentScope(current.ID, "root_domain", host, "test", "agent"); err != nil {
		t.Fatal(err)
	}
	if _, err := assets.AddAgentScope(current.ID, "ip", "10.10.0.53", "test", "agent"); err != nil {
		t.Fatal(err)
	}

	surf, err := assets.TaskSurfaceWithSources(current.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(surf.ParamHotspots) != 1 {
		t.Fatalf("param hotspots: %+v", surf.ParamHotspots)
	}
	h := surf.ParamHotspots[0]
	if h.ID != epID || h.Params != 3 {
		t.Fatalf("hotspot: %+v", h)
	}
	if len(h.ParamNames) != 3 {
		t.Fatalf("param names: %+v", h.ParamNames)
	}
	names := map[string]bool{}
	for _, n := range h.ParamNames {
		names[n] = true
	}
	for _, want := range []string{"user", "role", "id"} {
		if !names[want] {
			t.Fatalf("param name %q missing: %+v", want, h.ParamNames)
		}
	}
	if surf.AuthAssets != 1 {
		t.Fatalf("auth assets: %d", surf.AuthAssets)
	}
	tech := map[string]int{}
	for _, c := range surf.Technologies {
		tech[c.Name] = c.Count
	}
	if tech["shiro"] != 1 || tech["nginx"] != 1 {
		t.Fatalf("technologies: %+v", surf.Technologies)
	}
	ports := map[string]int{}
	for _, c := range surf.Ports {
		ports[c.Name] = c.Count
	}
	if ports["8080"] != 1 || ports["22"] != 1 {
		t.Fatalf("ports: %+v", surf.Ports)
	}

	// An out-of-scope asset never leaks into the digest.
	otherID, err := assets.UpsertEndpoint(UpsertEndpointReq{
		URL:    "https://outside-surface.invalid/params",
		Method: "GET",
		Params: []map[string]any{{"name": "q"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := assets.DeleteByIDs([]int64{otherID})
		cleanupErr(t, "assets", err)
	})
	surf, err = assets.TaskSurfaceWithSources(current.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(surf.ParamHotspots) != 1 || surf.ParamHotspots[0].ID != epID {
		t.Fatalf("out-of-scope asset leaked into the digest: %+v", surf.ParamHotspots)
	}
}
