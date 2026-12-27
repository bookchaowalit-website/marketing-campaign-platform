"""The API answers with recorded figures or says that it has none. It never makes one up."""
import asyncio
import re
import uuid
from pathlib import Path

import pytest
from sqlalchemy import text

from app.services import seo_data_sources
from app.services.seo_data_sources import SEODataService, SEODatasourceError, get_seo_service

APP = Path(__file__).resolve().parents[1] / "app"


def add_campaign(engine, owner, **values):
    row = {"type": "Email", "spent": 0, "impressions": 0, "clicks": 0, "conversions": 0, **values, "org": str(owner.organization)}
    with engine.begin() as connection:
        connection.execute(
            text(
                "INSERT INTO campaigns (organization_id, name, type, spent, impressions, clicks, conversions, start_date)"
                " VALUES (:org, 'c', :type, :spent, :impressions, :clicks, :conversions, NOW())"
            ),
            row,
        )


def test_no_random_numbers_in_the_application():
    for path in APP.rglob("*.py"):
        assert not re.search(r"^\s*(import|from) random", path.read_text(), re.M), path


def test_analytics_add_up_the_callers_campaigns(client, engine, tenant):
    alpha, beta = tenant("alpha"), tenant("beta")
    add_campaign(engine, alpha, impressions=1000, clicks=100, conversions=5, spent=40)
    add_campaign(engine, alpha, type="SEO", impressions=1000, clicks=100, conversions=15, spent=10)

    def get(path, who):
        return client.get("/api/v1/analytics" + path, headers=who.headers).json()

    assert get("/summary", alpha) == {
        "campaigns": 2, "impressions": 2000, "clicks": 200, "conversions": 20, "spend": 50.0,
        "click_rate": 10.0, "conversion_rate": 10.0,
    }
    assert {c["name"]: c["rate"] for c in get("/channels", alpha)} == {"Email": 5.0, "SEO": 15.0}
    assert [(s["stage"], s["count"], s["percent"]) for s in get("/conversion/funnel", alpha)] == [
        ("Impressions", 2000, 100.0), ("Clicks", 200, 10.0), ("Conversions", 20, 1.0),
    ]
    assert get("/channels", beta) == []
    assert get("/summary", beta)["clicks"] == 0


class Source:
    def __init__(self, fails=False):
        self.fails = fails

    async def get_domain_metrics(self, domain):
        if self.fails:
            raise SEODatasourceError("down")
        return {"organic_traffic": 7, "domain_rating": 40, "backlinks": 0}

    async def get_keywords(self, domain, limit):
        return [{"keyword": "shop", "position": 3, "volume": 90}]


@pytest.fixture
def seo(app, client, tenant):
    service = SEODataService.__new__(SEODataService)
    service.sources = {}
    app.dependency_overrides[get_seo_service] = lambda: service
    headers = tenant("seo").headers
    return service, lambda path: client.get("/api/v1/seo" + path, headers=headers)


def test_seo_without_a_source_says_so(seo):
    _, get = seo
    assert get("/sources").json() == {"sources": []}
    for path in ("/metrics?domain=a.example", "/keywords?domain=a.example"):
        assert get(path).status_code == 503


def test_seo_keeps_unknown_apart_from_zero(seo):
    service, get = seo
    service.sources["ahrefs"] = Source()
    metrics = get("/metrics?domain=a.example").json()
    assert metrics["source"] == "ahrefs"
    assert metrics["metrics"] == {
        "organic_traffic": 7, "keywords": None, "avg_position": None, "domain_authority": 40, "backlinks": 0,
        "referring_domains": None,
    }
    assert get("/keywords?domain=a.example").json()["keywords"] == [
        {"keyword": "shop", "position": 3, "search_volume": 90, "difficulty": None}
    ]
    assert get("/metrics?domain=a.example&source=semrush").status_code == 404
    assert get("/metrics?domain=a/b").status_code == 422
    service.sources["ahrefs"] = Source(fails=True)
    assert get("/metrics?domain=a.example").status_code == 502


def test_a_failed_source_does_not_repeat_its_address(monkeypatch, caplog):
    """The address of a request holds the account's key."""
    private = uuid.uuid4().hex
    source = seo_data_sources.AhrefsDataSource(private)

    async def fail(*_):
        raise RuntimeError("no answer from https://api.example/" + private)

    monkeypatch.setattr(source, "_request", fail)
    with pytest.raises(SEODatasourceError) as error:
        asyncio.run(source.get_domain_metrics("a.example"))
    assert private not in caplog.text + str(error.value)
