package validate

import (
	"strings"

	"corvus/control/internal/detections"
	"corvus/control/internal/store"
)

// Request bodies above the inspection limit and attack-pattern exemptions of proxy hosts.

const (
	MaxOversizePassPaths = 20
	MaxExploitExemptions = 50
)

// ExploitCategories are the attack-pattern categories of "block exploits" (the nginx map
// $corvus_exploit and gateway corvus/exploits.lua): host exemptions and skip rules name
// them one by one.
// The list lives in internal/detections.
var ExploitCategories = detections.ExploitCategories()

// inspectionPath normalizes a path prefix of a host setting and reports an error for it
// (field), or returns "" for an empty entry.
func inspectionPath(errs *Errors, field, p string) (string, bool) {
	p = strings.TrimSpace(p)
	switch {
	case p == "":
		return "", false
	case !pathRe.MatchString(p) || strings.Contains(p, "//") || strings.Contains(p, "/../") || strings.HasSuffix(p, "/.."):
		errs.add(field, "invalid", "%q: a path must start with / and contain only letters, digits and ._~/-", p)
		return "", false
	case strings.HasPrefix(p, "/__corvus"):
		errs.add(field, "reserved", "/__corvus is reserved")
		return "", false
	}
	return p, true
}

// bodyOversize normalizes and validates what a proxy host does with bodies above its
// inspection limit. An empty setting is "pass", the behaviour from before it existed (the
// API sets "block" for hosts it creates).
func bodyOversize(errs *Errors, h *store.ProxyHost) {
	switch h.BodyOversize {
	case "":
		h.BodyOversize = store.BodyOversizePass
	case store.BodyOversizePass, store.BodyOversizeBlock:
	default:
		errs.add("body_oversize", "invalid", "bodies above the limit must be pass or block")
	}
	if len(h.BodyOversizePassPaths) > MaxOversizePassPaths {
		errs.add("body_oversize_pass", "too_many", "at most %d upload paths", MaxOversizePassPaths)
		return
	}
	paths := []string{}
	seen := map[string]bool{}
	for _, p := range h.BodyOversizePassPaths {
		if p, ok := inspectionPath(errs, "body_oversize_pass", p); ok && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	h.BodyOversizePassPaths = paths
}

// exploitExempt normalizes and validates a proxy host's attack-pattern exemptions.
func exploitExempt(errs *Errors, h *store.ProxyHost) {
	if len(h.ExploitExempt) > MaxExploitExemptions {
		errs.add("exploit_exempt", "too_many", "at most %d exemptions", MaxExploitExemptions)
		return
	}
	out := []store.ExploitExemption{}
	seen := map[store.ExploitExemption]bool{}
	for _, e := range h.ExploitExempt {
		e.Category = strings.TrimSpace(e.Category)
		known := false
		for _, c := range ExploitCategories {
			known = known || c == e.Category
		}
		if !known {
			errs.add("exploit_exempt", "invalid", "%q is not an attack-pattern category", e.Category)
			continue
		}
		if strings.TrimSpace(e.Path) != "" {
			p, ok := inspectionPath(errs, "exploit_exempt", e.Path)
			if !ok {
				continue
			}
			e.Path = p
		} else {
			e.Path = ""
		}
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	h.ExploitExempt = out
}
