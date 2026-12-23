package clientmock

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/meshcloud/meshstack-cli/client"
	"github.com/meshcloud/meshstack-cli/client/http"
	"github.com/meshcloud/meshstack-cli/client/types/hal"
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

	return m.answer(*stored, new("secret-"+uuid.NewString())), nil
}

func (m MeshApiKeyClient) Read(_ context.Context, uuid string) (*client.MeshApiKey, error) {
	if apiKey, ok := m.Store.Get(uuid); ok {
		return new(m.answer(*apiKey, nil)), nil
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

	var clientSecret *string
	if expiresAtChanged {
		clientSecret = new("rotated-secret-" + uuid)
	}
	return m.answer(*existing, clientSecret), nil
}

func (m MeshApiKeyClient) Delete(_ context.Context, uuid string) error {
	m.Store.Delete(uuid)
	return nil
}

func (m MeshApiKeyClient) answer(apiKey client.MeshApiKey, clientSecret *string) client.MeshApiKey {
	apiKeyUuid := *apiKey.Metadata.Uuid
	apiKey.Status = &client.MeshApiKeyStatus{ClientId: apiKeyUuid, ClientSecret: clientSecret}
	apiKey.Links = nil
	if apiKey.Spec.ExpiresAt != nil {
		expiryDate, err := time.Parse(time.DateOnly, *apiKey.Spec.ExpiresAt)
		if err != nil {
			panic(err)
		}
		expiresAt := expiryDate.AddDate(0, 0, 1)
		apiKey.Status.ExpiresAt = expiresAt
		if time.Now().After(expiresAt) {
			return apiKey
		}
	}
	apiKey.Links = hal.Links{"rotateSecret": hal.NewLink(apiKeyUuid, m.rotateSecret)}
	return apiKey
}

func (m MeshApiKeyClient) rotateSecret(_ context.Context, _, apiKeyUuid string, _ ...http.RequestOption) (io.ReadCloser, error) {
	apiKey, ok := m.Store.Get(apiKeyUuid)
	if !ok {
		return nil, fmt.Errorf("api key not found: %s", apiKeyUuid)
	}
	data, err := json.Marshal(m.answer(*apiKey, new("rotated-secret-"+uuid.NewString())), wireCompatibility)
	return io.NopCloser(bytes.NewReader(data)), err
}
