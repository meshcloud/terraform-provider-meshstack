package provider

import (
	"github.com/meshcloud/meshstack-cli/client"
)

type userModel struct {
	Ref      client.NamedRef       `tfsdk:"ref"`
	Metadata userMetadataModel     `tfsdk:"metadata"`
	Spec     client.MeshUserSpec   `tfsdk:"spec"`
	Status   client.MeshUserStatus `tfsdk:"status"`
}

type userMetadataModel struct {
	Name string `tfsdk:"name"`
}

func newUserModel(user client.MeshUser) userModel {
	return userModel{
		Ref:      client.NamedRef{Kind: client.MeshObjectKind.User, Name: user.Metadata.Name},
		Metadata: userMetadataModel{Name: user.Metadata.Name},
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
