package domain

import (
	"context"
	"time"
)

// User represents a user entity
type User struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	PasswordHash  string    `json:"-"`
	FullName      string    `json:"full_name"`
	Role          string    `json:"role"`
	IsActive      bool      `json:"is_active"`
	EmailVerified bool      `json:"email_verified"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	// TokenVersion goes up with every new password. An access token is good only
	// while it carries the current number.
	TokenVersion int `json:"-"`
}

// UserRepository defines the interface for user repository
type UserRepository interface {
	// Create stores the user together with their own organization and an owner
	// membership, all or nothing.
	Create(user *User) error
	// GetOrganizationID returns the organization the user works in, or
	// ErrNoOrganization when they have no active membership.
	GetOrganizationID(ctx context.Context, userID string) (string, error)
	GetByID(id string) (*User, error)
	GetByEmail(email string) (*User, error)
	// UpdateName changes the name and nothing else.
	UpdateName(id, fullName string) error
	Delete(id string) error
	MarkEmailVerified(id string) error
	ResetPassword(id, passwordHash string) error
}
