package api

import (
	"encoding/json"
	"testing"
)

func TestCredentialText(t *testing.T) {
	const ini = "dns_cloudflare_api_token=ini"
	cases := []struct {
		name string
		ini  string
		raw  json.RawMessage
		want string
	}{
		{"nil raw", ini, nil, ini},
		// Today's behaviour: json.Unmarshal decodes null into a string without an error,
		// so an explicit null returns "" instead of falling back to ini.
		{"null", ini, json.RawMessage("null"), ""},
		{"JSON string wins over ini", ini, json.RawMessage(`"dns_cloudflare_api_token=s"`), "dns_cloudflare_api_token=s"},
		// Today's behaviour: an empty JSON string still beats a filled-in ini.
		{"empty JSON string wins over ini", ini, json.RawMessage(`""`), ""},
		{"api_token object", ini, json.RawMessage(`{"api_token":"t"}`), "dns_cloudflare_api_token=t"},
		{"empty api_token", ini, json.RawMessage(`{"api_token":""}`), ini},
		{"object without api_token", ini, json.RawMessage(`{"other":"x"}`), ini},
		{"non-string value fails the whole object", ini, json.RawMessage(`{"api_token":"t","n":1}`), ini},
		{"number", ini, json.RawMessage(`42`), ini},
		{"invalid JSON", ini, json.RawMessage(`{`), ini},
		{"nil raw and empty ini", "", nil, ""},
	}
	for _, c := range cases {
		if got := credentialText(c.ini, c.raw); got != c.want {
			t.Errorf("%s: credentialText(%q, %s) = %q, want %q", c.name, c.ini, c.raw, got, c.want)
		}
	}
}
