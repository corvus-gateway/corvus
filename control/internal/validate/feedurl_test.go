package validate

import (
	"strings"
	"testing"
)

func TestFeedURL(t *testing.T) {
	const base = "https://example.com/"
	maxURL := base + strings.Repeat("a", MaxListURLLen-len(base))
	tooLongURL := base + strings.Repeat("a", MaxListURLLen+1-len(base))

	accepted := []string{
		"https://example.com/list.txt",
		"https://lists.example.com:8443/a?b=c",
		"https://8.8.8.8/x",
		maxURL,
	}
	for _, u := range accepted {
		if err := FeedURL(u); err != nil {
			t.Errorf("FeedURL(%q) = %v, want nil", u, err)
		}
	}

	rejected := []struct {
		name    string
		url     string
		wantErr string
	}{
		{"http scheme", "http://example.com/x", "only https:// URLs are allowed"},
		{"ftp scheme", "ftp://example.com/x", "only https:// URLs are allowed"},
		{"credentials", "https://user:pw@example.com/x", "credentials in the URL are not allowed"},
		{"localhost", "https://localhost/x", "the URL must point to a public address"},
		{"sub localhost", "https://api.localhost/x", "the URL must point to a public address"},
		{"loopback v4", "https://127.0.0.1/x", "the URL must point to a public address"},
		{"private v4", "https://10.1.2.3/x", "the URL must point to a public address"},
		{"loopback v6", "https://[::1]/x", "the URL must point to a public address"},
		{"empty host", "https:///x", "invalid URL"},
		{"space in path", "https://example.com/a b", "invalid URL"},
		{"too long", tooLongURL, "URL must be at most 2048 characters"},
	}
	for _, tc := range rejected {
		err := FeedURL(tc.url)
		if err == nil {
			t.Errorf("%s: FeedURL(%q) = nil, want error %q", tc.name, tc.url, tc.wantErr)
			continue
		}
		if err.Error() != tc.wantErr {
			t.Errorf("%s: got error %q, want %q", tc.name, err.Error(), tc.wantErr)
		}
	}
}
