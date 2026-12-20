package acme

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"regexp"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/providers/dns/gcloud"
	"golang.org/x/oauth2/google"
)

// Google Cloud DNS (#1030) with a service account key. certbot-dns-google takes the
// key as a file path (dns_google_credentials); NPM keeps the key JSON itself. Both are
// accepted: a path becomes a file reference (read at issuance), pasted JSON is stored
// sealed like any other secret. Errors never quote the key or any part of it.

const googleDNSScope = "https://www.googleapis.com/auth/ndev.clouddns.readwrite"

var googleProject = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

var googleEntry = Provider{ID: "google", Name: "Google Cloud DNS",
	Template: tmpl("# Service account key JSON (paste it, or: dns_google_credentials=file:/run/secrets/gcp-dns.json)",
		"dns_google_credentials={",
		`  "type": "service_account",`,
		`  "project_id": "my-project",`,
		`  "private_key": "TOKEN",`,
		`  "client_email": "acme-dns@my-project.iam.gserviceaccount.com"`,
		"}",
		"# optional: dns_google_project=   (default: project_id from the key)"),
	oneOf:    [][]string{{"dns_google_credentials"}},
	optional: []string{"dns_google_project"},
	pathKeys: []string{"dns_google_credentials"},
	jsonKey:  "dns_google_credentials",
	check: func(v map[string]string) error {
		_, err := googleKey(v)
		return err
	},
	build: func(v map[string]string) (challenge.Provider, error) {
		project, err := googleKey(v)
		if err != nil {
			return nil, err
		}
		jwt, err := google.JWTConfigFromJSON([]byte(v["dns_google_credentials"]), googleDNSScope)
		if err != nil {
			return nil, errors.New("dns_google_credentials: the service account key can't be read")
		}
		cfg := gcloud.NewDefaultConfig()
		// the project and zone come from the credentials only, never from GCE_* variables
		cfg.Project, cfg.ZoneID, cfg.ImpersonateServiceAccount = project, "", ""
		cfg.HTTPClient = jwt.Client(context.Background())
		atLeast(&cfg.PropagationTimeout)
		return gcloud.NewDNSProviderConfig(cfg)
	},
}

// googleKey checks the service account key and returns the project to use.
func googleKey(v map[string]string) (string, error) {
	var key struct {
		Type        string `json:"type"`
		ProjectID   string `json:"project_id"`
		PrivateKey  string `json:"private_key"`
		ClientEmail string `json:"client_email"`
	}
	if err := json.Unmarshal([]byte(v["dns_google_credentials"]), &key); err != nil {
		return "", errors.New("dns_google_credentials is not a service account key in JSON (IAM · Service accounts · Keys · Add key · JSON)")
	}
	if key.Type != "service_account" {
		return "", errors.New(`dns_google_credentials is not a service account key ("type": "service_account")`)
	}
	if key.ClientEmail == "" {
		return "", errors.New("dns_google_credentials has no client_email")
	}
	block, _ := pem.Decode([]byte(key.PrivateKey))
	if block == nil {
		return "", errors.New("dns_google_credentials has no private_key in PEM format")
	}
	if _, err := x509.ParsePKCS8PrivateKey(block.Bytes); err != nil {
		return "", errors.New("dns_google_credentials has a private_key that is not a PKCS #8 private key")
	}
	project := key.ProjectID
	if p := v["dns_google_project"]; p != "" {
		project = p
	}
	if project == "" {
		return "", errors.New("dns_google_credentials has no project_id; set dns_google_project")
	}
	if !googleProject.MatchString(project) {
		return "", errors.New("the Google Cloud project ID must be 6-30 lower-case letters, digits and hyphens (dns_google_project)")
	}
	return project, nil
}
