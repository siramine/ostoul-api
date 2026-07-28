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

func (r *NotificationRepo) ListTenantUserIDs(ctx context.Context, tenantID string) ([]string, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT COALESCE(NULLIF(user_id, ''), id)
		FROM org_users
		WHERE tenant_id=$1 AND status='active'`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	seen := map[string]struct{}{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, rows.Err()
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
	users, err := s.Store.ListTenantUserIDs(ctx, tenantID)
	if err != nil {
		return err
	}
	if len(users) == 0 {
		return s.Notify(ctx, notifications.Message{
			TenantID: tenantID, UserID: "", Channel: notifications.ChannelInApp,
			Title: title, Body: body, SourceType: sourceType, SourceID: sourceID,
		})
	}
	for _, uid := range users {
		if err := s.Notify(ctx, notifications.Message{
			TenantID: tenantID, UserID: uid, Channel: notifications.ChannelInApp,
			Title: title, Body: body, SourceType: sourceType, SourceID: sourceID,
		}); err != nil {
			return err
		}
	}
	return nil
}
