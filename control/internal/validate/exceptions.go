package validate

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"corvus/control/internal/detections"
	"corvus/control/internal/store"
)

// Limits of security exceptions (ADR-010).
const (
	MaxExceptions         = 500 // per instance
	MaxExceptionsPerHost  = 100 // exceptions that apply to one proxy host (scope all included)
	MaxExceptionGroups    = 4
	MaxExceptionConds     = 8
	MaxExceptionSkips     = 32
	MaxExceptionNameBytes = 128
	MaxExceptionReason    = 500
)

// exceptionOps: the fields an exception scope may test, with their operators. Scopes
// stay narrow on purpose: no request body, query, User-Agent or Referer, and no negative
// operator on client data (ip.src not_in is the only one: the client cannot choose its
// address). "Advanced" fields and operators (regular expressions, request headers) are
// marked in the console; a header condition is client-controlled and needs confirming.
var exceptionOps = map[string][]string{
	"http.path_normalized": {"eq", "under", "matches"},
	"http.method":          {"in"},
	"ip.src":               {"in", "not_in"},
	"ip.country":           {"in"},
	"http.host":            {"eq", "in"},
	"http.header":          {"exists", "eq"},
}

// ExceptionFields lists the fields of exception scopes (for the API and console).
func ExceptionFields() map[string][]string {
	out := map[string][]string{}
	for f, ops := range exceptionOps {
		out[f] = slices.Clone(ops)
	}
	return out
}

// Confirmation classes (detections.Warn*), in the order the console asks for them.
var ConfirmClasses = []string{detections.WarnAllHosts, detections.WarnCapacityHole, detections.WarnClientControlled, detections.WarnBodyOff}

// ExceptionWarnings returns the warning classes of an exception (sorted as
// ConfirmClasses): all_hosts for scope all, capacity_hole for skipping the rate limit,
// the access queue or the under-attack challenge (also through "challenge"), client_controlled for a request header
// condition, body_off for skipping body inspection or its size and encoding checks.
func ExceptionWarnings(e *store.SecurityException) []string {
	set := map[string]bool{}
	if e.Scope == "all" {
		set[detections.WarnAllHosts] = true
	}
	for _, s := range e.Skips {
		if d, ok := detections.Lookup(s); ok && d.Warn != "" {
			set[d.Warn] = true
		}
	}
	for _, g := range e.Match.Groups {
		for _, c := range g {
			if c.Field == "http.header" {
				set[detections.WarnClientControlled] = true
			}
		}
	}
	out := []string{}
	for _, c := range ConfirmClasses {
		if set[c] {
			out = append(out, c)
		}
	}
	return out
}

// SecurityException validates and normalises an exception. confirm lists the warning
// classes the client confirmed: a missing one is reported as code "confirm_required"
// (field "confirm", message the class). listKind returns the kind of a list id ("" when
// it does not exist; nil skips the check); hostExists reports whether a proxy host id
// exists. now is the time an expiry must lie after (zero: not checked).
func SecurityException(e *store.SecurityException, confirm []string, now time.Time, listKind func(int64) string, hostExists func(int64) bool) error {
	var errs Errors
	e.Name = strings.TrimSpace(e.Name)
	e.Reason = strings.TrimSpace(e.Reason)
	if len(e.Name) > MaxExceptionNameBytes || !DisplayName(e.Name, MaxExceptionNameBytes) {
		errs.add("name", "invalid", "name must be 1-%d bytes, without control characters", MaxExceptionNameBytes)
	}
	if e.Reason == "" {
		errs.add("reason", "required", "say why the exception is needed")
	} else if len(e.Reason) > MaxExceptionReason || !utf8.ValidString(e.Reason) || strings.ContainsRune(e.Reason, 0) {
		errs.add("reason", "invalid", "reason must be at most %d bytes", MaxExceptionReason)
	}
	switch e.Scope {
	case "all":
		e.HostIDs = []int64{}
	case "", "hosts":
		e.Scope = "hosts"
		if len(e.HostIDs) == 0 {
			errs.add("host_ids", "required", "select at least one proxy host")
		}
		seen := map[int64]bool{}
		ids := []int64{}
		for _, h := range e.HostIDs {
			if hostExists != nil && !hostExists(h) {
				errs.add("host_ids", "not_found", "proxy host %d does not exist", h)
			} else if !seen[h] {
				seen[h] = true
				ids = append(ids, h)
			}
		}
		e.HostIDs = ids
	default:
		errs.add("scope", "invalid", "scope must be all or hosts")
	}
	exceptionMatch(e, listKind, &errs)
	exceptionSkips(e, &errs)
	if e.ExpiresAt != nil && !now.IsZero() && !e.ExpiresAt.After(now) {
		errs.add("expires_at", "invalid", "the expiry must lie in the future")
	}
	if e.ReviewAt != nil && e.ExpiresAt != nil && e.ReviewAt.After(*e.ExpiresAt) {
		errs.add("review_at", "invalid", "the review date must not lie after the expiry")
	}
	if len(errs) > 0 {
		return errs
	}
	for _, c := range ExceptionWarnings(e) {
		if !slices.Contains(confirm, c) {
			errs.add("confirm", "confirm_required", "%s", c)
		}
	}
	return errs.OrNil()
}

func exceptionMatch(e *store.SecurityException, listKind func(int64) string, errs *Errors) {
	groups := e.Match.Groups
	n := 0
	for _, g := range groups {
		n += len(g)
	}
	switch {
	case n == 0:
		errs.add("match", "required", "add at least one condition (a path, method, address …)")
		return
	case len(groups) > MaxExceptionGroups:
		errs.add("match", "too_many", "at most %d OR groups", MaxExceptionGroups)
		return
	}
	for gi := range groups {
		if len(groups[gi]) == 0 {
			errs.add("match", "invalid", "empty condition group")
		}
		if len(groups[gi]) > MaxExceptionConds {
			errs.add("match", "too_many", "at most %d conditions per group", MaxExceptionConds)
			continue
		}
		for ci := range groups[gi] {
			field := fmt.Sprintf("match.groups.%d.%d", gi, ci)
			if code, err := exceptionCondition(&groups[gi][ci], listKind); err != nil {
				errs.add(field, code, "%s", err.Error())
			}
		}
	}
}

// exceptionCondition validates one condition of an exception scope; the code is
// "not_allowed" for a field or operator exceptions do not offer, else "invalid".
func exceptionCondition(c *store.Condition, listKind func(int64) string) (string, error) {
	ops, ok := exceptionOps[c.Field]
	if !ok {
		return "not_allowed", fmt.Errorf("exceptions cannot test %q (paths, methods, addresses, countries, host names and request headers only)", c.Field)
	}
	if !slices.Contains(ops, c.Operator) {
		return "not_allowed", fmt.Errorf("operator %q is not available for %s in exceptions", c.Operator, c.Field)
	}
	if c.Field != "http.header" {
		c.CI = false
	}
	if c.Operator == "under" {
		// the condition checks of security rules (values, single value): as starts_with
		cc := *c
		cc.Operator = "starts_with"
		if err := condition(&cc, listKind); err != nil {
			return "invalid", err
		}
		c.Value, c.Name = cc.Value, cc.Name
	} else if err := condition(c, listKind); err != nil {
		return "invalid", err
	}
	switch c.Field {
	case "http.path_normalized":
		if c.Operator != "matches" && !strings.HasPrefix(c.Value[0], "/") {
			return "invalid", fmt.Errorf("a path must start with /")
		}
	case "http.host":
		for i, v := range c.Value {
			v = strings.ToLower(strings.TrimSuffix(v, "."))
			if !Domain(v) || strings.HasPrefix(v, "*.") {
				return "invalid", fmt.Errorf("invalid host name %q", c.Value[i])
			}
			c.Value[i] = v
		}
	}
	return "", nil
}

func exceptionSkips(e *store.SecurityException, errs *Errors) {
	if len(e.Skips) == 0 {
		errs.add("skips", "required", "choose at least one check to skip")
		return
	}
	if len(e.Skips) > MaxExceptionSkips {
		errs.add("skips", "too_many", "at most %d checks per exception", MaxExceptionSkips)
		return
	}
	seen := map[string]bool{}
	out := []string{}
	for i, s := range e.Skips {
		s = strings.TrimSpace(s)
		field := fmt.Sprintf("skips[%d]", i)
		if detections.IsReserved(s) {
			errs.add(field, "reserved", "%q is reserved for a later version", s)
			continue
		}
		d, ok := detections.Lookup(s)
		switch {
		case !ok:
			errs.add(field, "invalid", "unknown check %q", s)
			continue
		case !d.Skippable:
			errs.add(field, "not_skippable", "%s is never skipped: a body the gateway could not inspect completely is refused", s)
			continue
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	e.Skips = out
}
