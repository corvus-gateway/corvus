package api

import (
	"fmt"
	"net/http"

	"corvus/control/internal/compiler"
	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

// ------------------------------------------------------------------ streams (TCP/UDP)

type streamInput struct {
	IncomingPort  int     `json:"incoming_port"`
	TCP           *bool   `json:"tcp_forwarding"`
	UDP           bool    `json:"udp_forwarding"`
	ForwardHost   string  `json:"forward_host"`
	ForwardPort   int     `json:"forward_port"`
	CertificateID *int64  `json:"certificate_id"`
	Enabled       *bool   `json:"enabled"`
	Notes         *string `json:"notes"` // omitted = unchanged
	// PROXY protocol (TCP only); omitted = unchanged (off for a new stream).
	ProxyProtocolIn  *bool `json:"proxy_protocol_in"`
	ProxyProtocolOut *bool `json:"proxy_protocol_out"`
	// Do not refuse banned clients; omitted = unchanged (bans apply to a new stream).
	IgnoreBans *bool `json:"ignore_bans"`
}

func (in streamInput) apply(st *store.Stream) {
	st.IncomingPort, st.UDP, st.ForwardHost, st.ForwardPort, st.CertificateID = in.IncomingPort, in.UDP, in.ForwardHost, in.ForwardPort, in.CertificateID
	st.TCP = in.TCP == nil || *in.TCP
	st.Enabled = in.Enabled == nil || *in.Enabled
	if in.Notes != nil {
		st.Notes = *in.Notes
	}
	if in.ProxyProtocolIn != nil {
		st.ProxyProtocolIn = *in.ProxyProtocolIn
	}
	if in.ProxyProtocolOut != nil {
		st.ProxyProtocolOut = *in.ProxyProtocolOut
	}
	if in.IgnoreBans != nil {
		st.IgnoreBans = *in.IgnoreBans
	}
}

// checkStream validates a stream against the rest of the configuration (inside the tx).
func checkStream(r *http.Request, tx *store.Store, p compiler.Paths, st *store.Stream) error {
	if err := validate.Stream(st); err != nil {
		return err
	}
	ctx := r.Context()
	var errs validate.Errors
	if st.CertificateID != nil {
		// A pending certificate is allowed: the TCP listener starts once it is issued.
		if _, err := tx.CertificateByID(ctx, *st.CertificateID); err != nil {
			errs = append(errs, validate.FieldError{Field: "certificate_id", Code: "not_found", Message: "certificate does not exist"})
		}
	}
	others, err := tx.ListStreams(ctx)
	if err != nil {
		return err
	}
	n, err := tx.Network(ctx)
	if err != nil {
		return err
	}
	if st.ProxyProtocolIn {
		// The header is believed only from the trusted PROXY protocol sources.
		if _, err := compiler.StreamPPTrusted(n.ProxyProtocol); err != nil {
			errs = append(errs, validate.FieldError{Field: "proxy_protocol_in", Code: "trusted_required", Message: err.Error()})
		}
	}
	p = p.WithNetwork(n) // the PROXY protocol listeners are Corvus's ports too
	if why := compiler.StreamConflict(p, others, st); why != "" {
		errs = append(errs, validate.FieldError{Field: "incoming_port", Code: "conflict", Message: why})
	}
	// Not to the admin console: on loopback (also when mapped to the Docker host, where
	// the console port is published) or on this container.
	if p.AdminPort > 0 && st.ForwardPort == p.AdminPort && (compiler.IsLoopback(st.ForwardHost) || compiler.SelfHost(st.ForwardHost)) {
		why := fmt.Sprintf("port %d is used internally by Corvus (admin console)", p.AdminPort)
		errs = append(errs, validate.FieldError{Field: "forward_host", Code: "internal", Message: why})
	}
	return errs.OrNil()
}

// streamItem is a stream in the list, with the connections it refused from banned
// clients since corvus-control started (gateway/lua/corvus/stream.lua).
type streamItem struct {
	store.Stream
	BanRejects int64 `json:"ban_rejects"`
}

func (s *Server) listStreams(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListStreams(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	var rejects map[int64]int64
	if s.Traffic != nil {
		rejects = s.Traffic.StreamBans().Rejects
	}
	out := make([]streamItem, len(list))
	for i, st := range list {
		out[i] = streamItem{Stream: st, BanRejects: rejects[st.ID]}
	}
	writeJSON(w, 200, out)
}

func (s *Server) getStream(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	st, err := s.Store.StreamByID(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, st)
}

func (s *Server) createStream(w http.ResponseWriter, r *http.Request) {
	var in streamInput
	if !decode(w, r, &in) {
		return
	}
	st := &store.Stream{}
	in.apply(st)
	v, err := s.Deployer.Apply(r.Context(), userID(r), fmt.Sprintf("create stream :%d", in.IncomingPort), func(tx *store.Store) error {
		if err := checkStream(r, tx, s.Paths, st); err != nil {
			return err
		}
		return tx.SaveStream(r.Context(), st)
	})
	if err != nil {
		fail(w, err)
		return
	}
	s.audit(r, "stream.create", fmt.Sprintf("stream:%d", st.ID), st)
	writeJSON(w, 201, map[string]any{"stream": st, "version": v})
}

func (s *Server) updateStream(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in streamInput
	if !decode(w, r, &in) {
		return
	}
	var before, st *store.Stream
	v, err := s.Deployer.Apply(r.Context(), userID(r), fmt.Sprintf("update stream #%d", id), func(tx *store.Store) error {
		var err error
		if before, err = tx.StreamByID(r.Context(), id); err != nil {
			return err
		}
		cp := *before
		st = &cp
		in.apply(st)
		if err := checkStream(r, tx, s.Paths, st); err != nil {
			return err
		}
		return tx.SaveStream(r.Context(), st)
	})
	if err != nil {
		fail(w, err)
		return
	}
	s.audit(r, "stream.update", fmt.Sprintf("stream:%d", id), map[string]any{"before": before, "after": st})
	writeJSON(w, 200, map[string]any{"stream": st, "version": v})
}

func (s *Server) deleteStream(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var before *store.Stream
	v, err := s.Deployer.Apply(r.Context(), userID(r), fmt.Sprintf("delete stream #%d", id), func(tx *store.Store) error {
		var err error
		if before, err = tx.StreamByID(r.Context(), id); err != nil {
			return err
		}
		return tx.DeleteStream(r.Context(), id)
	})
	if err != nil {
		fail(w, err)
		return
	}
	s.audit(r, "stream.delete", fmt.Sprintf("stream:%d", id), before)
	writeJSON(w, 200, map[string]any{"version": v})
}
