-- Rate limit options: a rate per minute instead of per second (requests_per_minute
-- > 0, requests_per_second then 0), how a burst is served (burst_mode "nodelay": at once,
-- as before; "delay": the first burst_delay excess requests at once, the rest of the
-- burst slowed down to the rate), and further policies for path prefixes of a proxy host
-- (JSON [{"path": "/login", "rate_limit_id": 3}]). Policies and hosts that exist keep
-- what they did: per second, burst served at once, one policy for the whole host.
ALTER TABLE rate_limits ADD COLUMN requests_per_minute INTEGER NOT NULL DEFAULT 0;
ALTER TABLE rate_limits ADD COLUMN burst_mode TEXT NOT NULL DEFAULT 'nodelay';
ALTER TABLE rate_limits ADD COLUMN burst_delay INTEGER NOT NULL DEFAULT 0;
ALTER TABLE proxy_hosts ADD COLUMN rate_limit_paths TEXT NOT NULL DEFAULT '[]';
