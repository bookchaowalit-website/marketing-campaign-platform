"""Domains of competitors, tokens after a new password, and SEO providers that do not work yet."""
import uuid

from sqlalchemy import text

from app.services.seo_data_sources import SEODataService

COMPETITORS = "/api/v1/competitors"


def test_a_web_address_is_stored_as_a_domain(client, tenant):
    headers = tenant("domains").headers
    host = f"shop-{uuid.uuid4().hex[:8]}.example.co.th"
    created = client.post(COMPETITORS, headers=headers, json={"competitor_name": "A", "domain": "first.example"})
    assert created.status_code == 200, created.text
    path = f"{COMPETITORS}/{created.json()['id']}"
    edited = client.put(path, headers=headers, json={"domain": f" HTTPS://{host.upper()}:443/sale?x=1 "})
    assert edited.status_code == 200, edited.text
    assert edited.json()["domain"] == host
    for bad in ("", "not a domain", "https://", "localhost"):
        assert client.put(path, headers=headers, json={"domain": bad}).status_code == 422, bad
        assert client.post(COMPETITORS, headers=headers, json={"competitor_name": "B", "domain": bad}).status_code == 422
    assert client.put(path, headers=headers, json={"competitor_name": ""}).status_code == 422
    assert client.post(COMPETITORS, headers=headers, json={"competitor_name": "B", "domain": f"http://{host}/"}).status_code == 409
    assert client.get(path, headers=headers).json()["domain"] == host


def test_a_bad_stored_row_does_not_break_the_list(client, engine, tenant):
    caller = tenant("stored")
    with engine.begin() as connection:
        connection.execute(text("UPDATE competitors SET domain = 'https://old.example/x' WHERE id = :id"), {"id": str(caller.competitor)})
    listed = client.get(COMPETITORS, headers=caller.headers)
    assert listed.status_code == 200, listed.text
    assert listed.json()[0]["domain"] == "https://old.example/x"


def test_a_new_password_or_a_switched_off_account_ends_the_token(client, engine, tenant):
    for change in ("token_version = token_version + 1", "is_active = FALSE"):
        caller = tenant("session")
        assert client.get(COMPETITORS, headers=caller.headers).status_code == 200
        with engine.begin() as connection:
            connection.execute(
                text(f"UPDATE users SET {change} WHERE id IN (SELECT user_id FROM organization_members WHERE organization_id = :org)"),
                {"org": str(caller.organization)},
            )
        assert client.get(COMPETITORS, headers=caller.headers).status_code == 401, change


def test_providers_that_do_not_work_are_not_called_connected(monkeypatch):
    monkeypatch.delenv("GSC_CREDENTIALS_PATH", raising=False)
    monkeypatch.setenv("AHREFS_API_TOKEN", uuid.uuid4().hex)
    monkeypatch.setenv("SEMRUSH_API_KEY", uuid.uuid4().hex)
    assert SEODataService().get_available_sources() == []


def test_a_row_without_figures_does_not_break_the_pages(client, engine, tenant):
    caller = tenant("empty")
    columns = ("market_share", "seo_score", "sem_spend", "keywords", "backlinks", "social_followers", "last_analyzed")
    with engine.begin() as connection:
        connection.execute(
            text(f"UPDATE competitors SET {', '.join(f'{c} = NULL' for c in columns)} WHERE id = :id"),
            {"id": str(caller.competitor)},
        )
    listed = client.get(COMPETITORS, headers=caller.headers)
    assert listed.status_code == 200, listed.text
    assert listed.json()[0]["seo_score"] is None
    for path in ("/market/overview", f"/{caller.competitor}/analyze"):
        assert client.get(COMPETITORS + path, headers=caller.headers).status_code == 200, path
