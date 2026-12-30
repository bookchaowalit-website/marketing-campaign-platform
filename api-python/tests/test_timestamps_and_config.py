"""Pins what the services return for time values and what the config classes read.

The services build timestamps in UTC without a time zone (the values are shown
as ISO strings or `%Y-%m-%d` dates and stored in naive columns), so they must
stay naive when `datetime.utcnow()` is replaced by `datetime.now(timezone.utc)`.
"""
import math
import random
from datetime import datetime, timezone
from types import SimpleNamespace
from uuid import uuid4

from app.core.config import Settings
from app.core.database import Base
from app.schemas.competitor import CompetitorResponse
from app.services.analytics_service import AnalyticsService
from app.services.predictive_analytics import PredictiveAnalytics
from app.services.seo_analyzer import SEOAnalyzer


def utc_now() -> datetime:
    return datetime.now(timezone.utc).replace(tzinfo=None)


def assert_naive_and_now(value: datetime, before: datetime, after: datetime) -> None:
    assert isinstance(value, datetime)
    assert value.tzinfo is None
    assert before <= value <= after


def test_seo_analyzer_times_are_naive_utc():
    analyzer = SEOAnalyzer()

    before = utc_now()
    metrics = analyzer.get_domain_metrics("example.com")
    audit = analyzer.run_audit("example.com")
    backlinks = analyzer.get_backlinks("example.com", limit=2)
    tracked = analyzer.track_keyword("seo", "example.com")
    after = utc_now()

    assert_naive_and_now(metrics.metrics.last_updated, before, after)
    assert_naive_and_now(audit.audit_date, before, after)
    assert_naive_and_now(backlinks[0]["first_seen"], before, after)
    assert_naive_and_now(tracked["tracked_at"], before, after)


def test_forecast_generated_at_is_an_iso_string_without_offset(monkeypatch):
    # forecast_performance calls random.sin, which does not exist (a bug that is
    # reported, not fixed here); give it math.sin so the timestamps can be pinned.
    monkeypatch.setattr(random, "sin", math.sin, raising=False)
    before = utc_now()
    result = PredictiveAnalytics().forecast_performance(days=3)
    after = utc_now()

    generated = result["generated_at"]
    assert "+" not in generated and not generated.endswith("Z")
    assert_naive_and_now(datetime.fromisoformat(generated), before, after)
    assert result["forecast"][0]["date"] in {before.strftime("%Y-%m-%d"), after.strftime("%Y-%m-%d")}


def test_churn_prediction_date_is_a_plain_date():
    result = PredictiveAnalytics().predict_churn_risk({})
    predicted = datetime.strptime(result["predicted_churn_date"], "%Y-%m-%d")
    days_ahead = (predicted.date() - utc_now().date()).days
    assert 29 <= days_ahead <= 91


def test_trend_dates_end_today_in_utc():
    before = utc_now().strftime("%Y-%m-%d")
    data = AnalyticsService(None).get_trends("visitors", "30d")["data"]
    after = utc_now().strftime("%Y-%m-%d")

    assert len(data) == 30
    assert data[-1]["date"] in {before, after}


def test_competitor_response_reads_attributes():
    now = utc_now()
    row = SimpleNamespace(
        id=uuid4(), competitor_name="Acme", domain="acme.com", type="direct",
        market_share=1.5, seo_score=70, sem_spend=10.0, keywords=5, backlinks=6,
        social_followers=7, last_analyzed=now, created_at=now, updated_at=now,
    )
    response = CompetitorResponse.model_validate(row)
    assert response.competitor_name == "Acme"
    assert response.domain == "acme.com"


def test_settings_keep_their_env_file_and_case_rules():
    assert Settings.model_config["env_file"] == ".env"
    assert Settings.model_config["case_sensitive"] is True


def test_declarative_base_is_a_mapped_base():
    assert Base.metadata is not None
    assert Base.registry is not None
