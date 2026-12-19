package api

import (
	"net/http"
	"time"

	"corvus/control/internal/bots"
	"corvus/control/internal/store"
)

// botInfo is one verified bot in GET /api/bots.
type botInfo struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Category   string   `json:"category"`
	Tokens     []string `json:"tokens"`
	NetworksV4 int      `json:"networks_v4"`
	NetworksV6 int      `json:"networks_v6"`
	RDNS       []string `json:"rdns"` // reverse DNS suffixes (used only with reverse_dns)
}

// botsStatus is GET /api/bots: the compiled-in catalogue and snapshot, the global
// settings and whether the reverse DNS check can be used with the gateway's resolver.
type botsStatus struct {
	Generated  time.Time         `json:"generated"`
	AgeDays    int               `json:"age_days"`
	MaxAgeDays int               `json:"max_age_days"`
	Stale      bool              `json:"stale"`
	Bots       []botInfo         `json:"bots"`
	Settings   store.BotSettings `json:"settings"`
	// Resolver is the gateway's DNS resolver (CORVUS_RESOLVER); ResolverUsable reports
	// whether it is an IP address the reverse DNS check can query.
	Resolver       string `json:"resolver"`
	ResolverUsable bool   `json:"resolver_usable"`
	Error          string `json:"error,omitempty"`
}

func (s *Server) botsStatus(r *http.Request) (botsStatus, error) {
	st := botsStatus{Bots: []botInfo{}, MaxAgeDays: int(bots.MaxAge.Hours() / 24), Resolver: s.Paths.Resolver}
	_, _, st.ResolverUsable = bots.Nameserver(s.Paths.Resolver)
	set, err := s.Store.BotSettings(r.Context())
	if err != nil {
		return st, err
	}
	st.Settings = set
	cat, snap, err := bots.Embedded()
	if err != nil {
		st.Error = err.Error()
		return st, nil
	}
	now := time.Now()
	st.Generated, st.AgeDays, st.Stale = snap.Generated, int(snap.Age(now).Hours()/24), snap.Stale(now)
	for _, b := range cat.Bots {
		sb := snap.Bots[b.ID]
		rdns := b.RDNS
		if rdns == nil {
			rdns = []string{}
		}
		st.Bots = append(st.Bots, botInfo{ID: b.ID, Name: b.Name, Category: b.Category, Tokens: b.Tokens,
			NetworksV4: len(sb.V4), NetworksV6: len(sb.V6), RDNS: rdns})
	}
	return st, nil
}

// getBots is GET /api/bots.
func (s *Server) getBots(w http.ResponseWriter, r *http.Request) {
	st, err := s.botsStatus(r)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, st)
}

// putBotSettings is PUT /api/settings/bots: {"reverse_dns": bool}. Deployed at once (the
// gateway reads the setting from rules.json) and audited.
func (s *Server) putBotSettings(w http.ResponseWriter, r *http.Request) {
	var in store.BotSettings
	if !decode(w, r, &in) {
		return
	}
	var before store.BotSettings
	ver, err := s.Deployer.Apply(r.Context(), userID(r), "update verified bot settings", func(tx *store.Store) error {
		var err error
		if before, err = tx.BotSettings(r.Context()); err != nil {
			return err
		}
		return tx.SetBotSettings(r.Context(), in)
	})
	if err != nil {
		fail(w, err)
		return
	}
	s.audit(r, "bots.update", "settings:bots", map[string]any{"before": before, "after": in})
	st, err := s.botsStatus(r)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"bots": st, "version": ver})
}

// withBotDefaults shows hosts stored before the setting existed as they behave: their
// under-attack mode lets verified bots through (store.UnderAttackConfig.LetsVerifiedBots).
func withBotDefaults(list []store.ProxyHost) {
	for i := range list {
		if list[i].UnderAttackConfig.VerifiedBots == nil {
			on := true
			list[i].UnderAttackConfig.VerifiedBots = &on
		}
	}
}
