package clientmock

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/meshcloud/meshstack-cli/client"
)

type MeshApiKeyClient struct {
	client.MeshApiKeyClient

	Store *Store[client.MeshApiKey]
}

func (m MeshApiKeyClient) Create(_ context.Context, apiKey client.MeshApiKey) (client.MeshApiKey, error) {
	apiKeyUuid := uuid.NewString()
	stored := &client.MeshApiKey{
		Metadata: client.MeshApiKeyMetadata{
			Uuid:             &apiKeyUuid,
			OwnedByWorkspace: apiKey.Metadata.OwnedByWorkspace,
		},
		Spec: apiKey.Spec,
	}

	m.Store.Set(apiKeyUuid, stored)

	created := *stored
	created.Status = withExpiry(client.MeshApiKeyStatus{ClientId: apiKeyUuid, ClientSecret: new("secret-" + uuid.NewString())}, stored.Spec)
	return created, nil
}

func (m MeshApiKeyClient) Read(_ context.Context, uuid string) (*client.MeshApiKey, error) {
	if apiKey, ok := m.Store.Get(uuid); ok {
		result := *apiKey
		result.Status = withExpiry(client.MeshApiKeyStatus{ClientId: uuid}, result.Spec)
		return &result, nil
	}
	return nil, nil
}

func (m MeshApiKeyClient) Update(_ context.Context, apiKey client.MeshApiKey) (client.MeshApiKey, error) {
	uuid := *apiKey.Metadata.Uuid
	existing, ok := m.Store.Get(uuid)
	if !ok {
		return client.MeshApiKey{}, fmt.Errorf("api key not found: %s", uuid)
	}

	expiresAtChanged := (existing.Spec.ExpiresAt == nil) != (apiKey.Spec.ExpiresAt == nil) ||
		(existing.Spec.ExpiresAt != nil && apiKey.Spec.ExpiresAt != nil && *existing.Spec.ExpiresAt != *apiKey.Spec.ExpiresAt)
	existing.Spec = apiKey.Spec

	result := *existing
	result.Status = withExpiry(client.MeshApiKeyStatus{ClientId: uuid}, result.Spec)

	if expiresAtChanged {
		// Secret is rotated when expires_at changes.
		clientSecret := "rotated-secret-" + uuid
		result.Status.ClientSecret = &clientSecret
	}

	return result, nil
}

func (m MeshApiKeyClient) Delete(_ context.Context, uuid string) error {
	m.Store.Delete(uuid)
	return nil
}

func withExpiry(status client.MeshApiKeyStatus, spec client.MeshApiKeySpec) *client.MeshApiKeyStatus {
	if spec.ExpiresAt != nil {
		expiryDate, err := time.Parse(time.DateOnly, *spec.ExpiresAt)
		if err != nil {
			panic(err)
		}
		status.ExpiresAt = expiryDate.AddDate(0, 0, 1)
	}
	return &status
}
