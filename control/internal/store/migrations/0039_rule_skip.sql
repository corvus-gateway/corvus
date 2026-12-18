-- Security rule action "skip": the checks a matching request leaves out (JSON list:
-- "challenge", "exploits", "exploits:<category>", "body", "body:<signature>"). Rules that
-- exist have other actions and keep what they did.
ALTER TABLE security_rules ADD COLUMN skip_features TEXT NOT NULL DEFAULT '[]';
