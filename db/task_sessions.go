package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// TaskSession is one named credential set (cookie/bearer/etc headers) scoped to
// a single task. The authz_diff tool replays a request as each session; the
// task_id scoping guarantees one task's credentials never reach another.
type TaskSession struct {
	ID        int64             `json:"id"`
	TaskID    int64             `json:"task_id"`
	Name      string            `json:"name"`
	Headers   map[string]string `json:"headers"`
	CreatedAt time.Time         `json:"created_at"`
}

// scanTaskSession reads one row (id, task_id, name, headers, created_at).
func scanTaskSession(sc interface{ Scan(...any) error }) (TaskSession, error) {
	var s TaskSession
	var raw []byte
	if err := sc.Scan(&s.ID, &s.TaskID, &s.Name, &raw, &s.CreatedAt); err != nil {
		return TaskSession{}, err
	}
	s.Headers = map[string]string{}
	if len(raw) > 0 {
		plain, err := openSecret(colSessHeaders, string(raw))
		if err != nil {
			return TaskSession{}, fmt.Errorf("task_session %d headers: %w", s.ID, err)
		}
		if err := json.Unmarshal([]byte(plain), &s.Headers); err != nil {
			return TaskSession{}, fmt.Errorf("task_session %d headers: %w", s.ID, err)
		}
	}
	return s, nil
}

// ListTaskSessions returns the task's sessions, oldest first.
func (d *DB) ListTaskSessions(taskID int64) ([]TaskSession, error) {
	rows, err := d.Query(`SELECT id, task_id, name, headers, created_at
FROM task_sessions WHERE task_id=$1 ORDER BY id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TaskSession{}
	for rows.Next() {
		s, err := scanTaskSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CountTaskSessions returns how many sessions the task has. The authz_diff tool
// is advertised only above a threshold, so this stays a single cheap count.
func (d *DB) CountTaskSessions(taskID int64) (int, error) {
	var n int
	err := d.QueryRow(`SELECT count(*) FROM task_sessions WHERE task_id=$1`, taskID).Scan(&n)
	return n, err
}

// sealSessionHeaders marshals the header set (nil as {}) and encrypts it: these
// are live Cookie / Authorization values, stored like task credential passwords.
func sealSessionHeaders(headers map[string]string) (string, error) {
	if headers == nil {
		headers = map[string]string{}
	}
	raw, err := json.Marshal(headers)
	if err != nil {
		return "", err
	}
	return sealSecret(colSessHeaders, string(raw))
}

// AnonSessionName is the principal authz_diff adds with no credentials, so a
// stored session may not take it.
const AnonSessionName = "anon"

// UpsertTaskSession creates or replaces a session by (task_id, name). The whole
// header set is replaced, matching how the operator edits one session's headers.
func (d *DB) UpsertTaskSession(taskID int64, name string, headers map[string]string) (TaskSession, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return TaskSession{}, errors.New("session name is required")
	}
	if strings.EqualFold(name, AnonSessionName) {
		return TaskSession{}, errors.New(`"anon" is reserved for the no-credentials principal`)
	}
	raw, err := sealSessionHeaders(headers)
	if err != nil {
		return TaskSession{}, err
	}
	row := d.QueryRow(`INSERT INTO task_sessions(task_id, name, headers)
VALUES ($1, $2, $3)
ON CONFLICT (task_id, name) DO UPDATE SET headers=EXCLUDED.headers
RETURNING id, task_id, name, headers, created_at`, taskID, name, raw)
	return scanTaskSession(row)
}

// DeleteTaskSession removes one session. taskID is part of the filter so a
// session id from another task is never touched (scope isolation).
func (d *DB) DeleteTaskSession(taskID, id int64) error {
	res, err := d.Exec(`DELETE FROM task_sessions WHERE id=$1 AND task_id=$2`, id, taskID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
