package clientmock

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/meshcloud/meshstack-cli/client"
	clientTypes "github.com/meshcloud/meshstack-cli/client/types"
	"github.com/meshcloud/meshstack-cli/client/types/xurl"

	reflectwalk "github.com/meshcloud/terraform-provider-meshstack/internal/util/reflect"
)

type Client struct {
	ApiKey                         MeshApiKeyClient
	BuildingBlockRun               MeshBuildingBlockRunClient
	BuildingBlockDefinition        meshBuildingBlockDefinitionClient
	BuildingBlockDefinitionVersion meshBuildingBlockDefinitionVersionClient
	BuildingBlockRunner            MeshBuildingBlockRunnerClient
	BuildingBlockV2                MeshBuildingBlockV2Client
	Integration                    MeshIntegrationClient
	LandingZone                    MeshLandingZoneClient
	Location                       MeshLocationClient
	Mailbox                        MeshMailboxClient
	MeshInfo                       MeshInfoClient
	PaymentMethod                  MeshPaymentMethodClient
	Platform                       MeshPlatformClient
	PlatformType                   MeshPlatformTypeClient
	Project                        MeshProjectClient
	ProjectGroupBinding            MeshProjectGroupBindingClient
	ProjectUserBinding             MeshProjectUserBindingClient
	ServiceInstance                MeshServiceInstanceClient
	TagDefinition                  MeshTagDefinitionClient
	Tenant                         MeshTenantClient
	User                           MeshUserClient
	Workspace                      MeshWorkspaceClient
	WorkspaceGroupBinding          MeshWorkspaceGroupBindingClient
	WorkspaceUserBinding           MeshWorkspaceUserBindingClient
	WorkspaceUserGroup             MeshWorkspaceUserGroupClient
}

func (c *Client) AsClient() client.Client {
	return client.Client{
		Endpoint:                       xurl.MustParsef("http://localhost:8080"),
		ApiKey:                         c.ApiKey,
		BuildingBlockRun:               c.BuildingBlockRun,
		BuildingBlockDefinition:        c.BuildingBlockDefinition,
		BuildingBlockDefinitionVersion: c.BuildingBlockDefinitionVersion,
		BuildingBlockRunner:            c.BuildingBlockRunner,
		BuildingBlockV2:                c.BuildingBlockV2,
		Integration:                    c.Integration,
		LandingZone:                    c.LandingZone,
		Location:                       c.Location,
		Mailbox:                        c.Mailbox,
		MeshInfo:                       c.MeshInfo,
		PaymentMethod:                  c.PaymentMethod,
		Platform:                       c.Platform,
		PlatformType:                   c.PlatformType,
		Project:                        c.Project,
		ProjectGroupBinding:            c.ProjectGroupBinding,
		ProjectUserBinding:             c.ProjectUserBinding,
		ServiceInstance:                c.ServiceInstance,
		TagDefinition:                  c.TagDefinition,
		Tenant:                         c.Tenant,
		User:                           c.User,
		Workspace:                      c.Workspace,
		WorkspaceGroupBinding:          c.WorkspaceGroupBinding,
		WorkspaceUserBinding:           c.WorkspaceUserBinding,
		WorkspaceUserGroup:             c.WorkspaceUserGroup,
	}
}

func NewMock() Client {
	bbdVersionStore := NewStore[client.MeshBuildingBlockDefinitionVersion]()
	buildingBlockRunStore := NewStore[client.MeshBuildingBlockRun]()
	buildingBlockRunLogStore := NewStore[client.MeshBuildingBlockRunLogs]()
	buildingBlockStore := NewStore[client.MeshBuildingBlockV2]()
	tenantStore := NewStore[client.MeshTenant]()
	// Shared with the tenant client so a tenant create can resolve its landing zone's default quotas.
	landingZoneStore := NewStore[client.MeshLandingZone]()
	platformStore := NewStore[client.MeshPlatform]()
	// Shared with the runner client so a definition can resolve the workload identity federation of the
	// runner its latest version references, as the backend does.
	buildingBlockRunnerStore := NewStore[client.MeshBuildingBlockRunner]()
	buildingBlockRunnerStore.Set(SharedBuildingBlockRunnerUuid, sharedBuildingBlockRunner())
	userStore := NewStore[client.MeshUser]()
	userStore.Set(SeededUsername, seededUser())
	return Client{
		ApiKey:                         MeshApiKeyClient{Store: NewStore[client.MeshApiKey]()},
		BuildingBlockRun:               MeshBuildingBlockRunClient{Store: buildingBlockRunStore, LogStore: buildingBlockRunLogStore},
		BuildingBlockDefinition:        meshBuildingBlockDefinitionClient{Store: NewStore[client.MeshBuildingBlockDefinition](), StoreVersion: bbdVersionStore, StoreRunner: buildingBlockRunnerStore},
		BuildingBlockDefinitionVersion: meshBuildingBlockDefinitionVersionClient{Store: bbdVersionStore, StoreRunner: buildingBlockRunnerStore},
		BuildingBlockRunner:            MeshBuildingBlockRunnerClient{Store: buildingBlockRunnerStore},
		BuildingBlockV2:                MeshBuildingBlockV2Client{Store: buildingBlockStore, BbdVersionStore: bbdVersionStore},
		Integration:                    MeshIntegrationClient{Store: NewStore[client.MeshIntegration]()},
		LandingZone:                    MeshLandingZoneClient{Store: landingZoneStore},
		Location:                       MeshLocationClient{Store: NewStore[client.MeshLocation]()},
		Mailbox:                        MeshMailboxClient{Store: NewStore[client.MeshMailbox]()},
		MeshInfo:                       MeshInfoClient{},
		PaymentMethod:                  MeshPaymentMethodClient{Store: NewStore[client.MeshPaymentMethod]()},
		Platform:                       MeshPlatformClient{Store: platformStore},
		PlatformType:                   MeshPlatformTypeClient{Store: NewStore[client.MeshPlatformType]()},
		Project:                        MeshProjectClient{Store: NewStore[client.MeshProject]()},
		ProjectGroupBinding:            MeshProjectGroupBindingClient{Store: NewStore[client.MeshProjectGroupBinding]()},
		ProjectUserBinding:             MeshProjectUserBindingClient{Store: NewStore[client.MeshProjectUserBinding]()},
		ServiceInstance:                MeshServiceInstanceClient{Store: NewStore[client.MeshServiceInstance]()},
		TagDefinition:                  MeshTagDefinitionClient{Store: NewStore[client.MeshTagDefinition]()},
		Tenant:                         MeshTenantClient{Store: tenantStore, LandingZoneStore: landingZoneStore, PlatformStore: platformStore},
		User:                           MeshUserClient{Store: userStore},
		Workspace:                      MeshWorkspaceClient{Store: NewStore[client.MeshWorkspace]()},
		WorkspaceGroupBinding:          MeshWorkspaceGroupBindingClient{Store: NewStore[client.MeshWorkspaceGroupBinding]()},
		WorkspaceUserBinding:           MeshWorkspaceUserBindingClient{Store: NewStore[client.MeshWorkspaceUserBinding]()},
		WorkspaceUserGroup:             MeshWorkspaceUserGroupClient{Store: NewStore[client.MeshWorkspaceUserGroup](), UserStore: userStore},
	}
}

// Store is a concurrency-safe key-value store for mock client data.
// Always use NewStore to create instances; pass *Store to mock client structs.
type Store[M any] struct {
	mu   sync.RWMutex
	data map[string]*M
}

func NewStore[M any]() *Store[M] {
	return &Store[M]{data: make(map[string]*M)}
}

func (s *Store[M]) Get(key string) (*M, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[key]
	return v, ok
}

func (s *Store[M]) Set(key string, val *M) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = val
}

func (s *Store[M]) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
}

// Values returns a snapshot of all stored values.
func (s *Store[M]) Values() []*M {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*M, 0, len(s.data))
	for _, v := range s.data {
		result = append(result, v)
	}
	return result
}

func (s *Store[M]) SortedKeys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.SortedFunc(maps.Keys(s.data), strings.Compare)
}

// backendSecretBehavior mocks backend behavior in the sense that it consumes the plaintext secret and returns a hash of the secret only.
func backendSecretBehavior[T any](allowSecretHashOnlyOnCreate bool, dto, existingDto *T) {
	walkSecrets(dto, existingDto, func(_ reflectwalk.WalkPath, secret, existingSecret *clientTypes.Secret) {
		if secret != nil && secret.Plaintext != nil && *secret.Plaintext != "" {
			secret.Hash = new(fmt.Sprintf("sha256:%s", *secret.Plaintext))
			secret.Plaintext = nil
		} else if existingSecret != nil {
			switch {
			case existingSecret.Plaintext != nil:
				panic("found plaintext in existing secret, only hash should be known")
			case existingSecret.Hash == nil:
				panic("no hash found in existing secret")
			case secret == nil || secret.Hash == nil:
				panic("existing secret present, but no known hash provided for check")
			case *existingSecret.Hash != *secret.Hash:
				panic("mismatching hash for existing secret")
			}
		} else if !allowSecretHashOnlyOnCreate || secret == nil || secret.Hash == nil || *secret.Hash == "" {
			panic("inconsistent create or update of secret in mock client (empty plaintext provided?)")
		}
	})
}

// rejectSecretHashes mirrors meshStack's MeshBuildingBlockDefinitionVersionMapper: a write that cannot
// reuse the stored ciphertext has to carry every secret as plaintext, and one that carries a hash instead
// is answered with a 400. Unlike backendSecretBehavior's panics - which flag an inconsistent mock - this is
// a rejection the provider is expected to surface, so it returns the error rather than panicking.
func rejectSecretHashes[T any](dto *T) (rejected error) {
	walkSecrets[T](dto, nil, func(path reflectwalk.WalkPath, secret, _ *clientTypes.Secret) {
		if rejected == nil && secret != nil && secret.Hash != nil {
			rejected = fmt.Errorf("secret at %q must not contain a hash value", path)
		}
	})
	return
}

// walkSecrets visits every secret in dto together with its counterpart in existingDto (nil where there is
// none), so all of the mock's secret rules traverse a DTO the same way.
func walkSecrets[T any](dto, existingDto *T, visit func(path reflectwalk.WalkPath, secret, existingSecret *clientTypes.Secret)) {
	secretType := reflect.TypeFor[clientTypes.Secret]()
	secretOrAnyType := reflect.TypeFor[clientTypes.SecretOrAny]()
	if err := reflectwalk.Walk(reflect.ValueOf(dto), func(path reflectwalk.WalkPath, v reflect.Value) error {
		switch {
		case !v.CanAddr():
			return nil
		case v.Type().ConvertibleTo(secretType):
			secret, _ := reflect.TypeAssert[*clientTypes.Secret](v.Addr())
			var existingSecret *clientTypes.Secret
			if existingDto != nil {
				if vExisting, err := path.TryTraverse(existingDto); err == nil {
					existingSecret, _ = reflect.TypeAssert[*clientTypes.Secret](vExisting.Addr())
				}
			}
			visit(path, secret, existingSecret)
			return path.Stop()
		case v.Type().ConvertibleTo(secretOrAnyType):
			secretOrAny, _ := reflect.TypeAssert[*clientTypes.SecretOrAny](v.Addr())
			if secretOrAny.HasX() {
				secret := &secretOrAny.X
				var existingSecret *clientTypes.Secret
				if existingDto != nil {
					if vExisting, err := path.TryTraverse(existingDto); err == nil {
						existingSecretOrAny, _ := reflect.TypeAssert[*clientTypes.SecretOrAny](vExisting.Addr())
						if existingSecretOrAny.HasX() {
							existingSecret = &existingSecretOrAny.X
						}
					}
				}
				visit(path, secret, existingSecret)
			}
			return path.Stop()
		}
		return nil
	}); err != nil {
		panic(err)
	}
}
