package clientmock

import (
	"context"
	"fmt"

	"github.com/meshcloud/meshstack-cli/client"
)

type MeshLandingZoneClient struct {
	client.MeshLandingZoneClient

	Store *Store[client.MeshLandingZone]
}

func (m MeshLandingZoneClient) Read(_ context.Context, name string) (*client.MeshLandingZone, error) {
	v, _ := m.Store.Get(name)
	return copyLandingZone(v), nil
}

// List applies only the plain attribute filters from the query; it does not simulate marketplace
// visibility or permissions. The mock stores the landing zone's platform as a uuid ref, so
// platform_uuid filters against that ref uuid.
func (m MeshLandingZoneClient) List(_ context.Context, query client.MeshLandingZoneFilter, _ ...client.ListOption) ([]client.MeshLandingZone, error) {
	var result []client.MeshLandingZone
	for _, landingZone := range m.Store.Values() {
		if query.PlatformUuid != nil && landingZone.Spec.PlatformRef.Uuid != *query.PlatformUuid {
			continue
		}
		if query.Identifier != nil && landingZone.Metadata.Name != *query.Identifier {
			continue
		}
		if query.DisplayName != nil && landingZone.Spec.DisplayName != *query.DisplayName {
			continue
		}
		if query.Restricted != nil && landingZone.Status.Restricted != *query.Restricted {
			continue
		}
		if query.OwnedByWorkspace != nil && landingZone.Metadata.OwnedByWorkspace != *query.OwnedByWorkspace {
			continue
		}
		result = append(result, *copyLandingZone(landingZone))
	}
	return result, nil
}

func (m MeshLandingZoneClient) Create(_ context.Context, landingZone client.MeshLandingZone) (client.MeshLandingZone, error) {
	created := &client.MeshLandingZone{
		Metadata: landingZone.Metadata,
		Spec:     landingZone.Spec,
		Status: client.MeshLandingZoneStatus{
			Lifecycle:  client.MeshLandingZoneLifecycle{State: client.MeshLifecycleStateActive.String()},
			Restricted: landingZone.Spec.Restricted,
		},
	}
	created.Metadata.Tags = copyTags(landingZone.Metadata.Tags)
	m.Store.Set(landingZone.Metadata.Name, created)
	return *copyLandingZone(created), nil
}

func (m MeshLandingZoneClient) Update(_ context.Context, landingZone client.MeshLandingZone) (client.MeshLandingZone, error) {
	name := landingZone.Metadata.Name
	existing, _ := m.Store.Get(name)
	if existing == nil {
		return client.MeshLandingZone{}, fmt.Errorf("landing zone not found: %s", name)
	}

	existing.Metadata = landingZone.Metadata
	existing.Spec = landingZone.Spec
	existing.Metadata.Tags = copyTags(landingZone.Metadata.Tags)
	existing.Status.Restricted = landingZone.Spec.Restricted
	return *copyLandingZone(existing), nil
}

func (m MeshLandingZoneClient) Delete(_ context.Context, name string) error {
	m.Store.Delete(name)
	return nil
}

func copyLandingZone(landingZone *client.MeshLandingZone) *client.MeshLandingZone {
	if landingZone == nil {
		return nil
	}
	copied := *landingZone
	copied.Metadata.Tags = copyTags(landingZone.Metadata.Tags)
	return &copied
}
