package main

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminCertPaths(t *testing.T) {
	defaultDir := "/data/certs/default"

	tests := []struct {
		name     string
		cert     string
		key      string
		tlsOn    bool
		wantCert string
		wantKey  string
		wantErr  string
	}{
		{
			name:     "TLS enabled with defaults",
			tlsOn:    true,
			wantCert: filepath.Join(defaultDir, "fullchain.pem"),
			wantKey:  filepath.Join(defaultDir, "privkey.pem"),
		},
		{
			name:     "TLS enabled with custom paths",
			cert:     "/custom/cert.pem",
			key:      "/custom/key.pem",
			tlsOn:    true,
			wantCert: "/custom/cert.pem",
			wantKey:  "/custom/key.pem",
		},
		{
			name:    "TLS enabled with only certificate",
			cert:    "/custom/cert.pem",
			tlsOn:   true,
			wantErr: "CORVUS_ADMIN_KEY",
		},
		{
			name:    "TLS enabled with only key",
			key:     "/custom/key.pem",
			tlsOn:   true,
			wantErr: "CORVUS_ADMIN_CERT",
		},
		{
			name:  "TLS disabled without custom paths",
			tlsOn: false,
		},
		{
			name:  "TLS disabled with custom certificate",
			cert:  "/custom/cert.pem",
			tlsOn: false,
		},
		{
			name:  "TLS disabled with custom key",
			key:   "/custom/key.pem",
			tlsOn: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cert, key, err := adminCertPaths(
				tt.cert, tt.key, defaultDir, tt.tlsOn,
			)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want error containing %q", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if cert != tt.wantCert {
				t.Errorf("cert = %q, want %q", cert, tt.wantCert)
			}

			if key != tt.wantKey {
				t.Errorf("key = %q, want %q", key, tt.wantKey)
			}
		})
	}
}

func TestAdminCertPathsWarnings(t *testing.T) {
	tests := []struct {
		name     string
		cert     string
		key      string
		wantWarn []string
	}{
		{
			name:     "certificate warning",
			cert:     "/custom/cert.pem",
			wantWarn: []string{"CORVUS_ADMIN_CERT is ignored"},
		},
		{
			name:     "key warning",
			key:      "/custom/key.pem",
			wantWarn: []string{"CORVUS_ADMIN_KEY is ignored"},
		},
		{
			name: "both warnings",
			cert: "/custom/cert.pem",
			key:  "/custom/key.pem",
			wantWarn: []string{
				"CORVUS_ADMIN_CERT is ignored",
				"CORVUS_ADMIN_KEY is ignored",
			},
		},
		{
			name: "no warning",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })

			_, _, err := adminCertPaths(tt.cert, tt.key, "/data/default", false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			for _, want := range tt.wantWarn {
				if !strings.Contains(out.String(), want) {
					t.Errorf("warning output %q does not contain %q", out.String(), want)
				}
			}

			if len(tt.wantWarn) == 0 && out.Len() != 0 {
				t.Errorf("unexpected warning: %q", out.String())
			}
		})
	}
}
