package alerts

import (
	"context"
	"fmt"

	"corvus/control/internal/traffic"
)

// streamBanFindings: TCP/UDP streams that should refuse banned clients may not: the
// stream workers report a missing or damaged ban list, or stopped reporting (stale
// status file), or corvus-control could not write the latest list (the workers then
// keep an outdated one and report nothing wrong). Only while an enabled stream applies the bans and only once
// corvus-control has looked for the status file (it runs with the gateway).
func (e *Engine) streamBanFindings(ctx context.Context, c *traffic.Collector, tr map[string]string) []finding {
	sb := c.StreamBans()
	if !sb.Polled {
		return nil
	}
	bad := sb.Stale || (!sb.Written.IsZero() && !sb.OK) || sb.WriteError != ""
	if !bad {
		return nil
	}
	streams, err := e.Store.ListStreams(ctx)
	if err != nil {
		return nil
	}
	n := 0
	for _, st := range streams {
		if st.Enabled && !st.IgnoreBans {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	text := tr["stream_bans_snapshotText"]
	switch {
	case sb.Stale:
		text = tr["stream_bans_staleText"]
	case sb.WriteError != "" && sb.OK:
		text = tr["stream_bans_writeText"]
	}
	return []finding{{rule: "stream_bans_snapshot", key: "streams", title: tr["stream_bans_snapshot"],
		text: fmt.Sprintf(text, n), fields: [][2]string{{tr["streams"], fmt.Sprint(n)}}}}
}
