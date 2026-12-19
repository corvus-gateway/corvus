-- Security exceptions (ADR-010): "do not do X for requests that match Y", unordered and
-- unioned, with a reason, an optional expiry and review date, and an origin. scope is
-- "all" (every proxy host) or "hosts" (security_exception_hosts); match is the
-- condition expression (JSON, the format of security_rules.expression); skips the
-- checks left out (JSON list, control/internal/detections). Nothing exists before this
-- migration, so requests are handled as before until an exception is created.
CREATE TABLE security_exceptions (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    uid        TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    reason     TEXT NOT NULL DEFAULT '',
    enabled    INTEGER NOT NULL DEFAULT 1,
    scope      TEXT NOT NULL DEFAULT 'hosts',
    match      TEXT NOT NULL,
    skips      TEXT NOT NULL,
    review_at  TIMESTAMP NULL,
    expires_at TIMESTAMP NULL,
    origin     TEXT NOT NULL DEFAULT '{"kind":"manual"}',
    created_by INTEGER NULL,
    updated_by INTEGER NULL,
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);
CREATE TABLE security_exception_hosts (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    exception_id INTEGER NOT NULL REFERENCES security_exceptions(id) ON DELETE CASCADE,
    host_id      INTEGER NOT NULL REFERENCES proxy_hosts(id) ON DELETE CASCADE,
    UNIQUE (exception_id, host_id)
);
