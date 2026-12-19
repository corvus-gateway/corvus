package store

import (
	"context"
	"encoding/json"
)

// BotSettings are the global settings of verified bots (ADR-011), stored in meta "bots".
type BotSettings struct {
	// ReverseDNS: confirm a claimed crawler from outside its published networks with a
	// reverse and forward DNS lookup (FCrDNS) before calling it fake. Off by default: the
	// lookups go to name servers the client's address points at.
	ReverseDNS bool `json:"reverse_dns"`
}

// BotSettings returns the stored settings (defaults when none are stored).
func (s *Store) BotSettings(ctx context.Context) (BotSettings, error) {
	var b BotSettings
	v, err := s.GetMeta(ctx, "bots")
	if err != nil || v == "" {
		return b, err
	}
	err = json.Unmarshal([]byte(v), &b)
	return b, err
}

// SetBotSettings stores the settings.
func (s *Store) SetBotSettings(ctx context.Context, b BotSettings) error {
	return s.SetMeta(ctx, "bots", toJSON(b))
}
