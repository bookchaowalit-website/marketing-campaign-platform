package domain

import (
	"errors"
	"time"
)

// CampaignApproval says who asked for a campaign or post to go out and who
// decided. An edit of the campaign empties it.
type CampaignApproval struct {
	SubmittedBy     *string    `json:"submitted_by,omitempty"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	ApprovedBy      *string    `json:"approved_by,omitempty"`
	ApprovedByName  string     `json:"approved_by_name,omitempty"`
	ApprovedAt      *time.Time `json:"approved_at,omitempty"`
	RejectedBy      *string    `json:"rejected_by,omitempty"`
	RejectedAt      *time.Time `json:"rejected_at,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
}

var (
	// ErrNotApproved means that a campaign or post may not go out yet.
	ErrNotApproved = errors.New("this must be approved by an owner or admin of the organization before it goes out")
	// ErrMayNotApprove means that the user is not an owner or admin of the organization.
	ErrMayNotApprove = errors.New("only an owner or admin of the organization may approve or reject")
	// ErrWrongState means that the step does not fit the current state.
	ErrWrongState = errors.New("this step is not possible in the current state")
	// ErrInvalidCampaign means that the request itself is wrong.
	ErrInvalidCampaign = errors.New("invalid campaign")
)
