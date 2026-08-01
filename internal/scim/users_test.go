package scim_test

import (
	"context"
	"testing"

	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/scim"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type memUsers struct {
	byID map[string]catalog.OrgUser
}

func (m *memUsers) ListOrgUsers(context.Context, string) ([]catalog.OrgUser, error) {
	out := make([]catalog.OrgUser, 0, len(m.byID))
	for _, u := range m.byID {
		out = append(out, u)
	}
	return out, nil
}

func (m *memUsers) GetOrgUser(_ context.Context, _, id string) (catalog.OrgUser, error) {
	u, ok := m.byID[id]
	if !ok {
		return catalog.OrgUser{}, apperr.NotFound("user")
	}
	return u, nil
}

func (m *memUsers) CreateOrgUser(_ context.Context, tenantID string, u catalog.OrgUser) (catalog.OrgUser, error) {
	if m.byID == nil {
		m.byID = map[string]catalog.OrgUser{}
	}
	u.ID = "usr_1"
	u.TenantID = tenantID
	m.byID[u.ID] = u
	return u, nil
}

func (m *memUsers) UpdateOrgUser(_ context.Context, tenantID string, u catalog.OrgUser) (catalog.OrgUser, error) {
	u.TenantID = tenantID
	m.byID[u.ID] = u
	return u, nil
}

func TestSCIMCreateAndDeactivate(t *testing.T) {
	store := &memUsers{}
	svc := &scim.Service{Users: store}
	raw := []byte(`{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":"new@atlas.ma","displayName":"New User"}`)
	body, err := scim.DecodeCreateUser(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !body.Active {
		t.Fatal("active should default true")
	}
	created, err := svc.CreateUser(context.Background(), "org", body)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.UserName != "new@atlas.ma" {
		t.Fatalf("%+v", created)
	}
	if err := svc.DeleteUser(context.Background(), "org", created.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetUser(context.Background(), "org", created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Active {
		t.Fatal("expected deactivated")
	}
}
