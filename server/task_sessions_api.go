package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/notify"
)

// taskSessionDTO masks every header value, as the credentials API masks
// passwords: the UI needs only the header names, and a live cookie or bearer
// token never leaves the server in a response.
func taskSessionDTO(s db.TaskSession) db.TaskSession {
	masked := make(map[string]string, len(s.Headers))
	for k := range s.Headers {
		masked[k] = notify.MaskedPrefix
	}
	s.Headers = masked
	return s
}

// Session-bank HTTP API for the Settings card: list, create/update (by name),
// delete, and seed from recorded traffic. Every handler resolves the task id the
// same way the credentials API does, so a session is always scoped to its task.

// sessionTaskID resolves and validates the {id} path value as a task id.
func (s *Server) sessionTaskID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return s.taskCredentialTaskID(w, r)
}

func (s *Server) listTaskSessionsHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := s.sessionTaskID(w, r)
	if !ok {
		return
	}
	list, err := s.m.PG().ListTaskSessions(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for i := range list {
		list[i] = taskSessionDTO(list[i])
	}
	writeJSON(w, 200, list)
}

type taskSessionReq struct {
	Name    string            `json:"name"`
	Headers map[string]string `json:"headers"`
}

func (s *Server) upsertTaskSessionHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := s.sessionTaskID(w, r)
	if !ok {
		return
	}
	var req taskSessionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	sess, err := s.m.PG().UpsertTaskSession(id, req.Name, req.Headers)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, taskSessionDTO(sess))
}

func (s *Server) deleteTaskSessionHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := s.sessionTaskID(w, r)
	if !ok {
		return
	}
	sid, err := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	if err != nil || sid <= 0 {
		writeErr(w, 400, "invalid session id")
		return
	}
	if err := s.m.PG().DeleteTaskSession(id, sid); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) seedTaskSessionsHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := s.sessionTaskID(w, r)
	if !ok {
		return
	}
	n, err := s.seedTaskSessions(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"seeded": n})
}
