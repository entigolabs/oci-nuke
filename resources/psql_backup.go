package resources

import (
	"context"

	"github.com/ekristen/libnuke/pkg/registry"
	"github.com/ekristen/libnuke/pkg/resource"
	"github.com/ekristen/libnuke/pkg/types"
	"github.com/oracle/oci-go-sdk/v65/psql"

	"github.com/entigolabs/oci-nuke/pkg/nuke"
)

const PsqlBackupResource = "OCIPsqlBackup"

// A DB system's daily scheduled backup stays ACTIVE after the DB system is deleted. Backups
// depend on the DB systems so that one still running cannot add a backup after this lister
// has run. Point-in-time (PITR) backups are skipped: the service manages them and rejects
// DeleteBackup ("PITR backups are service managed"). Each carries its own retention period.
func init() {
	registry.Register(&registry.Registration{
		Name:      PsqlBackupResource,
		Scope:     nuke.Compartment,
		Resource:  &PsqlBackup{},
		Lister:    &PsqlBackupLister{},
		DependsOn: []string{PsqlDbSystemResource},
	})
}

type PsqlBackupLister struct{}

func (l *PsqlBackupLister) List(ctx context.Context, o interface{}) ([]resource.Resource, error) {
	opts := o.(*nuke.ListerOpts)
	client, err := psqlClient(opts)
	if err != nil {
		return nil, err
	}

	var resources []resource.Resource
	page := ""
	for {
		resp, err := client.ListBackups(ctx, psql.ListBackupsRequest{
			CompartmentId: &opts.CompartmentID,
			Page:          strPtrOrNil(page),
		})
		if err != nil {
			return nil, err
		}
		for _, b := range resp.Items {
			switch b.LifecycleState {
			case psql.BackupLifecycleStateDeleted, psql.BackupLifecycleStateDeleting:
				continue
			}
			if b.SourceType == psql.BackupSourceTypePitr {
				continue
			}
			resources = append(resources, &PsqlBackup{client: client, ID: b.Id, Name: b.DisplayName})
		}
		if resp.OpcNextPage == nil {
			break
		}
		page = *resp.OpcNextPage
	}
	return resources, nil
}

type PsqlBackup struct {
	client psql.PostgresqlClient
	ID     *string
	Name   *string
}

func (r *PsqlBackup) Remove(ctx context.Context) error {
	_, err := r.client.DeleteBackup(ctx, psql.DeleteBackupRequest{BackupId: r.ID})
	if isNotFound(err) {
		return nil
	}
	return err
}

func (r *PsqlBackup) Properties() types.Properties {
	return types.NewPropertiesFromStruct(r)
}

func (r *PsqlBackup) String() string {
	if r.Name != nil {
		return *r.Name
	}
	return *r.ID
}
