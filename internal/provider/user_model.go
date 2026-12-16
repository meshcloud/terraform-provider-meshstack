package provider

import (
	"github.com/meshcloud/meshstack-cli/client"
)

type userModel struct {
	Ref      client.NamedRef         `tfsdk:"ref"`
	Metadata client.MeshUserMetadata `tfsdk:"metadata"`
	Spec     client.MeshUserSpec     `tfsdk:"spec"`
	Status   client.MeshUserStatus   `tfsdk:"status"`
}

func newUserModel(user client.MeshUser) userModel {
	return userModel{
		Ref:      client.NamedRef{Kind: client.MeshObjectKind.User, Name: user.Metadata.Name},
		Metadata: user.Metadata,
		Spec:     user.Spec,
		Status:   user.Status,
	}
}

func (m userModel) meshUser() client.MeshUser {
	spec := m.Spec
	if spec.Tags == nil {
		spec.Tags = map[string][]string{}
	}
	return client.MeshUser{
		Metadata: client.MeshUserMetadata{Name: m.Metadata.Name},
		Spec:     spec,
	}
}
