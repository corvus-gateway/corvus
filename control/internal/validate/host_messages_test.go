package validate

import (
	"strings"
	"testing"
)

func TestHostAndDomainHelpfulMessages(t *testing.T) {
	t.Run("forwardHost proxy host", func(t *testing.T) {
		cases := []struct {
			input   string
			wantSub string
		}{
			{"http://app", "http://"},
			{"app:8080", ":port"},
			{"app/x", "/path"},
		}
		for _, tc := range cases {
			var errs Errors
			forwardHost(&errs, "forward_host", tc.input)
			if len(errs) != 1 {
				t.Fatalf("%q: expected 1 error, got %d (%v)", tc.input, len(errs), errs)
			}
			if errs[0].Field != "forward_host" || errs[0].Code != "invalid" {
				t.Fatalf("%q: unexpected field/code: %+v", tc.input, errs[0])
			}
			if !strings.Contains(errs[0].Message, tc.wantSub) {
				t.Fatalf("%q: expected message to contain %q, got %q", tc.input, tc.wantSub, errs[0].Message)
			}
		}
	})

	t.Run("forwardHost IPv6 stays ipv6_unsupported", func(t *testing.T) {
		var errs Errors
		forwardHost(&errs, "forward_host", "::1")
		if len(errs) != 1 || errs[0].Code != "ipv6_unsupported" {
			t.Fatalf("expected ipv6_unsupported, got %+v", errs)
		}
	})

	t.Run("hostDomains", func(t *testing.T) {
		cases := []struct {
			input   string
			wantSub string
		}{
			{"https://example.com", "http://"},
			{"example.com:8443", ":port"},
			{"example.com/app", "/path"},
		}
		for _, tc := range cases {
			var errs Errors
			hostDomains(&errs, []string{tc.input})
			if len(errs) != 1 {
				t.Fatalf("%q: expected 1 error, got %d (%v)", tc.input, len(errs), errs)
			}
			if errs[0].Field != "domains" || errs[0].Code != "invalid_domain" {
				t.Fatalf("%q: unexpected field/code: %+v", tc.input, errs[0])
			}
			if !strings.Contains(errs[0].Message, tc.wantSub) {
				t.Fatalf("%q: expected message to contain %q, got %q", tc.input, tc.wantSub, errs[0].Message)
			}
		}
	})
}
