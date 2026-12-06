-- Session bank: named credential sets (cookie/bearer/etc headers) scoped to one
-- task. The authz_diff tool replays a request as each session to surface
-- access-control differences. Credentials never cross tasks: every read and
-- write is filtered by task_id, and ON DELETE CASCADE drops a task's sessions
-- with it.
CREATE TABLE IF NOT EXISTS task_sessions (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    headers    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (task_id, name)
);
CREATE INDEX IF NOT EXISTS idx_task_sessions_task ON task_sessions(task_id);
