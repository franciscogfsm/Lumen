package db

import (
	"strings"
	"testing"
)

// TestTaskSessionScopeIsolation verifies one task's sessions never reach another:
// a session created under task A is listed and counted only for A, and a delete
// addressed with task B's id does not remove it. Skips without a live Postgres.
func TestTaskSessionScopeIsolation(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })

	taskA, err := d.CreateTask("sessions A", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(taskA.ID) })
	taskB, err := d.CreateTask("sessions B", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(taskB.ID) })

	sess, err := d.UpsertTaskSession(taskA.ID, "admin", map[string]string{"Authorization": "Bearer a"})
	if err != nil {
		t.Fatal(err)
	}

	// Stored encrypted, like task credential passwords; read back in clear.
	var stored string
	if err := d.QueryRow(`SELECT headers::text FROM task_sessions WHERE id=$1`, sess.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "Bearer a") || !isSealed(colSessHeaders, stored) {
		t.Fatalf("headers stored in clear: %s", stored)
	}
	if _, err := d.UpsertTaskSession(taskA.ID, "Anon", nil); err == nil {
		t.Fatal(`"anon" must be reserved for the no-credentials principal`)
	}

	// A's session is visible to A only.
	if list, err := d.ListTaskSessions(taskA.ID); err != nil || len(list) != 1 || list[0].Headers["Authorization"] != "Bearer a" {
		t.Fatalf("task A list = %+v err=%v", list, err)
	}
	if list, err := d.ListTaskSessions(taskB.ID); err != nil || len(list) != 0 {
		t.Fatalf("task B must not see A's sessions: %+v err=%v", list, err)
	}
	if n, err := d.CountTaskSessions(taskA.ID); err != nil || n != 1 {
		t.Fatalf("count A = %d err=%v, want 1", n, err)
	}
	if n, err := d.CountTaskSessions(taskB.ID); err != nil || n != 0 {
		t.Fatalf("count B = %d err=%v, want 0", n, err)
	}

	// Deleting with the wrong task id is a no-op (scope isolation on writes).
	if err := d.DeleteTaskSession(taskB.ID, sess.ID); err == nil {
		t.Fatal("delete across tasks must fail")
	}
	if n, _ := d.CountTaskSessions(taskA.ID); n != 1 {
		t.Fatalf("A's session was removed by a cross-task delete")
	}
	// Deleting with the right task id works.
	if err := d.DeleteTaskSession(taskA.ID, sess.ID); err != nil {
		t.Fatalf("same-task delete: %v", err)
	}
	if n, _ := d.CountTaskSessions(taskA.ID); n != 0 {
		t.Fatalf("session not deleted")
	}
}
