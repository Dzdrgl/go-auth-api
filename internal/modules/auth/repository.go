package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrSessionNotFound = errors.New("session not found")

type SessionRepository interface {
	Create(ctx context.Context, s *UserSession) error
	// Rotate swaps the refresh hash in one statement, so the same token can never be used twice.
	Rotate(ctx context.Context, oldHash, newHash, deviceID string, now, expiresAt time.Time) (*UserSession, error)
	// RevokeReused closes the session whose already rotated token was presented again.
	RevokeReused(ctx context.Context, hash string) (*UserSession, error)
	Revoke(ctx context.Context, id, userID uuid.UUID) error
}

type gormSessionRepo struct{ db *gorm.DB }

func NewSessionRepository(db *gorm.DB) SessionRepository { return &gormSessionRepo{db: db} }

func (r *gormSessionRepo) Create(ctx context.Context, s *UserSession) error {
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *gormSessionRepo) Rotate(ctx context.Context, oldHash, newHash, deviceID string, now, expiresAt time.Time) (*UserSession, error) {
	return r.updateReturning(ctx, `
		UPDATE user_sessions s
		SET prev_refresh_hash = s.refresh_hash, refresh_hash = ?, last_used_at = ?, expires_at = ?, updated_at = ?
		FROM app_users u
		WHERE s.refresh_hash = ? AND s.device_id = ? AND NOT s.is_revoked AND s.expires_at > ?
		  AND u.id = s.user_id AND u.is_active AND u.deleted_at IS NULL
		RETURNING s.*`, newHash, now, expiresAt, now, oldHash, deviceID, now)
}

func (r *gormSessionRepo) RevokeReused(ctx context.Context, hash string) (*UserSession, error) {
	return r.updateReturning(ctx, `
		UPDATE user_sessions SET is_revoked = TRUE, updated_at = NOW()
		WHERE prev_refresh_hash = ? AND NOT is_revoked
		RETURNING *`, hash)
}

func (r *gormSessionRepo) Revoke(ctx context.Context, id, userID uuid.UUID) error {
	return r.db.WithContext(ctx).Model(&UserSession{}).
		Where("id = ? AND user_id = ?", id, userID).
		Update("is_revoked", true).Error
}

func (r *gormSessionRepo) updateReturning(ctx context.Context, query string, args ...any) (*UserSession, error) {
	var s UserSession
	res := r.db.WithContext(ctx).Raw(query, args...).Scan(&s)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrSessionNotFound
	}
	return &s, nil
}
