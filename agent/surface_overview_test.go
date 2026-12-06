package agent

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The surface digest reaches the planner through graph_overview: an endpoint
// with recorded parameters becomes a param_hotspot, so a parameter-level pass
// is suggested by the data instead of depending on the model thinking to run
// list_assets with a params query.
func TestGraphOverviewSurfaceDigest(t *testing.T) {
	d := testDB(t)
	t.Cleanup(func() { _ = d.Close() })

	stamp := time.Now().UnixNano()
	host := fmt.Sprintf("surface-app.f9-%d.invalid", stamp)
	endpoint := "https://" + host + "/api/users"

	task, err := d.CreateTask("surface digest", "test "+host, nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	assets := d.Assets()
	t.Cleanup(func() {
		_ = d.DeleteTask(task.ID)
		_, _ = d.Exec(`DELETE FROM assets WHERE domain=$1 OR root_domain=$1`, host)
	})
	if _, err := assets.AddAgentScope(task.ID, "subdomain", host, "test", "agent"); err != nil {
		t.Fatal(err)
	}

	store := d.Exploration(task.ExplorationID)
	intentID, err := store.AddNode("intent", map[string]any{"summary": "probe"}, 0, "open", "planner", nil)
	if err != nil {
		t.Fatal(err)
	}
	worker := NewToolSet(store, "worker")
	worker.SetTaskID(task.ID)
	worker.SetAssetStore(assets, d.Companies())
	worker.SetOwnerNode(intentID)
	out := callInsertAssets(t, worker, map[string]any{"assets": []any{
		map[string]any{"type": "endpoint", "url": endpoint, "method": "POST",
			"params": []any{map[string]any{"location": "body", "name": "user"}, map[string]any{"location": "body", "name": "role"}}},
		map[string]any{"type": "service", "url": "https://" + host + ":8443/", "technologies": []any{"shiro"}},
	}})
	if errs, _ := out["errors"].([]any); len(errs) > 0 {
		t.Fatalf("insert_assets errors: %v", errs)
	}

	planner := NewToolSet(store, "planner")
	planner.SetTaskID(task.ID)
	planner.SetAssetStore(assets, d.Companies())
	surface, ok := planner.graphOverviewData()["surface"].(map[string]any)
	if !ok {
		t.Fatal("surface block missing from graph overview")
	}
	hotspots, _ := surface["param_hotspots"].([]any)
	if len(hotspots) != 1 {
		t.Fatalf("param_hotspots: %+v", surface["param_hotspots"])
	}
	hotspot := hotspots[0].(map[string]any)
	if hotspot["label"] != endpoint {
		t.Fatalf("hotspot label: %+v", hotspot)
	}
	if names, _ := hotspot["param_names"].([]any); len(names) != 2 {
		t.Fatalf("param_names: %+v", hotspot["param_names"])
	}
	tech, _ := surface["technologies"].([]any)
	if len(tech) == 0 {
		t.Fatalf("technologies missing: %+v", surface)
	}
	joined := ""
	for _, e := range tech {
		joined += fmt.Sprint(e)
	}
	if !strings.Contains(joined, "shiro") {
		t.Fatalf("technologies: %+v", tech)
	}
}
