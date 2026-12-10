package clientmock

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/meshcloud/meshstack-cli/client"
	clientTypes "github.com/meshcloud/meshstack-cli/client/types"
	"github.com/meshcloud/meshstack-cli/client/types/enum"
)

type MeshMailboxClient struct {
	client.MeshMailboxClient

	Store *Store[client.MeshMailbox]
}

var mailboxPlatformTopics = enum.Of(
	client.MeshMailboxTopicNewTenant,
	client.MeshMailboxTopicTenantMarkedForDeletion,
	client.MeshMailboxTopicReplicationFailed,
	client.MeshMailboxTopicQuotaRequest,
	client.MeshMailboxTopicPlatformOperations,
)

func backendMailboxSpec(spec client.MeshMailboxSpec) (client.MeshMailboxSpec, error) {
	if len(spec.Topics) == 0 {
		return spec, errors.New("a mailbox needs at least one topic")
	}
	isAboutPlatforms := slices.ContainsFunc(spec.Topics, func(topic enum.Entry[client.MeshMailboxTopic]) bool {
		return slices.Contains(mailboxPlatformTopics, topic)
	})
	switch {
	case isAboutPlatforms && len(spec.PlatformRefs) == 0:
		return spec, errors.New("a mailbox with a topic about platforms needs at least one platform ref")
	case !isAboutPlatforms && len(spec.PlatformRefs) > 0:
		return spec, errors.New("a mailbox without a topic about platforms must not have platform refs")
	}
	if spec.PlatformRefs == nil {
		spec.PlatformRefs = clientTypes.Set[client.MeshMailboxPlatformRef]{}
	}
	return spec, nil
}

func (m MeshMailboxClient) Create(_ context.Context, mailbox client.MeshMailbox) (client.MeshMailbox, error) {
	if mailbox.Metadata.Uuid != nil {
		return client.MeshMailbox{}, errors.New("mailbox uuid must not be set on create")
	}
	spec, err := backendMailboxSpec(mailbox.Spec)
	if err != nil {
		return client.MeshMailbox{}, err
	}
	created := &client.MeshMailbox{
		Metadata: client.MeshMailboxMetadata{Uuid: new(uuid.NewString())},
		Spec:     spec,
		Status: &client.MeshMailboxStatus{Lifecycle: client.MeshLifecycle{
			State:   client.MeshLifecycleStateActive,
			Created: client.MeshLifecycleTransition{Timestamp: time.Now()},
		}},
	}
	m.Store.Set(*created.Metadata.Uuid, created)
	return *created, nil
}

func (m MeshMailboxClient) Read(_ context.Context, uuid string) (*client.MeshMailbox, error) {
	if mailbox, ok := m.Store.Get(uuid); ok {
		return mailbox, nil
	}
	return nil, nil
}

func (m MeshMailboxClient) List(_ context.Context, filter client.MeshMailboxFilter, _ ...client.ListOption) ([]client.MeshMailbox, error) {
	var result []client.MeshMailbox
	for _, mailbox := range m.Store.Values() {
		hasTopic := len(filter.Topic) == 0 || slices.ContainsFunc(filter.Topic, func(topic enum.Entry[client.MeshMailboxTopic]) bool {
			return slices.Contains(mailbox.Spec.Topics, topic)
		})
		if hasTopic && (filter.Email == nil || mailbox.Spec.Email == *filter.Email) {
			result = append(result, *mailbox)
		}
	}
	return result, nil
}

func (m MeshMailboxClient) Update(_ context.Context, mailbox client.MeshMailbox) (client.MeshMailbox, error) {
	if mailbox.Metadata.Uuid == nil {
		return client.MeshMailbox{}, errors.New("mailbox uuid is required for update")
	}
	existing, ok := m.Store.Get(*mailbox.Metadata.Uuid)
	if !ok {
		return client.MeshMailbox{}, fmt.Errorf("mailbox not found: %s", *mailbox.Metadata.Uuid)
	}
	spec, err := backendMailboxSpec(mailbox.Spec)
	if err != nil {
		return client.MeshMailbox{}, err
	}
	existing.Spec = spec
	return *existing, nil
}

func (m MeshMailboxClient) Delete(_ context.Context, uuid string) error {
	m.Store.Delete(uuid)
	return nil
}
