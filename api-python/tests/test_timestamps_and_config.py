"""Pins what a competitor's answer reads and what the config classes read."""
from datetime import datetime, timezone
from types import SimpleNamespace
from uuid import uuid4

from app.core.config import Settings
from app.core.database import Base
from app.schemas.competitor import CompetitorResponse


def utc_now() -> datetime:
    return datetime.now(timezone.utc).replace(tzinfo=None)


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
