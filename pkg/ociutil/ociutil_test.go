package ociutil

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/oracle/oci-go-sdk/v65/common/auth"
)

const testConfig = `[DEFAULT]
user=ocid1.user.oc1..default
fingerprint=aa:bb
tenancy=ocid1.tenancy.oc1..default
region=eu-frankfurt-1
key_file=/unused.pem

[EUSC]
user=ocid1.user.oc19..eusc
fingerprint=cc:dd
tenancy=ocid1.tenancy.oc19..eusc
region=eu-frankfurt-2
key_file=/unused.pem
`

// writeConfig writes testConfig to ~/.oci/config of a temporary home directory.
func writeConfig(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, ".oci", "config")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(testConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("OCI_CONFIG_FILE", "")
	t.Setenv(auth.ResourcePrincipalVersionEnvVar, "")
	return path
}

func TestNewConfigProviderProfile(t *testing.T) {
	tests := []struct {
		name, profile, want string
		configFileEnv       bool
	}{
		{"no profile with OCI_CONFIG_FILE", "", "ocid1.tenancy.oc1..default", true},
		{"named profile", "EUSC", "ocid1.tenancy.oc19..eusc", false},
		{"named profile with OCI_CONFIG_FILE", "EUSC", "ocid1.tenancy.oc19..eusc", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t)
			if tt.configFileEnv {
				t.Setenv("HOME", t.TempDir())
				t.Setenv("OCI_CONFIG_FILE", path)
			}
			provider, err := newConfigProvider(tt.profile)
			if err != nil {
				t.Fatal(err)
			}
			got, err := provider.TenancyOCID()
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("tenancy = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewConfigProviderMissingProfile(t *testing.T) {
	writeConfig(t)
	provider, err := newConfigProvider("MISSING")
	if err != nil {
		return
	}
	if got, err := provider.TenancyOCID(); err == nil {
		t.Errorf("tenancy = %q, want an error for a profile the config lacks", got)
	}
}
