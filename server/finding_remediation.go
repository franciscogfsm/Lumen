package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Autumn-27/artex/db"
)

func (s *Server) getFindingRemediation(w http.ResponseWriter, r *http.Request) {
	id, ok := s.findingTrafficAccess(w, r, false)
	if !ok {
		return
	}
	out, err := s.m.pg.GetFindingRemediation(r.Context(), id)
	if err != nil {
		writeRemediationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) appendFindingRemediation(w http.ResponseWriter, r *http.Request) {
	id, ok := s.findingTrafficAccess(w, r, true)
	if !ok {
		return
	}
	var update db.RemediationUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&update); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid remediation update")
		return
	}
	out, err := s.m.pg.AppendFindingRemediation(r.Context(), id, update)
	if err != nil {
		writeRemediationError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func writeRemediationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrRemediationInput):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, db.ErrRemediationConflict), errors.Is(err, db.ErrRemediationReview):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, db.ErrEvidenceConflict), errors.Is(err, db.ErrTaskArchiveState), errors.Is(err, db.ErrFindingNotFound):
		evidenceError(w, err)
	default:
		writeErr(w, http.StatusInternalServerError, "could not read or save remediation history")
	}
}
