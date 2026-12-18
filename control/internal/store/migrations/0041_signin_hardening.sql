-- Login page hardening (sign-in users, #294):
-- * two-step enrolment needs a one-time code issued by an administrator (keyed hash and
--   expiry; '' = none issued, which keeps the old behaviour for users already waiting);
-- * recovery codes after enrolment (JSON array of keyed hashes; '' = none);
-- * sessions ended with "sign out" (session id until the session would have expired).
ALTER TABLE signin_users ADD COLUMN totp_enroll_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE signin_users ADD COLUMN totp_enroll_expires TIMESTAMP;
ALTER TABLE signin_users ADD COLUMN totp_recovery TEXT NOT NULL DEFAULT '';

CREATE TABLE signin_revoked (
    sid        TEXT PRIMARY KEY,
    host_id    INTEGER NOT NULL,
    expires_at TIMESTAMP NOT NULL
);
CREATE INDEX signin_revoked_expires ON signin_revoked(expires_at);
