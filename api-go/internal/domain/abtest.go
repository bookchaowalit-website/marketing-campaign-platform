package domain

import "time"

// ABTest represents an A/B test entity
type ABTest struct {
	ID             string     `json:"id"`
	UserID         string     `json:"user_id"`
	OrganizationID string     `json:"organization_id"`
	CampaignID     string     `json:"campaign_id,omitempty"`
	Name           string     `json:"name"`
	Variant        string     `json:"variant"` // A or B
	Status         string     `json:"status"`  // running, completed, draft
	Visitors       int64      `json:"visitors"`
	Conversions    int64      `json:"conversions"`
	ConversionRate float64    `json:"conversion_rate"`
	Confidence     float64    `json:"confidence"`
	StartDate      time.Time  `json:"start_date"`
	EndDate        *time.Time `json:"end_date,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// ABTestRepository defines the interface for A/B test repository
//
// Tests are shared inside an organization, like the campaigns they measure.
type ABTestRepository interface {
	Create(test *ABTest) error
	GetByID(organizationID, id string) (*ABTest, error)
	GetAll(organizationID string, limit, offset int) ([]*ABTest, error)
	Update(test *ABTest) error
	Delete(organizationID, id string) error
	GetByStatus(organizationID, status string) ([]*ABTest, error)
}