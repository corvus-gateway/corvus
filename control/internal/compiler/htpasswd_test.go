package compiler

import (
	"slices"
	"testing"

	"corvus/control/internal/store"
)

func TestHtpasswdHash(t *testing.T) {
	for h, want := range map[string]bool{
		"$2a$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234": true,
		"$2b$12$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234": true,
		"$2y$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234": true,
		"$apr1$saltsalt$abcdefghijklmnopqrstuv":                        true,
		"":                                                             false,
		"secret":                                                       false,
		"$1$saltsalt$abcdefghijklmnopqrstuv":                           false,
		"$5$saltsalt$abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUV": false,
		"$6$saltsalt$abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUV": false,
		"{SHA}W6ph5Mm5Pz8GgiULbPgzG37mj9g=":                            false,
		"$2x$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234": false,
		" $2a$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ0123": false,
		"$APR1$saltsalt$abcdefghijklmnopqrstuv":                        false,
	} {
		if got := htpasswdHash(h); got != want {
			t.Errorf("htpasswdHash(%q) = %v, want %v", h, got, want)
		}
	}
}

func TestErrorCodes(t *testing.T) {
	all := []int{502, 503, 504}
	for name, tc := range map[string]struct {
		rl   *store.RateLimit
		want []int
	}{
		"no rate limit":                {nil, all},
		"429 is not an upstream error": {&store.RateLimit{StatusCode: 429}, all},
		"503 is left out":              {&store.RateLimit{StatusCode: 503}, []int{502, 504}},
		"502 is left out":              {&store.RateLimit{StatusCode: 502}, []int{503, 504}},
		"504 is left out":              {&store.RateLimit{StatusCode: 504}, []int{502, 503}},
		"403 is not an upstream error": {&store.RateLimit{StatusCode: 403}, all},
		"zero status code":             {&store.RateLimit{}, all},
	} {
		if got := errorCodes(tc.rl); !slices.Equal(got, tc.want) {
			t.Errorf("%s: errorCodes = %v, want %v", name, got, tc.want)
		}
	}

	if !slices.Equal(UpstreamErrorCodes, all) {
		t.Errorf("UpstreamErrorCodes = %v, want %v", UpstreamErrorCodes, all)
	}
	got := errorCodes(&store.RateLimit{StatusCode: 503})
	got[0] = 999
	if !slices.Equal(UpstreamErrorCodes, all) {
		t.Errorf("errorCodes result aliases UpstreamErrorCodes: now %v", UpstreamErrorCodes)
	}
}
