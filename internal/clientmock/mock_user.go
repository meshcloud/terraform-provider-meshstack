package clientmock

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/meshcloud/meshstack-cli/client"
)

type MeshUserClient struct {
	client.MeshUserClient

	Store *Store[client.MeshUser]
}

func (m MeshUserClient) Read(_ context.Context, username string) (*client.MeshUser, error) {
	user, _ := m.Store.Get(username)
	return user, nil
}

func (m MeshUserClient) List(_ context.Context, filter client.MeshUserFilter, _ ...client.ListOption) ([]client.MeshUser, error) {
	var result []client.MeshUser
	for _, username := range m.Store.SortedKeys() {
		user, _ := m.Store.Get(username)
		if matchesUserFilter(*user, filter) {
			result = append(result, *user)
		}
	}
	return result, nil
}

func matchesUserFilter(user client.MeshUser, filter client.MeshUserFilter) bool {
	return (filter.Uuid == "" || user.Metadata.Uuid == filter.Uuid) &&
		(filter.Username == "" || user.Metadata.Name == filter.Username) &&
		(filter.Email == "" || user.Spec.Email == filter.Email) &&
		(filter.Euid == "" || user.Spec.Euid != nil && *user.Spec.Euid == filter.Euid)
}

const SeededUsername = "customer@meshcloud.io"

func seededUser() *client.MeshUser {
	return &client.MeshUser{
		Metadata: client.MeshUserMetadata{Name: SeededUsername, Uuid: "5f0c1a64-8a3e-4f43-9d2a-0d3b7f1c2e9a"},
		Spec:     client.MeshUserSpec{Email: SeededUsername, FirstName: "Customer", LastName: "Meshcloud", Tags: map[string][]string{}},
		Status:   client.MeshUserStatus{Lifecycle: client.MeshUserLifecycle{State: "ACTIVE"}},
	}
}

func (m MeshUserClient) Create(_ context.Context, user client.MeshUser) (client.MeshUser, error) {
	if existing, _ := m.Store.Get(user.Metadata.Name); existing != nil {
		return client.MeshUser{}, fmt.Errorf("meshUser with metadata.name '%s' already exists", user.Metadata.Name)
	}
	created := client.MeshUser{
		Metadata: client.MeshUserMetadata{Name: user.Metadata.Name, Uuid: uuid.NewString()},
		Spec:     user.Spec,
		Status:   client.MeshUserStatus{Lifecycle: client.MeshUserLifecycle{State: "ACTIVE"}},
	}
	created.Spec.Tags = copyTags(user.Spec.Tags)
	m.Store.Set(created.Metadata.Name, &created)
	return created, nil
}

func (m MeshUserClient) Update(_ context.Context, user client.MeshUser) (client.MeshUser, error) {
	existing, _ := m.Store.Get(user.Metadata.Name)
	if existing == nil {
		return client.MeshUser{}, fmt.Errorf("user not found: %s", user.Metadata.Name)
	}
	existing.Spec = user.Spec
	existing.Spec.Tags = copyTags(user.Spec.Tags)
	return *existing, nil
}

func (m MeshUserClient) Delete(_ context.Context, username string) error {
	m.Store.Delete(username)
	return nil
}
