package postgres

import (
	"context"

	"github.com/ostoul/ostoul-api/internal/catalog"
)

// OTAProgressAdapter implements traccar.OTAProgress against catalog.Service.
type OTAProgressAdapter struct {
	Catalog catalog.Service
}

func (a OTAProgressAdapter) OnCommandResult(ctx context.Context, tenantID, ostoulDeviceID, result string) error {
	if a.Catalog == nil {
		return nil
	}
	return a.Catalog.AckOtaCommandResult(ctx, tenantID, ostoulDeviceID, result)
}

func (a OTAProgressAdapter) OnReportedFirmware(ctx context.Context, tenantID, ostoulDeviceID, version string) error {
	if a.Catalog == nil {
		return nil
	}
	return a.Catalog.AckOtaReportedFirmware(ctx, tenantID, ostoulDeviceID, version)
}
