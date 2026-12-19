-- What a proxy host does with requests whose User-Agent claims a verified bot (Googlebot,
-- Bingbot, UptimeRobot …) from an address outside the bot's published networks
-- (ADR-011): off | log | challenge | block. Off for every host, existing or new: the
-- setting changes nothing until the operator chooses it. ("Let verified bots through"
-- under attack lives in under_attack_config.verified_bots; absent there means on.)
ALTER TABLE proxy_hosts ADD COLUMN fake_bots TEXT NOT NULL DEFAULT 'off';
