package scim

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	SchemaUser    = "urn:ietf:params:scim:schemas:core:2.0:User"
	SchemaList    = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	SchemaError   = "urn:ietf:params:scim:api:messages:2.0:Error"
)

// TokenLookup resolves org SCIM bearer tokens.
type TokenLookup interface {
	FindActiveByScimPrefix(ctx context.Context, prefix string) (tenantID, connectionID, hash string, err error)
}

// UserStore maps SCIM Users onto org_users / users.
type UserStore interface {
	ListOrgUsers(ctx context.Context, tenantID string) ([]catalog.OrgUser, error)
	CreateOrgUser(ctx context.Context, tenantID string, u catalog.OrgUser) (catalog.OrgUser, error)
	UpdateOrgUser(ctx context.Context, tenantID string, u catalog.OrgUser) (catalog.OrgUser, error)
	GetOrgUser(ctx context.Context, tenantID, id string) (catalog.OrgUser, error)
}

// Service implements SCIM 2.0 Users for a tenant.
type Service struct {
	Tokens TokenLookup
	Users  UserStore
}

// AuthenticateToken validates a scim_… bearer and returns tenant + connection ids.
func (s *Service) AuthenticateToken(ctx context.Context, token string) (tenantID, connectionID string, err error) {
	token = strings.TrimSpace(token)
	if s == nil || s.Tokens == nil || token == "" || !strings.HasPrefix(token, "scim_") {
		return "", "", apperr.Unauthorized("invalid scim token")
	}
	prefix := auth.APIKeyPrefix(token)
	tid, cid, hash, err := s.Tokens.FindActiveByScimPrefix(ctx, prefix)
	if err != nil || hash == "" {
		return "", "", apperr.Unauthorized("invalid scim token")
	}
	if auth.HashAPIKey(token) != hash {
		return "", "", apperr.Unauthorized("invalid scim token")
	}
	return tid, cid, nil
}

type Name struct {
	Formatted  string `json:"formatted,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
}

type Email struct {
	Value   string `json:"value"`
	Primary bool   `json:"primary,omitempty"`
	Type    string `json:"type,omitempty"`
}

// User is a SCIM User resource.
type User struct {
	Schemas     []string `json:"schemas"`
	ID          string   `json:"id"`
	ExternalID  string   `json:"externalId,omitempty"`
	UserName    string   `json:"userName"`
	Name        *Name    `json:"name,omitempty"`
	DisplayName string   `json:"displayName,omitempty"`
	Emails      []Email  `json:"emails,omitempty"`
	Active      bool     `json:"active"`
	Roles       []string `json:"roles,omitempty"` // convenience; also in meta extension via title
	Meta        map[string]any `json:"meta,omitempty"`
}

type ListResponse struct {
	Schemas      []string `json:"schemas"`
	TotalResults int      `json:"totalResults"`
	StartIndex   int      `json:"startIndex"`
	ItemsPerPage int      `json:"itemsPerPage"`
	Resources    []User   `json:"Resources"`
}

type PatchOp struct {
	Schemas    []string         `json:"schemas"`
	Operations []map[string]any `json:"Operations"`
}

func toSCIM(u catalog.OrgUser) User {
	active := !strings.EqualFold(u.Status, "disabled") && !strings.EqualFold(u.Status, "inactive") && !strings.EqualFold(u.Status, "deactivated")
	name := u.Name
	return User{
		Schemas:     []string{SchemaUser},
		ID:          u.ID,
		UserName:    u.Email,
		DisplayName: name,
		Name:        &Name{Formatted: name},
		Emails:      []Email{{Value: u.Email, Primary: true, Type: "work"}},
		Active:      active,
		Roles:       []string{u.Role},
		Meta: map[string]any{
			"resourceType": "User",
		},
	}
}

func emailFrom(u User) string {
	if u.UserName != "" && strings.Contains(u.UserName, "@") {
		return strings.ToLower(strings.TrimSpace(u.UserName))
	}
	for _, e := range u.Emails {
		if e.Value != "" {
			return strings.ToLower(strings.TrimSpace(e.Value))
		}
	}
	return strings.ToLower(strings.TrimSpace(u.UserName))
}

func displayNameFrom(u User) string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	if u.Name != nil {
		if u.Name.Formatted != "" {
			return u.Name.Formatted
		}
		n := strings.TrimSpace(u.Name.GivenName + " " + u.Name.FamilyName)
		if n != "" {
			return n
		}
	}
	return emailFrom(u)
}

func roleFrom(u User, fallback string) string {
	if len(u.Roles) > 0 && strings.TrimSpace(u.Roles[0]) != "" {
		return auth.NormalizeRole(u.Roles[0])
	}
	if fallback != "" {
		return auth.NormalizeRole(fallback)
	}
	return "Viewer"
}

func statusFromActive(active bool) string {
	if active {
		return "active"
	}
	return "disabled"
}

func (s *Service) ListUsers(ctx context.Context, tenantID, filter string, startIndex, count int) (ListResponse, error) {
	if startIndex < 1 {
		startIndex = 1
	}
	if count < 1 {
		count = 50
	}
	if count > 100 {
		count = 100
	}
	items, err := s.Users.ListOrgUsers(ctx, tenantID)
	if err != nil {
		return ListResponse{}, err
	}
	filterEmail := parseUserNameFilter(filter)
	var matched []catalog.OrgUser
	for _, u := range items {
		if filterEmail != "" && !strings.EqualFold(u.Email, filterEmail) {
			continue
		}
		matched = append(matched, u)
	}
	total := len(matched)
	from := startIndex - 1
	if from > total {
		from = total
	}
	to := from + count
	if to > total {
		to = total
	}
	page := matched[from:to]
	resources := make([]User, 0, len(page))
	for _, u := range page {
		resources = append(resources, toSCIM(u))
	}
	return ListResponse{
		Schemas:      []string{SchemaList},
		TotalResults: total,
		StartIndex:   startIndex,
		ItemsPerPage: len(resources),
		Resources:    resources,
	}, nil
}

func parseUserNameFilter(filter string) string {
	// userName eq "a@b.c"
	f := strings.TrimSpace(filter)
	if f == "" {
		return ""
	}
	lower := strings.ToLower(f)
	if !strings.Contains(lower, "username") {
		return ""
	}
	i := strings.Index(f, `"`)
	j := strings.LastIndex(f, `"`)
	if i >= 0 && j > i {
		return strings.TrimSpace(f[i+1 : j])
	}
	parts := strings.Fields(f)
	if len(parts) >= 3 {
		return strings.Trim(parts[len(parts)-1], `"'`)
	}
	return ""
}

func (s *Service) GetUser(ctx context.Context, tenantID, id string) (User, error) {
	u, err := s.Users.GetOrgUser(ctx, tenantID, id)
	if err != nil {
		return User{}, err
	}
	return toSCIM(u), nil
}

func (s *Service) CreateUser(ctx context.Context, tenantID string, body User) (User, error) {
	email := emailFrom(body)
	if email == "" {
		return User{}, apperr.Validation("userName or emails required", apperr.FieldIssue{Field: "userName", Issue: "required"})
	}
	u := catalog.OrgUser{
		Name:   displayNameFrom(body),
		Email:  email,
		Role:   roleFrom(body, "Viewer"),
		Status: statusFromActive(body.Active),
	}
	created, err := s.Users.CreateOrgUser(ctx, tenantID, u)
	if err != nil {
		return User{}, err
	}
	return toSCIM(created), nil
}

func (s *Service) ReplaceUser(ctx context.Context, tenantID, id string, body User) (User, error) {
	existing, err := s.Users.GetOrgUser(ctx, tenantID, id)
	if err != nil {
		return User{}, err
	}
	email := emailFrom(body)
	if email == "" {
		email = existing.Email
	}
	existing.Name = displayNameFrom(body)
	if existing.Name == "" {
		existing.Name = existing.Email
	}
	existing.Email = email
	existing.Role = roleFrom(body, existing.Role)
	existing.Status = statusFromActive(body.Active)
	updated, err := s.Users.UpdateOrgUser(ctx, tenantID, existing)
	if err != nil {
		return User{}, err
	}
	return toSCIM(updated), nil
}

func (s *Service) PatchUser(ctx context.Context, tenantID, id string, patch PatchOp) (User, error) {
	existing, err := s.Users.GetOrgUser(ctx, tenantID, id)
	if err != nil {
		return User{}, err
	}
	for _, op := range patch.Operations {
		path, _ := op["path"].(string)
		opType, _ := op["op"].(string)
		opType = strings.ToLower(strings.TrimSpace(opType))
		switch opType {
		case "replace", "add":
			if strings.EqualFold(path, "active") || path == "" {
				if v, ok := asBool(op["value"]); ok && (path == "" || strings.EqualFold(path, "active")) {
					if path == "" {
						if m, ok := op["value"].(map[string]any); ok {
							if a, ok := asBool(m["active"]); ok {
								existing.Status = statusFromActive(a)
							}
							if un, ok := m["userName"].(string); ok && un != "" {
								existing.Email = strings.ToLower(strings.TrimSpace(un))
							}
							if dn, ok := m["displayName"].(string); ok && dn != "" {
								existing.Name = dn
							}
						} else if v, ok := asBool(op["value"]); ok {
							existing.Status = statusFromActive(v)
						}
					} else {
						existing.Status = statusFromActive(v)
					}
				} else if strings.EqualFold(path, "active") {
					if v, ok := asBool(op["value"]); ok {
						existing.Status = statusFromActive(v)
					}
				}
			}
			if strings.EqualFold(path, "userName") {
				if v, ok := op["value"].(string); ok {
					existing.Email = strings.ToLower(strings.TrimSpace(v))
				}
			}
			if strings.EqualFold(path, "displayName") {
				if v, ok := op["value"].(string); ok {
					existing.Name = v
				}
			}
		case "remove":
			if strings.EqualFold(path, "active") {
				existing.Status = "disabled"
			}
		}
	}
	updated, err := s.Users.UpdateOrgUser(ctx, tenantID, existing)
	if err != nil {
		return User{}, err
	}
	return toSCIM(updated), nil
}

func (s *Service) DeleteUser(ctx context.Context, tenantID, id string) error {
	existing, err := s.Users.GetOrgUser(ctx, tenantID, id)
	if err != nil {
		return err
	}
	existing.Status = "disabled"
	_, err = s.Users.UpdateOrgUser(ctx, tenantID, existing)
	return err
}

func asBool(v any) (bool, bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		b, err := strconv.ParseBool(t)
		return b, err == nil
	default:
		return false, false
	}
}

// DecodeCreateUser unmarshals SCIM create body; Active defaults to true when omitted.
func DecodeCreateUser(raw []byte) (User, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return User{}, apperr.Validation("invalid scim user json")
	}
	var u User
	if err := json.Unmarshal(raw, &u); err != nil {
		return User{}, apperr.Validation("invalid scim user json")
	}
	if _, ok := probe["active"]; !ok {
		u.Active = true
	}
	return u, nil
}

// DecodeReplaceUser unmarshals PUT body; Active defaults to true when omitted.
func DecodeReplaceUser(raw []byte) (User, error) {
	return DecodeCreateUser(raw)
}
