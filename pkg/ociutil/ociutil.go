// Package ociutil resolves OCI credentials and account context, mirroring how the
// entigo-infralib-agent and the oci CLI do it: the named profile when one is given, resource
// principal when running inside an OCI Container Instance, then the file OCI_CONFIG_FILE
// names, otherwise the SDK default chain (~/.oci/config, or config env vars).
package ociutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	ocicommon "github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/common/auth"
	"github.com/oracle/oci-go-sdk/v65/identity"
)

// OCI holds resolved account context shared by every resource type.
type OCI struct {
	Provider      ocicommon.ConfigurationProvider
	Region        string
	CompartmentID string
	TenancyID     string
	// UserID is empty when authenticating via resource principal - there's no OCI
	// user in that case, so user-scoped resources (customer secret keys) are skipped.
	UserID string
}

func newConfigProvider(profile string) (ocicommon.ConfigurationProvider, error) {
	if profile != "" {
		return profileConfigProvider(profile)
	}
	if os.Getenv(auth.ResourcePrincipalVersionEnvVar) != "" {
		return auth.ResourcePrincipalConfigurationProvider()
	}
	if path := os.Getenv("OCI_CONFIG_FILE"); path != "" {
		return ocicommon.ConfigurationProviderFromFile(path, "")
	}
	return ocicommon.DefaultConfigProvider(), nil
}

// profileConfigProvider reads only the named profile. The SDK's CustomProfileConfigProvider
// falls back to DEFAULT when the profile is missing, which could select another tenancy.
func profileConfigProvider(profile string) (ocicommon.ConfigurationProvider, error) {
	path := os.Getenv("OCI_CONFIG_FILE")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to find the home directory: %w", err)
		}
		path = filepath.Join(home, ".oci", "config")
	}
	return ocicommon.ConfigurationProviderFromFileWithProfile(path, profile, "")
}

// New resolves credentials and validates the compartment exists and is reachable. An empty
// profile uses the default credential chain.
func New(ctx context.Context, region, compartmentID, profile string) (*OCI, error) {
	if compartmentID == "" {
		return nil, fmt.Errorf("compartment id must be set")
	}

	provider, err := newConfigProvider(profile)
	if err != nil {
		return nil, fmt.Errorf("failed to build OCI configuration provider: %w", err)
	}

	tenancyID, err := provider.TenancyOCID()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve tenancy OCID: %w", err)
	}

	// UserOCID is absent under resource principal auth - not an error, just means
	// user-scoped resource types will skip themselves.
	userID, _ := provider.UserOCID()

	o := &OCI{
		Provider:      provider,
		Region:        region,
		CompartmentID: compartmentID,
		TenancyID:     tenancyID,
		UserID:        userID,
	}

	client, err := identity.NewIdentityClientWithConfigurationProvider(provider)
	if err != nil {
		return nil, fmt.Errorf("failed to build identity client: %w", err)
	}
	if region != "" {
		client.SetRegion(region)
	}
	if _, err := client.GetCompartment(ctx, identity.GetCompartmentRequest{CompartmentId: &compartmentID}); err != nil {
		return nil, fmt.Errorf("failed to look up compartment %s: %w", compartmentID, err)
	}

	return o, nil
}
