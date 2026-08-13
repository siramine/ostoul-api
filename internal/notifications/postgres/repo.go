package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/notifications"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type NotificationRepo struct {
	Pool *pgxpool.Pool
}

func (r *NotificationRepo) Insert(ctx context.Context, n notifications.Notification) error {
	if n.ID == "" {
		n.ID = ids.New("ntf")
	}
	if n.Channel == "" {
		n.Channel = notifications.ChannelInApp
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO notifications (id, tenant_id, user_id, channel, title, body, source_type, source_id, read_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		n.ID, n.TenantID, n.UserID, n.Channel, n.Title, n.Body, n.SourceType, n.SourceID, n.ReadAt, n.CreatedAt)
	return err
}

func (r *NotificationRepo) List(ctx context.Context, tenantID, userID string, unreadOnly bool, limit int) ([]notifications.Notification, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `
		SELECT id, tenant_id, user_id, channel, title, body, source_type, source_id, read_at, created_at
		FROM notifications
		WHERE tenant_id=$1 AND (user_id=$2 OR user_id='')`
	args := []any{tenantID, userID}
	if unreadOnly {
		q += ` AND read_at IS NULL`
	}
	q += ` ORDER BY created_at DESC LIMIT $3`
	args = append(args, limit)
	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notifications.Notification
	for rows.Next() {
		var n notifications.Notification
		var ch string
		if err := rows.Scan(
			&n.ID, &n.TenantID, &n.UserID, &ch, &n.Title, &n.Body,
			&n.SourceType, &n.SourceID, &n.ReadAt, &n.CreatedAt,
		); err != nil {
			return nil, err
		}
		n.Channel = notifications.Channel(ch)
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *NotificationRepo) UnreadCount(ctx context.Context, tenantID, userID string) (int, error) {
	var n int
	err := r.Pool.QueryRow(ctx, `
		SELECT count(*) FROM notifications
		WHERE tenant_id=$1 AND (user_id=$2 OR user_id='') AND read_at IS NULL`,
		tenantID, userID).Scan(&n)
	return n, err
}

func (r *NotificationRepo) MarkRead(ctx context.Context, tenantID, userID, id string) (notifications.Notification, error) {
	var n notifications.Notification
	var ch string
	err := r.Pool.QueryRow(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE id=$1 AND tenant_id=$2 AND (user_id=$3 OR user_id='') AND read_at IS NULL
		RETURNING id, tenant_id, user_id, channel, title, body, source_type, source_id, read_at, created_at`,
		id, tenantID, userID).Scan(
		&n.ID, &n.TenantID, &n.UserID, &ch, &n.Title, &n.Body,
		&n.SourceType, &n.SourceID, &n.ReadAt, &n.CreatedAt,
	)
	if err != nil {
		err2 := r.Pool.QueryRow(ctx, `
			SELECT id, tenant_id, user_id, channel, title, body, source_type, source_id, read_at, created_at
			FROM notifications WHERE id=$1 AND tenant_id=$2 AND (user_id=$3 OR user_id='')`,
			id, tenantID, userID).Scan(
			&n.ID, &n.TenantID, &n.UserID, &ch, &n.Title, &n.Body,
			&n.SourceType, &n.SourceID, &n.ReadAt, &n.CreatedAt,
		)
		if err2 != nil {
			return notifications.Notification{}, apperr.NotFound("notification")
		}
	}
	n.Channel = notifications.Channel(ch)
	return n, nil
}

func (r *NotificationRepo) MarkAllRead(ctx context.Context, tenantID, userID string) (int, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE tenant_id=$1 AND (user_id=$2 OR user_id='') AND read_at IS NULL`,
		tenantID, userID)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (r *NotificationRepo) ListFanOutTargets(ctx context.Context, tenantID string) ([]notifications.FanOutTarget, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT COALESCE(NULLIF(ou.user_id, ''), ''),
		       COALESCE(u.email, ''),
		       COALESCE(u.notify_email, false),
		       COALESCE(u.notify_webpush, false)
		FROM org_users ou
		LEFT JOIN users u ON u.id = ou.user_id
		WHERE ou.tenant_id=$1 AND ou.status='active'`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notifications.FanOutTarget
	seen := map[string]struct{}{}
	for rows.Next() {
		var t notifications.FanOutTarget
		if err := rows.Scan(&t.UserID, &t.Email, &t.NotifyEmail, &t.NotifyWebPush); err != nil {
			return nil, err
		}
		if t.UserID == "" {
			continue
		}
		if _, ok := seen[t.UserID]; ok {
			continue
		}
		seen[t.UserID] = struct{}{}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *NotificationRepo) GetPrefs(ctx context.Context, userID string) (notifications.Prefs, error) {
	var p notifications.Prefs
	err := r.Pool.QueryRow(ctx, `
		SELECT COALESCE(notify_email, false), COALESCE(notify_sms, false), COALESCE(notify_webpush, false)
		FROM users WHERE id=$1`, userID).Scan(&p.Email, &p.SMS, &p.WebPush)
	if err != nil {
		return notifications.Prefs{}, apperr.NotFound("user")
	}
	return p, nil
}

func (r *NotificationRepo) UpdatePrefs(ctx context.Context, userID string, p notifications.Prefs) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE users SET notify_email=$2, notify_sms=$3, notify_webpush=$4 WHERE id=$1`,
		userID, p.Email, p.SMS, p.WebPush)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("user")
	}
	return nil
}

func (r *NotificationRepo) UpsertWebPushSubscription(ctx context.Context, sub notifications.WebPushSubscription) (notifications.WebPushSubscription, error) {
	if sub.Endpoint == "" || sub.P256dh == "" || sub.Auth == "" {
		return notifications.WebPushSubscription{}, apperr.Validation("endpoint and keys required")
	}
	if sub.ID == "" {
		sub.ID = ids.New("wps")
	}
	err := r.Pool.QueryRow(ctx, `
		INSERT INTO web_push_subscriptions (id, tenant_id, user_id, endpoint, p256dh, auth, user_agent, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,now(),now())
		ON CONFLICT (endpoint) DO UPDATE SET
			tenant_id=EXCLUDED.tenant_id,
			user_id=EXCLUDED.user_id,
			p256dh=EXCLUDED.p256dh,
			auth=EXCLUDED.auth,
			user_agent=EXCLUDED.user_agent,
			updated_at=now()
		RETURNING id`,
		sub.ID, sub.TenantID, sub.UserID, sub.Endpoint, sub.P256dh, sub.Auth, nullIfEmpty(sub.UserAgent),
	).Scan(&sub.ID)
	if err != nil {
		return notifications.WebPushSubscription{}, err
	}
	return sub, nil
}

func (r *NotificationRepo) DeleteWebPushSubscription(ctx context.Context, tenantID, userID, endpoint string) error {
	tag, err := r.Pool.Exec(ctx, `
		DELETE FROM web_push_subscriptions
		WHERE tenant_id=$1 AND user_id=$2 AND endpoint=$3`, tenantID, userID, endpoint)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("web push subscription")
	}
	return nil
}

func (r *NotificationRepo) DeleteAllWebPushSubscriptions(ctx context.Context, tenantID, userID string) error {
	_, err := r.Pool.Exec(ctx, `
		DELETE FROM web_push_subscriptions WHERE tenant_id=$1 AND user_id=$2`, tenantID, userID)
	return err
}

func (r *NotificationRepo) ListWebPushSubscriptions(ctx context.Context, tenantID, userID string) ([]notifications.WebPushSubscription, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, user_id, endpoint, p256dh, auth, COALESCE(user_agent, '')
		FROM web_push_subscriptions
		WHERE tenant_id=$1 AND user_id=$2`, tenantID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notifications.WebPushSubscription
	for rows.Next() {
		var s notifications.WebPushSubscription
		if err := rows.Scan(&s.ID, &s.TenantID, &s.UserID, &s.Endpoint, &s.P256dh, &s.Auth, &s.UserAgent); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *NotificationRepo) DeleteWebPushByEndpoint(ctx context.Context, endpoint string) error {
	_, err := r.Pool.Exec(ctx, `DELETE FROM web_push_subscriptions WHERE endpoint=$1`, endpoint)
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Service wraps Store + optional Sender.
type Service struct {
	Store  notifications.Store
	Sender notifications.Sender
}

func (s *Service) List(ctx context.Context, tenantID, userID string, unreadOnly bool, limit int) ([]notifications.Notification, error) {
	return s.Store.List(ctx, tenantID, userID, unreadOnly, limit)
}

func (s *Service) UnreadCount(ctx context.Context, tenantID, userID string) (int, error) {
	return s.Store.UnreadCount(ctx, tenantID, userID)
}

func (s *Service) MarkRead(ctx context.Context, tenantID, userID, id string) (notifications.Notification, error) {
	return s.Store.MarkRead(ctx, tenantID, userID, id)
}

func (s *Service) MarkAllRead(ctx context.Context, tenantID, userID string) (int, error) {
	return s.Store.MarkAllRead(ctx, tenantID, userID)
}

func (s *Service) GetPrefs(ctx context.Context, userID string) (notifications.Prefs, error) {
	return s.Store.GetPrefs(ctx, userID)
}

func (s *Service) UpdatePrefs(ctx context.Context, userID string, p notifications.Prefs) error {
	return s.Store.UpdatePrefs(ctx, userID, p)
}

func (s *Service) Providers() notifications.Providers {
	if ms, ok := s.Sender.(*notifications.MultiSender); ok {
		return ms.Providers()
	}
	return notifications.Providers{}
}

func (s *Service) VAPIDPublicKey() string {
	if ms, ok := s.Sender.(*notifications.MultiSender); ok {
		return ms.VAPIDPublicKey()
	}
	return ""
}

func (s *Service) RegisterWebPush(ctx context.Context, sub notifications.WebPushSubscription) (notifications.WebPushSubscription, error) {
	return s.Store.UpsertWebPushSubscription(ctx, sub)
}

func (s *Service) UnregisterWebPush(ctx context.Context, tenantID, userID, endpoint string) error {
	if endpoint == "" {
		return s.Store.DeleteAllWebPushSubscriptions(ctx, tenantID, userID)
	}
	return s.Store.DeleteWebPushSubscription(ctx, tenantID, userID, endpoint)
}

func (s *Service) Notify(ctx context.Context, msg notifications.Message) error {
	if msg.Channel == "" {
		msg.Channel = notifications.ChannelInApp
	}
	n := notifications.Notification{
		TenantID:   msg.TenantID,
		UserID:     msg.UserID,
		Channel:    msg.Channel,
		Title:      msg.Title,
		Body:       msg.Body,
		SourceType: msg.SourceType,
		SourceID:   msg.SourceID,
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.Store.Insert(ctx, n); err != nil {
		return err
	}
	if msg.Channel != notifications.ChannelInApp && s.Sender != nil {
		return s.Sender.Send(ctx, msg)
	}
	return nil
}

func (s *Service) FanOut(ctx context.Context, tenantID, title, body, sourceType, sourceID string) error {
	targets, err := s.Store.ListFanOutTargets(ctx, tenantID)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return s.Notify(ctx, notifications.Message{
			TenantID: tenantID, UserID: "", Channel: notifications.ChannelInApp,
			Title: title, Body: body, SourceType: sourceType, SourceID: sourceID,
		})
	}
	emailOn := false
	webPushOn := false
	if ms, ok := s.Sender.(*notifications.MultiSender); ok {
		p := ms.Providers()
		emailOn = p.Email
		webPushOn = p.WebPush
	}
	for _, t := range targets {
		if err := s.Notify(ctx, notifications.Message{
			TenantID: tenantID, UserID: t.UserID, Channel: notifications.ChannelInApp,
			Title: title, Body: body, SourceType: sourceType, SourceID: sourceID,
		}); err != nil {
			return err
		}
		if emailOn && t.NotifyEmail && t.Email != "" && s.Sender != nil {
			_ = s.Sender.Send(ctx, notifications.Message{
				TenantID: tenantID, UserID: t.UserID, Channel: notifications.ChannelEmail,
				Title: title, Body: body, SourceType: sourceType, SourceID: sourceID,
				ToEmail: t.Email,
			})
		}
		if !webPushOn || !t.NotifyWebPush || s.Sender == nil {
			continue
		}
		subs, err := s.Store.ListWebPushSubscriptions(ctx, tenantID, t.UserID)
		if err != nil {
			continue
		}
		for _, sub := range subs {
			_ = s.Sender.Send(ctx, notifications.Message{
				TenantID: tenantID, UserID: t.UserID, Channel: notifications.ChannelWebPush,
				Title: title, Body: body, SourceType: sourceType, SourceID: sourceID,
				Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth,
			})
		}
	}
	return nil
}
