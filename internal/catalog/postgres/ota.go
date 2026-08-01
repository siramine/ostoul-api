package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	otaStatePending   = "pending"
	otaStateSent      = "sent"
	otaStateSucceeded = "succeeded"
	otaStateFailed    = "failed"
	otaStateCancelled = "cancelled"
)

// pushableOtaStates can receive a new firmware command.
func pushableOtaStates() []string {
	return []string{otaStatePending, otaStateFailed, "queued"}
}

func normalizeOtaState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "updating":
		return otaStateSent
	case "success":
		return otaStateSucceeded
	default:
		return strings.ToLower(strings.TrimSpace(state))
	}
}

func commandResultFailed(result string) bool {
	r := strings.ToLower(strings.TrimSpace(result))
	if r == "" {
		return false
	}
	for _, tok := range []string{"fail", "error", "denied", "reject", "timeout", "unable", "invalid"} {
		if strings.Contains(r, tok) {
			return true
		}
	}
	return false
}

func (r *CatalogRepo) ListOtaCampaignDevices(ctx context.Context, tenantID, campaignID string) ([]catalog.OtaDeviceStatus, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT d.device_id, COALESCE(NULLIF(d.serial,''), COALESCE(dev.serial,'')), d.state, d.message,
		       COALESCE(d.command_id,''), d.updated_at
		FROM ota_campaign_devices d
		LEFT JOIN devices dev ON dev.id = d.device_id
		WHERE d.tenant_id=$1 AND d.campaign_id=$2
		ORDER BY d.device_id`, tenantID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.OtaDeviceStatus
	for rows.Next() {
		var s catalog.OtaDeviceStatus
		var updated time.Time
		if err := rows.Scan(&s.DeviceID, &s.Serial, &s.State, &s.Message, &s.CommandID, &updated); err != nil {
			return nil, err
		}
		s.State = normalizeOtaState(s.State)
		s.UpdatedAt = updated.UTC().Format(time.RFC3339)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) SetOtaDeviceState(ctx context.Context, tenantID, campaignID, deviceID, state, message string) error {
	return r.setOtaDeviceState(ctx, tenantID, campaignID, deviceID, state, message, "", false)
}

func (r *CatalogRepo) setOtaDeviceState(ctx context.Context, tenantID, campaignID, deviceID, state, message, commandID string, setCommand bool) error {
	state = normalizeOtaState(state)
	now := time.Now().UTC()
	var tag interface{ RowsAffected() int64 }
	var err error
	if setCommand {
		tag, err = r.Pool.Exec(ctx, `
			UPDATE ota_campaign_devices
			SET state=$4, message=$5, command_id=$6,
			    sent_at=CASE WHEN $4='sent' THEN COALESCE(sent_at, $7) ELSE sent_at END,
			    terminal_at=CASE WHEN $4 IN ('succeeded','failed','cancelled') THEN $7 ELSE terminal_at END,
			    updated_at=$7
			WHERE tenant_id=$1 AND campaign_id=$2 AND device_id=$3`,
			tenantID, campaignID, deviceID, state, message, commandID, now)
	} else {
		tag, err = r.Pool.Exec(ctx, `
			UPDATE ota_campaign_devices
			SET state=$4, message=$5,
			    sent_at=CASE WHEN $4='sent' THEN COALESCE(sent_at, $6) ELSE sent_at END,
			    terminal_at=CASE WHEN $4 IN ('succeeded','failed','cancelled') THEN $6 ELSE terminal_at END,
			    updated_at=$6
			WHERE tenant_id=$1 AND campaign_id=$2 AND device_id=$3`,
			tenantID, campaignID, deviceID, state, message, now)
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("ota campaign device")
	}
	return nil
}

func (r *CatalogRepo) CancelPendingOtaDevices(ctx context.Context, tenantID, campaignID string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE ota_campaign_devices
		SET state='cancelled', message='campaign cancelled', terminal_at=now(), updated_at=now()
		WHERE tenant_id=$1 AND campaign_id=$2
		  AND state NOT IN ('succeeded','failed','cancelled','success')`,
		tenantID, campaignID)
	return err
}

func (r *CatalogRepo) RefreshOtaCampaignProgress(ctx context.Context, tenantID, campaignID string) (catalog.OtaCampaign, error) {
	c, err := r.GetOtaCampaign(ctx, tenantID, campaignID)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	var targets, success, failed, cancelled, inFlight int
	err = r.Pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE state IN ('succeeded','success'))::int,
			COUNT(*) FILTER (WHERE state='failed')::int,
			COUNT(*) FILTER (WHERE state='cancelled')::int,
			COUNT(*) FILTER (WHERE state IN ('sent','updating','pending','queued'))::int
		FROM ota_campaign_devices
		WHERE tenant_id=$1 AND campaign_id=$2`, tenantID, campaignID).
		Scan(&targets, &success, &failed, &cancelled, &inFlight)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	c.Targets = targets
	c.Success = success
	c.Failed = failed
	if targets > 0 {
		c.Progress = int((float64(success+failed+cancelled) / float64(targets)) * 100)
	} else {
		c.Progress = 0
	}
	// Auto-complete running campaigns when every device is terminal.
	if (c.Status == "running" || c.Status == "paused") && targets > 0 && inFlight == 0 {
		if success > 0 && failed == 0 {
			c.Status = "completed"
		} else if success == 0 && failed > 0 {
			c.Status = "failed"
		} else if cancelled == targets {
			c.Status = "cancelled"
		} else {
			c.Status = "completed"
		}
	}
	return r.UpdateOtaCampaign(ctx, c)
}

func (r *CatalogRepo) MarkOtaDeviceSent(ctx context.Context, tenantID, campaignID, deviceID, commandID, message string) error {
	return r.setOtaDeviceState(ctx, tenantID, campaignID, deviceID, otaStateSent, message, commandID, true)
}

func (r *CatalogRepo) AckOtaByDevice(ctx context.Context, tenantID, deviceID, state, message string) (campaignIDs []string, err error) {
	state = normalizeOtaState(state)
	rows, err := r.Pool.Query(ctx, `
		UPDATE ota_campaign_devices
		SET state=$3, message=$4, terminal_at=now(), updated_at=now()
		WHERE tenant_id=$1 AND device_id=$2
		  AND state IN ('sent','updating')
		RETURNING campaign_id`, tenantID, deviceID, state, message)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		campaignIDs = append(campaignIDs, id)
	}
	return campaignIDs, rows.Err()
}

func (r *CatalogRepo) AckOtaByFirmware(ctx context.Context, tenantID, deviceID, version string) (campaignIDs []string, err error) {
	version = strings.TrimSpace(version)
	if version == "" {
		return nil, nil
	}
	rows, err := r.Pool.Query(ctx, `
		UPDATE ota_campaign_devices d
		SET state='succeeded', message=$3, terminal_at=now(), updated_at=now()
		FROM ota_campaigns c
		WHERE d.campaign_id=c.id AND d.tenant_id=c.tenant_id
		  AND d.tenant_id=$1 AND d.device_id=$2
		  AND d.state IN ('sent','updating')
		  AND c.firmware=$4
		RETURNING d.campaign_id`,
		tenantID, deviceID, "firmware "+version+" reported", version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		campaignIDs = append(campaignIDs, id)
	}
	return campaignIDs, rows.Err()
}

func (r *CatalogRepo) FailStaleOtaDevices(ctx context.Context, olderThan time.Duration) (int, error) {
	if olderThan <= 0 {
		olderThan = 24 * time.Hour
	}
	cutoff := time.Now().UTC().Add(-olderThan)
	rows, err := r.Pool.Query(ctx, `
		UPDATE ota_campaign_devices
		SET state='failed', message='ack timeout', terminal_at=now(), updated_at=now()
		WHERE state IN ('sent','updating')
		  AND COALESCE(sent_at, updated_at) < $1
		RETURNING tenant_id, campaign_id`, cutoff)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type key struct{ tenant, campaign string }
	seen := map[key]struct{}{}
	n := 0
	for rows.Next() {
		var tid, cid string
		if err := rows.Scan(&tid, &cid); err != nil {
			return n, err
		}
		n++
		seen[key{tid, cid}] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return n, err
	}
	for k := range seen {
		if _, err := r.RefreshOtaCampaignProgress(ctx, k.tenant, k.campaign); err != nil {
			return n, err
		}
	}
	return n, nil
}

// PushOtaFirmware sends Traccar custom commands for pushable campaign devices.
func (s *CatalogService) PushOtaFirmware(ctx context.Context, tenantID string, c catalog.OtaCampaign) error {
	if s.Repo == nil {
		return nil
	}
	rows, err := s.Repo.ListOtaCampaignDevices(ctx, tenantID, c.ID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		state := normalizeOtaState(row.State)
		pushable := false
		for _, p := range pushableOtaStates() {
			if state == p {
				pushable = true
				break
			}
		}
		if !pushable {
			continue
		}
		if s.Commands == nil {
			_ = s.Repo.SetOtaDeviceState(ctx, tenantID, c.ID, row.DeviceID, otaStateFailed, "traccar api token not configured")
			continue
		}
		cmdID, err := s.Commands.Send(ctx, row.DeviceID, "custom", map[string]any{
			"action":     "firmwareUpdate",
			"version":    c.Firmware,
			"campaignId": c.ID,
		})
		if err != nil {
			msg := err.Error()
			if ae, ok := err.(*apperr.Error); ok {
				msg = ae.Message
			}
			_ = s.Repo.SetOtaDeviceState(ctx, tenantID, c.ID, row.DeviceID, otaStateFailed, msg)
			continue
		}
		msg := "firmware command accepted by Traccar"
		if cmdID != "" {
			msg = fmt.Sprintf("firmware command accepted (id=%s)", cmdID)
		}
		_ = s.Repo.MarkOtaDeviceSent(ctx, tenantID, c.ID, row.DeviceID, cmdID, msg)
	}
	_, err = s.Repo.RefreshOtaCampaignProgress(ctx, tenantID, c.ID)
	return err
}

func (s *CatalogService) StartOtaCampaign(ctx context.Context, tenantID, id string) (catalog.OtaCampaign, error) {
	c, err := s.Repo.GetOtaCampaign(ctx, tenantID, id)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	if n, err := s.Repo.EnsureOtaDevices(ctx, tenantID, id, c.Model); err == nil && n > 0 {
		c.Targets = n
	}
	c.Status = "running"
	c, err = s.Repo.UpdateOtaCampaign(ctx, c)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	_ = s.PushOtaFirmware(ctx, tenantID, c)
	return s.Repo.GetOtaCampaign(ctx, tenantID, id)
}

func (s *CatalogService) PauseOtaCampaign(ctx context.Context, tenantID, id string) (catalog.OtaCampaign, error) {
	return s.setOtaStatus(ctx, tenantID, id, "paused")
}

func (s *CatalogService) ResumeOtaCampaign(ctx context.Context, tenantID, id string) (catalog.OtaCampaign, error) {
	c, err := s.setOtaStatus(ctx, tenantID, id, "running")
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	_ = s.PushOtaFirmware(ctx, tenantID, c)
	return s.Repo.GetOtaCampaign(ctx, tenantID, id)
}

func (s *CatalogService) CancelOtaCampaign(ctx context.Context, tenantID, id string) (catalog.OtaCampaign, error) {
	if err := s.Repo.CancelPendingOtaDevices(ctx, tenantID, id); err != nil {
		return catalog.OtaCampaign{}, err
	}
	c, err := s.setOtaStatus(ctx, tenantID, id, "cancelled")
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	return s.Repo.RefreshOtaCampaignProgress(ctx, tenantID, c.ID)
}

func (s *CatalogService) RetryFailedOtaCampaign(ctx context.Context, tenantID, id string) (catalog.OtaCampaign, error) {
	c, err := s.Repo.GetOtaCampaign(ctx, tenantID, id)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	_ = s.Repo.ResetFailedOtaDevices(ctx, tenantID, id)
	c.Failed = 0
	c.Status = "running"
	c, err = s.Repo.UpdateOtaCampaign(ctx, c)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	_ = s.PushOtaFirmware(ctx, tenantID, c)
	return s.Repo.GetOtaCampaign(ctx, tenantID, id)
}

func (s *CatalogService) AckOtaCommandResult(ctx context.Context, tenantID, deviceID, result string) error {
	state := otaStateSucceeded
	msg := "command result"
	if result != "" {
		msg = "command result: " + result
	}
	if commandResultFailed(result) {
		state = otaStateFailed
	}
	ids, err := s.Repo.AckOtaByDevice(ctx, tenantID, deviceID, state, msg)
	if err != nil {
		return err
	}
	for _, cid := range ids {
		if _, err := s.Repo.RefreshOtaCampaignProgress(ctx, tenantID, cid); err != nil {
			return err
		}
	}
	return nil
}

func (s *CatalogService) AckOtaReportedFirmware(ctx context.Context, tenantID, deviceID, version string) error {
	ids, err := s.Repo.AckOtaByFirmware(ctx, tenantID, deviceID, version)
	if err != nil {
		return err
	}
	for _, cid := range ids {
		if _, err := s.Repo.RefreshOtaCampaignProgress(ctx, tenantID, cid); err != nil {
			return err
		}
	}
	return nil
}

func (s *CatalogService) FailStaleOtaDevices(ctx context.Context, olderThan time.Duration) (int, error) {
	return s.Repo.FailStaleOtaDevices(ctx, olderThan)
}