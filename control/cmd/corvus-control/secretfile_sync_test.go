package main

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"corvus/control/internal/secretfile"
)

// Every start-up secret read with secretEnv is one that console secrets may not reference.
func TestOwnSecretEnvsInSync(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`secretEnv\("([A-Z_]+)"`).FindAllStringSubmatch(string(src), -1) {
		if !slices.Contains(secretfile.OwnSecretEnvs, m[1]+"_FILE") {
			t.Errorf("%s_FILE is missing from secretfile.OwnSecretEnvs", m[1])
		}
	}
}
