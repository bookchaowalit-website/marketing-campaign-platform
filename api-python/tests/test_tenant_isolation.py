"""Two organizations use the API; neither may see or change the other's rows.

The cases are compared with the routes of the application, so a new route
without a case fails.
"""
import uuid
from types import SimpleNamespace
from unittest import mock

import pytest
from sqlalchemy import text

from tests.conftest import bearer, new_user

COMPETITORS = "/api/v1/competitors"
NEW = {"competitor_name": "New", "domain": "new.example", "type": "direct"}

# Routes that name a competitor: another organization's ID must answer 404.
BY_ID = {
    ("GET", COMPETITORS + "/{competitor_id}"): None,
    ("PUT", COMPETITORS + "/{competitor_id}"): {"competitor_name": "Renamed"},
    ("DELETE", COMPETITORS + "/{competitor_id}"): None,
    ("GET", COMPETITORS + "/{competitor_id}/analyze"): None,
}
# Routes that answer with many rows.
LISTS = {("GET", COMPETITORS), ("GET", COMPETITORS + "/market/overview")}
OTHER = {("POST", COMPETITORS)}
# Not competitor rows: campaign totals (see test_real_figures.py), external lookups, or a call
# to the Go service that carries the caller's token (see test_grpc_calls_carry_the_token).
NO_ROWS = ("/api/v1/seo", "/api/v1/analytics", "/api/v1/grpc")
PUBLIC = {("GET", "/"), ("GET", "/health")}


def routes(app):
    return {
        (method.upper(), path)
        for path, operations in app.openapi()["paths"].items()
        for method in operations
    }


def competitors(engine):
    with engine.connect() as connection:
        return connection.execute(text("SELECT c::text FROM competitors c ORDER BY id")).all()


def test_every_route_has_a_case(app):
    cases = set(BY_ID) | LISTS | OTHER | PUBLIC
    found = {route for route in routes(app) if not route[1].startswith(NO_ROWS)}
    assert found == cases


def test_every_route_needs_a_token_and_an_organization(app, client, engine):
    with engine.begin() as connection:
        user = new_user(connection, f"nobody-{uuid.uuid4().hex[:8]}")
    for method, path in sorted(routes(app) - PUBLIC):
        path = path.replace("{", "").replace("}", "")
        assert client.request(method, path).status_code in (401, 403), (method, path)
        assert client.request(method, path, headers=bearer(user)).status_code == 403, (method, path)


@pytest.mark.parametrize("route", sorted(BY_ID))
def test_another_organizations_competitor_is_not_found(route, client, engine, tenant):
    alpha, beta = tenant("alpha"), tenant("beta")
    method, path = route
    path = path.format(competitor_id=alpha.competitor)
    before = competitors(engine)
    refused = client.request(method, path, headers=beta.headers, json=BY_ID[route])
    assert refused.status_code == 404, refused.text
    assert alpha.marker not in refused.text
    assert competitors(engine) == before
    allowed = client.request(method, path, headers=alpha.headers, json=BY_ID[route])
    assert allowed.status_code == 200, allowed.text


@pytest.mark.parametrize("route", sorted(LISTS))
def test_lists_hold_only_the_callers_rows(route, client, tenant):
    alpha, beta = tenant("alpha"), tenant("beta")
    for caller, other in ((alpha, beta), (beta, alpha)):
        answer = client.request(*route, headers=caller.headers)
        assert answer.status_code == 200, answer.text
        assert caller.marker in answer.text
        assert other.marker not in answer.text


def test_two_organizations_can_watch_the_same_domain(client, engine, tenant):
    alpha, beta = tenant("alpha"), tenant("beta")
    for caller in (alpha, beta):
        answer = client.post(COMPETITORS, headers=caller.headers, json=NEW)
        assert answer.status_code == 200, answer.text
        with engine.connect() as connection:
            owner = connection.execute(
                text("SELECT organization_id FROM competitors WHERE id = CAST(:id AS uuid)"), {"id": answer.json()["id"]}
            ).scalar()
        assert str(owner) == str(caller.organization)


def test_grpc_calls_carry_the_token(client, tenant):
    alpha = tenant("alpha")
    stub = mock.MagicMock()
    stub.ListCampaigns.return_value = SimpleNamespace(campaigns=[])
    with mock.patch("app.api.grpc_client.get_campaign_stub", return_value=stub):
        assert client.post("/api/v1/grpc/campaigns/sync", headers=alpha.headers).status_code == 200
    assert stub.ListCampaigns.call_args.kwargs["metadata"] == [("authorization", alpha.headers["Authorization"])]
