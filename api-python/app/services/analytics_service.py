"""Figures of an organization's campaigns, added up from the database. Nothing is estimated."""
from typing import Any, Dict, List
from uuid import UUID

from sqlalchemy import text
from sqlalchemy.orm import Session

# Both kinds of campaign, one row per type or channel (the same rule as the dashboard of the Go API).
_BY_CHANNEL = text(
    """
    SELECT name, COUNT(*) AS campaigns, COALESCE(SUM(impressions), 0) AS impressions,
           COALESCE(SUM(clicks), 0) AS clicks, COALESCE(SUM(conversions), 0) AS conversions,
           COALESCE(SUM(spent), 0) AS spend
    FROM (
        SELECT type AS name, impressions, clicks, conversions, spent
        FROM campaigns WHERE organization_id = :organization_id
        UNION ALL
        SELECT CASE WHEN channel IN ('seo', 'sms', 'tv') THEN upper(channel) ELSE initcap(replace(channel, '_', ' ')) END,
               impressions, clicks, conversions, spent
        FROM unified_campaignes WHERE organization_id = :organization_id
    ) c
    GROUP BY name
    ORDER BY clicks DESC, name
    """
)


def _percent(part: int, whole: int) -> float:
    return round(part / whole * 100, 2) if whole else 0.0


class AnalyticsService:
    """Campaign analytics, limited to one organization"""

    def __init__(self, db: Session, organization_id: UUID):
        self.db = db
        self.organization_id = organization_id

    def get_channel_performance(self) -> List[Dict[str, Any]]:
        rows = self.db.execute(_BY_CHANNEL, {"organization_id": str(self.organization_id)}).mappings()
        return [
            {
                "name": row["name"],
                "campaigns": int(row["campaigns"]),
                "impressions": int(row["impressions"]),
                "clicks": int(row["clicks"]),
                "conversions": int(row["conversions"]),
                "spend": float(row["spend"]),
                "rate": _percent(int(row["conversions"]), int(row["clicks"])),
            }
            for row in rows
        ]

    def get_summary(self) -> Dict[str, Any]:
        channels = self.get_channel_performance()
        total = {
            field: sum(channel[field] for channel in channels)
            for field in ("campaigns", "impressions", "clicks", "conversions", "spend")
        }
        return {
            **total,
            "click_rate": _percent(total["clicks"], total["impressions"]),
            "conversion_rate": _percent(total["conversions"], total["clicks"]),
        }

    def get_conversion_funnel(self) -> List[Dict[str, Any]]:
        total = self.get_summary()
        stages = [("Impressions", "impressions"), ("Clicks", "clicks"), ("Conversions", "conversions")]
        return [
            {"stage": stage, "count": total[field], "percent": _percent(total[field], total["impressions"])}
            for stage, field in stages
        ]
