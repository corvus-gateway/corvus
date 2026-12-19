-- Per stream: do not refuse banned client addresses (ADR-008 M1). Bans apply to streams
-- from this version on; 0 (the default, also for every existing stream) applies them.
-- Inverted on purpose: a stream built in code without the field (NPM import) keeps the
-- protection instead of silently skipping it.
ALTER TABLE streams ADD COLUMN ignore_bans INTEGER NOT NULL DEFAULT 0;
