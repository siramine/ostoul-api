package postgres

import (
	"context"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/catalog"
)

// SsoLoginAdapter implements auth.SsoConnectionLookup.
type SsoLoginAdapter struct {
	Repo *CatalogRepo
}

func (a *SsoLoginAdapter) FindActiveByDomain(ctx context.Context, domain string) (auth.SsoConnectionView, error) {
	c, err := a.Repo.FindActiveSsoByDomain(ctx, domain)
	if err != nil {
		return auth.SsoConnectionView{}, err
	}
	return toSsoView(c, a.Repo.openSecret), nil
}

func (a *SsoLoginAdapter) GetSsoForLogin(ctx context.Context, id string) (auth.SsoConnectionView, error) {
	c, err := a.Repo.GetSsoByID(ctx, id)
	if err != nil {
		return auth.SsoConnectionView{}, err
	}
	return toSsoView(c, a.Repo.openSecret), nil
}

func toSsoView(c catalog.SsoConnection, open func(string) string) auth.SsoConnectionView {
	secret := c.ClientSecret
	if open != nil {
		secret = open(c.ClientSecret)
	}
	return auth.SsoConnectionView{
		ID:           c.ID,
		TenantID:     c.TenantID,
		Name:         c.Name,
		Protocol:     c.Protocol,
		Status:       c.Status,
		Domain:       c.Domain,
		MetadataURL:  c.MetadataURL,
		ClientID:     c.ClientID,
		ClientSecret: secret,
		RedirectURI:  c.RedirectURI,
		DefaultRole:  c.DefaultRole,
	}
}
