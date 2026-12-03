-- Backend certificate verification (JSON store.BackendTLS): whether the gateway checks
-- the certificate of an HTTPS backend before it sends the request, the name it expects
-- and an optional private CA bundle. Hosts that exist keep what the gateway did so far
-- (no verification), stored explicitly so the console shows it; hosts created from now
-- on verify unless the operator turns it off (the API's default, not this column's).
ALTER TABLE proxy_hosts ADD COLUMN backend_tls TEXT NOT NULL DEFAULT '{"verify":false}';
