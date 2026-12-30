package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
	"github.com/google/uuid"
)

type userRepository struct {
	db *sql.DB
}

// NewUserRepository creates a new user repository
func NewUserRepository(db *sql.DB) domain.UserRepository {
	return &userRepository{db: db}
}

// Create inserts a new user, an organization of their own and the membership
// that links the two. They share one transaction: a user without an
// organization could sign in but would be refused everywhere.
func (r *userRepository) Create(user *domain.User) error {
	query := `
		INSERT INTO users (id, email, password_hash, full_name, role, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	now := time.Now()
	user.CreatedAt = now
	user.UpdatedAt = now

	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(query,
		user.ID,
		user.Email,
		user.PasswordHash,
		user.FullName,
		user.Role,
		user.IsActive,
		user.CreatedAt,
		user.UpdatedAt,
	); err != nil {
		return err
	}

	organizationID := uuid.New().String()
	name := strings.TrimSpace(user.FullName)
	if name == "" {
		name = "My organization"
	}
	if _, err := tx.Exec(`INSERT INTO organizations (id, name, slug) VALUES ($1, $2, $3)`,
		organizationID, name, "user-"+user.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'owner')`,
		organizationID, user.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// GetOrganizationID resolves the user's organization from the membership table.
// With several memberships the oldest one wins, so the answer is stable.
func (r *userRepository) GetOrganizationID(ctx context.Context, userID string) (string, error) {
	var organizationID string
	err := tenant.NotFound(r.db.QueryRowContext(ctx, `
		SELECT m.organization_id
		FROM organization_members m
		JOIN organizations o ON o.id = m.organization_id
		WHERE m.user_id = $1 AND m.is_active AND o.is_active
		ORDER BY m.joined_at, m.organization_id
		LIMIT 1
	`, userID).Scan(&organizationID))
	if errors.Is(err, domain.ErrNotFound) {
		return "", domain.ErrNoOrganization
	}
	return organizationID, err
}

// GetByID retrieves a user by ID
func (r *userRepository) GetByID(id string) (*domain.User, error) {
	query := `
		SELECT id, email, password_hash, COALESCE(full_name, ''), role, is_active, email_verified, created_at, updated_at, token_version
		FROM users WHERE id = $1
	`
	user := &domain.User{}
	err := r.db.QueryRow(query, id).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.FullName,
		&user.Role,
		&user.IsActive,
		&user.EmailVerified,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.TokenVersion,
	)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// GetByEmail retrieves a user by email
func (r *userRepository) GetByEmail(email string) (*domain.User, error) {
	query := `
		SELECT id, email, password_hash, COALESCE(full_name, ''), role, is_active, email_verified, created_at, updated_at, token_version
		FROM users WHERE email = $1
	`
	user := &domain.User{}
	err := r.db.QueryRow(query, email).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.FullName,
		&user.Role,
		&user.IsActive,
		&user.EmailVerified,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.TokenVersion,
	)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// UpdateName changes a user's name. Role and active state are left as they are
// now, not as an earlier read found them.
func (r *userRepository) UpdateName(id, fullName string) error {
	_, err := r.db.Exec(`UPDATE users SET full_name = $1, updated_at = NOW() WHERE id = $2`, fullName, id)
	return err
}

// Delete deletes a user
func (r *userRepository) Delete(id string) error {
	query := `DELETE FROM users WHERE id = $1`
	_, err := r.db.Exec(query, id)
	return err
}

// MarkEmailVerified marks a user's email as verified
func (r *userRepository) MarkEmailVerified(id string) error {
	query := `UPDATE users SET email_verified = true WHERE id = $1`
	_, err := r.db.Exec(query, id)
	return err
}

// ResetPassword sets a new password and, in the same step, ends every session
// from before it: access tokens by their version, refresh tokens by revoking.
func (r *userRepository) ResetPassword(userID, hashedPassword string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE users SET password_hash = $1, token_version = token_version + 1 WHERE id = $2`, hashedPassword, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(revokeAllSessions, userID); err != nil {
		return err
	}
	return tx.Commit()
}
