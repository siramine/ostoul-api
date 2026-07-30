package tenants_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/tenants"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func TestRequire(t *testing.T) {
	_, err := tenants.Require(context.Background())
	if err == nil {
		t.Fatal("expected unauthorized")
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeUnauthorized {
		t.Fatalf("got %v", err)
	}

	ctx := auth.WithPrincipal(context.Background(), auth.Principal{TenantID: "org_a"})
	tid, err := tenants.Require(ctx)
	if err != nil || tid != "org_a" {
		t.Fatalf("tid=%q err=%v", tid, err)
	}
}
