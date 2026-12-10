package resources

import (
	"context"
	"fmt"
	"time"

	"github.com/ekristen/libnuke/pkg/registry"
	"github.com/ekristen/libnuke/pkg/resource"
	"github.com/ekristen/libnuke/pkg/types"
	"github.com/oracle/oci-go-sdk/v65/psql"

	"github.com/entigolabs/oci-nuke/pkg/nuke"
)

const PsqlDbSystemResource = "OCIPsqlDbSystem"

// Database with PostgreSQL DB systems are created out-of-band by Crossplane in the test
// clusters, so a cluster deleted before its test finishes orphans them. A DB system holds
// private endpoint VNICs in its subnet that PrivateIpVnicDetach cannot release ("Ephemeral IP
// can not be detached"), so its subnet, NSGs and VCN stay until the DB system is deleted.
func init() {
	registry.Register(&registry.Registration{
		Name:     PsqlDbSystemResource,
		Scope:    nuke.Compartment,
		Resource: &PsqlDbSystem{},
		Lister:   &PsqlDbSystemLister{},
	})
}

type PsqlDbSystemLister struct{}

func (l *PsqlDbSystemLister) List(ctx context.Context, o interface{}) ([]resource.Resource, error) {
	opts := o.(*nuke.ListerOpts)
	client, err := psqlClient(opts)
	if err != nil {
		return nil, err
	}

	var resources []resource.Resource
	page := ""
	for {
		resp, err := client.ListDbSystems(ctx, psql.ListDbSystemsRequest{
			CompartmentId: &opts.CompartmentID,
			Page:          strPtrOrNil(page),
		})
		if err != nil {
			return nil, err
		}
		for _, db := range resp.Items {
			switch db.LifecycleState {
			case psql.DbSystemLifecycleStateDeleted, psql.DbSystemLifecycleStateDeleting:
				continue
			}
			resources = append(resources, &PsqlDbSystem{client: client, ID: db.Id, Name: db.DisplayName})
		}
		if resp.OpcNextPage == nil {
			break
		}
		page = *resp.OpcNextPage
	}
	return resources, nil
}

type PsqlDbSystem struct {
	client psql.PostgresqlClient
	ID     *string
	Name   *string
}

// DeleteDbSystem only accepts a work request, and the private endpoint VNICs stay in the
// subnet until the DB system reaches DELETED. Waiting here keeps libnuke from moving on to
// the subnet and NSGs while those VNICs are still attached (409).
func (r *PsqlDbSystem) Remove(ctx context.Context) error {
	if _, err := r.client.DeleteDbSystem(ctx, psql.DeleteDbSystemRequest{DbSystemId: r.ID}); err != nil {
		if isNotFound(err) {
			return nil
		}
		return err
	}

	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		resp, err := r.client.GetDbSystem(ctx, psql.GetDbSystemRequest{DbSystemId: r.ID})
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if resp.LifecycleState == psql.DbSystemLifecycleStateDeleted {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(15 * time.Second):
		}
	}
	return fmt.Errorf("PostgreSQL DB system %s did not reach Deleted state within timeout", *r.ID)
}

func (r *PsqlDbSystem) Properties() types.Properties {
	return types.NewPropertiesFromStruct(r)
}

func (r *PsqlDbSystem) String() string {
	if r.Name != nil {
		return *r.Name
	}
	return *r.ID
}
