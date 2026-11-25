package db

import (
	"errors"
	"testing"
)

func TestRemediationClosureRequiresCurrentEvidenceAndReview(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	id, err := d.AddFinding(0, 0, "Configuration", "Review fixture", "low", "", "", "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteFinding(id)
	ctx := t.Context()

	data, err := d.GetFindingRemediation(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if data.History == nil || data.Evidence == nil || len(data.History) != 0 {
		t.Fatalf("new findings need an empty history and evidence list: %+v", data)
	}
	save := func(stage string, version int64, revision int) (*FindingRemediation, error) {
		return d.AppendFindingRemediation(ctx, id, RemediationUpdate{
			Stage: stage, Owner: "Platform", Note: "Recorded from stored evidence",
			Version: &version, Revision: &revision,
		})
	}
	if _, err := save("closed", data.Version, 0); !errors.Is(err, ErrRemediationReview) {
		t.Fatalf("closure without readiness: %v", err)
	}
	ready, err := save("ready_for_review", data.Version, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := save("in_progress", ready.Version, 0); !errors.Is(err, ErrRemediationConflict) {
		t.Fatalf("stale history revision: %v", err)
	}
	if _, err := d.Exec(`UPDATE findings SET evidence_version = evidence_version + 1 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	newVersion := ready.Version + 1
	if _, err := save("closed", ready.Version, 1); !errors.Is(err, ErrEvidenceConflict) {
		t.Fatalf("stale evidence revision: %v", err)
	}
	if _, err := save("closed", newVersion, 1); !errors.Is(err, ErrRemediationReview) {
		t.Fatalf("readiness against older evidence: %v", err)
	}
	if _, err := save("ready_for_review", newVersion, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := save("closed", newVersion, 2); err != nil {
		t.Fatal(err)
	}
	reloaded, err := d.GetFindingRemediation(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.History) != 3 || reloaded.History[0].Version != ready.Version ||
		reloaded.History[2].Stage != "closed" || reloaded.History[2].Version != newVersion {
		t.Fatalf("unexpected persisted history: %+v", reloaded.History)
	}
}
