package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrRemediationConflict = errors.New("the remediation history changed; reload before saving")
	ErrRemediationInput    = errors.New("invalid remediation stage, owner, or note")
	ErrRemediationReview   = errors.New("record readiness for review against the current evidence before closing")
)

type RemediationEvidence struct {
	ID          string `json:"id"`
	SnapshotID  string `json:"snapshot_id"`
	Role        string `json:"role"`
	Position    int    `json:"position"`
	NoteVersion string `json:"note_version"`
}

type RemediationEntry struct {
	Stage    string                `json:"stage"`
	Owner    string                `json:"owner"`
	Note     string                `json:"note"`
	Version  int64                 `json:"version"`
	SavedAt  time.Time             `json:"saved_at"`
	Evidence []RemediationEvidence `json:"evidence"`
}

type FindingRemediation struct {
	Version  int64                 `json:"version"`
	Evidence []RemediationEvidence `json:"evidence"`
	History  []RemediationEntry    `json:"history"`
}

type RemediationUpdate struct {
	Stage    string `json:"stage"`
	Owner    string `json:"owner"`
	Note     string `json:"note"`
	Version  *int64 `json:"version"`
	Revision *int   `json:"revision"`
}

func findingRemediation(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (*FindingRemediation, error) {
	var result FindingRemediation
	var history, evidence []byte
	err := q.QueryRowContext(ctx, `
SELECT f.evidence_version, COALESCE(f.remediation_history, '[]'::jsonb),
       COALESCE((SELECT jsonb_agg(jsonb_build_object(
           'id', b.id::text, 'snapshot_id', b.snapshot_id, 'role', b.role,
           'position', b.position, 'note_version', md5(b.note))
           ORDER BY b.position, b.id)
         FROM finding_traffic_bindings b WHERE b.finding_id = f.id), '[]'::jsonb)
FROM findings f WHERE f.id = $1`, id).Scan(&result.Version, &history, &evidence)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrFindingNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(history, &result.History); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(evidence, &result.Evidence); err != nil {
		return nil, err
	}
	return &result, nil
}

func (d *DB) GetFindingRemediation(ctx context.Context, id int64) (*FindingRemediation, error) {
	return findingRemediation(ctx, d, id)
}

func (d *DB) AppendFindingRemediation(ctx context.Context, id int64, update RemediationUpdate) (*FindingRemediation, error) {
	update.Owner = strings.TrimSpace(update.Owner)
	update.Note = strings.TrimSpace(update.Note)
	switch update.Stage {
	case "open", "in_progress", "ready_for_review", "closed":
	default:
		return nil, ErrRemediationInput
	}
	if update.Version == nil || update.Revision == nil || *update.Revision < 0 ||
		update.Owner == "" || utf8.RuneCountInString(update.Owner) > 160 ||
		update.Note == "" || utf8.RuneCountInString(update.Note) > 4000 {
		return nil, ErrRemediationInput
	}
	var result *FindingRemediation
	err := d.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		if err := LockFindingEvidenceTx(tx, id, update.Version); err != nil {
			return err
		}
		current, err := findingRemediation(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(current.History) != *update.Revision {
			return ErrRemediationConflict
		}
		if update.Stage == "closed" {
			n := len(current.History)
			if n == 0 || current.History[n-1].Stage != "ready_for_review" ||
				current.History[n-1].Version != current.Version {
				return ErrRemediationReview
			}
		}
		entry := RemediationEntry{
			Stage: update.Stage, Owner: update.Owner, Note: update.Note,
			Version: current.Version, SavedAt: time.Now().UTC(), Evidence: current.Evidence,
		}
		raw, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE findings
SET remediation_history = COALESCE(remediation_history, '[]'::jsonb) || jsonb_build_array($2::jsonb)
WHERE id = $1`, id, string(raw))
		if err != nil {
			return err
		}
		current.History = append(current.History, entry)
		result = current
		return nil
	})
	return result, err
}
