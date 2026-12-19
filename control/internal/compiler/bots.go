package compiler

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"corvus/control/internal/bots"
	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

// botsJSON is rules.json "bots": the verified bots for gateway/lua/corvus/goodbot.lua.
// Rendered only when an enabled proxy host uses them (under attack with verified bots, or
// fake-bot handling).
type botsJSON struct {
	// Generated: when the snapshot of networks was made (unix). A claim from outside a
	// bot's networks is "fake" only while the snapshot is younger than MaxAge seconds.
	Generated int64 `json:"generated"`
	MaxAge    int64 `json:"max_age"`
	// RDNS: confirm claims from outside the networks with reverse DNS (opt-in, and only
	// with a name server the gateway can query: NS).
	RDNS bool          `json:"rdns,omitempty"`
	NS   *nsJSON       `json:"ns,omitempty"`
	List []botListJSON `json:"list"`
}

type nsJSON struct {
	Host string `json:"host"` // IP address
	Port int    `json:"port"`
}

type botListJSON struct {
	ID     string   `json:"id"`
	Tokens []string `json:"tokens"` // lower case, matched as substrings of the User-Agent
	// File: the bot's networks as a range file (internal/ipset). A file the gateway cannot
	// open disables that bot only (no verdict), not the configuration.
	File listFileJSON `json:"l"`
	RDNS []string     `json:"rdns,omitempty"`
}

// hostBotJSON are the bot settings of a proxy host in rules.json (inlined in hostJSON).
type hostBotJSON struct {
	// VB: under attack, verified bots are not challenged.
	VB bool `json:"vb,omitempty"`
	// Fake: what happens to a claim from outside the bot's networks: log | challenge |
	// block (absent: off).
	Fake string `json:"fake,omitempty"`
	// BotCh: the challenge for fake = challenge (the host's under-attack challenge
	// settings, virtual rule 0, so one pass satisfies both).
	BotCh *underAttackJSON `json:"bot_ch,omitempty"`
}

// hostBots returns the bot settings of a host for the gateway.
func hostBots(h store.ProxyHost) hostBotJSON {
	var out hostBotJSON
	uc := h.UnderAttackConfig
	validate.UnderAttackDefaults(&uc)
	if (h.UnderAttack == "on" || h.UnderAttack == "auto") && uc.LetsVerifiedBots() {
		out.VB = true
	}
	switch h.FakeBots {
	case store.FakeBotsLog, store.FakeBotsBlock:
		out.Fake = h.FakeBots
	case store.FakeBotsChallenge:
		out.Fake = h.FakeBots
		out.BotCh = &underAttackJSON{CookieDomain: uc.CookieDomain,
			challengeJSON: challengeJSON{Mode: uc.Mode, Difficulty: uc.Difficulty, TTL: uc.TTL, Bind: uc.Bind}}
	}
	return out
}

func (b hostBotJSON) used() bool { return b.VB || b.Fake != "" }

// botPolicy renders rules.json "bots" and writes every bot's range file. nil when the
// compiled-in catalogue is unusable (logged; verified bots then have no effect).
func (c *Compiler) botPolicy(ctx context.Context, s *store.Store) (*botsJSON, error) {
	cat, snap, err := bots.Embedded()
	if err != nil {
		slog.Error("verified bots unavailable: the compiled-in catalogue is invalid", "err", err)
		return nil, nil
	}
	set, err := s.BotSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := &botsJSON{Generated: snap.Generated.Unix(), MaxAge: int64(bots.MaxAge.Seconds()), List: []botListJSON{}}
	if set.ReverseDNS {
		if addr, port, ok := bots.Nameserver(c.P.Resolver); ok {
			out.RDNS, out.NS = true, &nsJSON{Host: addr.String(), Port: int(port)}
		} else {
			slog.Warn("verified bots: reverse DNS is on but the gateway's resolver is not an IP address; claims are checked against the published networks only (set CORVUS_RESOLVER to an IP address)", "resolver", c.P.Resolver)
		}
	}
	dir := c.listDir()
	for _, b := range cat.Bots {
		rs, err := snap.Bots[b.ID].Set()
		if err != nil {
			return nil, fmt.Errorf("verified bot %s: %w", b.ID, err)
		}
		info, err := dir.Write(rs)
		if err != nil {
			return nil, fmt.Errorf("verified bot %s: %w", b.ID, err)
		}
		bl := botListJSON{ID: b.ID, Tokens: b.Tokens, File: listFileJSON{Path: filepath.ToSlash(dir.File(info.Hash)), SHA256: info.Hash}}
		if out.RDNS {
			bl.RDNS = b.RDNS
		}
		out.List = append(out.List, bl)
	}
	return out, nil
}
