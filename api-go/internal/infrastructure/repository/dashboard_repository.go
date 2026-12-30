package repository

import (
	"context"
	"database/sql"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

// dashboardRepository implements domain.DashboardRepository
type dashboardRepository struct {
	db *sql.DB
}

// NewDashboardRepository creates a new dashboard repository
func NewDashboardRepository(db *sql.DB) domain.DashboardRepository {
	return &dashboardRepository{
		db: db,
	}
}

// Both kinds of campaign, one row per type or channel. Only unified campaigns
// record revenue, so for the others it is unknown, not zero.
const campaignTotals = `
	SELECT name, COUNT(*), COUNT(*) FILTER (WHERE status = 'active'), COALESCE(SUM(clicks), 0),
	       COALESCE(SUM(conversions), 0), COALESCE(SUM(spent), 0), COALESCE(SUM(revenue), 0)
	FROM (
		SELECT type AS name, status, clicks, conversions, spent, NULL::numeric AS revenue
		FROM campaigns WHERE organization_id = $1
		UNION ALL
		SELECT CASE WHEN channel IN ('seo', 'sms', 'tv') THEN upper(channel) ELSE initcap(replace(channel, '_', ' ')) END,
		       status, clicks, conversions, spent, revenue
		FROM unified_campaignes WHERE organization_id = $1
	) c
	GROUP BY name
	ORDER BY 4 DESC, name`

// GetOverview retrieves the dashboard overview for an organization. Every
// figure comes from its campaigns; nothing is estimated.
func (r *dashboardRepository) GetOverview(ctx context.Context, organizationID string) (*domain.Dashboard, error) {
	rows, err := r.db.QueryContext(ctx, campaignTotals, organizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	d := &domain.Dashboard{TopChannels: []domain.ChannelPerformance{}, ByType: []domain.TypePerformance{}}
	var clicks, conversions int64
	for rows.Next() {
		var t domain.TypePerformance
		var total, active int64
		var revenue float64
		if err := rows.Scan(&t.Name, &total, &active, &t.Clicks, &t.Conversions, &t.Spend, &revenue); err != nil {
			return nil, err
		}
		d.TotalCampaigns += total
		d.ActiveCampaigns += active
		d.TotalSpend += t.Spend
		d.TotalRevenue += revenue
		clicks += t.Clicks
		conversions += t.Conversions
		d.ByType = append(d.ByType, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	d.RevenueRecorded = d.TotalRevenue > 0
	if d.RevenueRecorded && d.TotalSpend > 0 {
		d.ROI = (d.TotalRevenue - d.TotalSpend) / d.TotalSpend * 100
	}
	if clicks > 0 {
		d.ConversionRate = float64(conversions) / float64(clicks) * 100
		for _, t := range d.ByType {
			if t.Clicks > 0 {
				share := float64(t.Clicks) / float64(clicks) * 100
				d.TopChannels = append(d.TopChannels, domain.ChannelPerformance{Name: t.Name, Value: share})
			}
		}
	}
	return d, nil
}
