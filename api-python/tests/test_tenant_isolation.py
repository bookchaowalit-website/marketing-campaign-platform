"""Two organizations use the API; neither may see or change the other's rows.

The cases are compared with the routes of the application, so a new route
without a case fails.
"""
import sys
import time
import uuid
from types import ModuleType, SimpleNamespace
from unittest import mock

import jwt
import pytest
from fastapi.testclient import TestClient
from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker

from app.core.config import settings
from app.core.database import get_db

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
# These hold no tenant rows: made-up numbers, external lookups, or a call to the
# Go service that carries the caller's token (see test_grpc_calls_carry_the_token).
NO_ROWS = ("/api/v1/seo", "/api/v1/analytics", "/api/v1/grpc")
PUBLIC = {("GET", "/"), ("GET", "/health")}


@pytest.fixture(scope="module")
def app():
    # The protobuf modules are generated in the Docker build and are not in git.
    names = ["campaign_pb2", "analytics_pb2", "competitor_pb2", "campaign_pb2_grpc", "analytics_pb2_grpc"]
    package = ModuleType("app.grpc_client")
    package.__path__ = []
    stubs = {"app.grpc_client": package}
    for name in names:
        stubs[f"app.grpc_client.{name}"] = mock.MagicMock()
        setattr(package, name, stubs[f"app.grpc_client.{name}"])
    with mock.patch.dict(sys.modules, stubs):
        from app.main import create_app

        yield create_app()


@pytest.fixture(scope="module")
def engine(postgres):
    engine = create_engine(postgres)
    yield engine
    engine.dispose()


@pytest.fixture
def client(app, engine):
    session = sessionmaker(bind=engine)

    def database():
        db = session()
        try:
            yield db
        finally:
            db.close()

    app.dependency_overrides[get_db] = database
    with TestClient(app, raise_server_exceptions=False) as client:
        yield client
    app.dependency_overrides.clear()


def routes(app):
    return {
        (method.upper(), path)
        for path, operations in app.openapi()["paths"].items()
        for method in operations
    }


def bearer(user_id):
    claims = {"user_id": str(user_id), "role": "admin", "exp": int(time.time()) + 600}
    return {"Authorization": "Bearer " + jwt.encode(claims, settings.JWT_SECRET, algorithm="HS256")}


def new_user(connection, name):
    user = uuid.uuid4()
    connection.execute(
        text("INSERT INTO users (id, email, password_hash, full_name, role) VALUES (:id, :email, :hash, :name, 'admin')"),
        {"id": str(user), "email": f"{name}@example.test", "hash": uuid.uuid4().hex, "name": name},
    )
    return user


@pytest.fixture
def tenant(engine):
    def create(name):
        marker = f"{name}-{uuid.uuid4().hex[:8]}"
        organization, competitor = uuid.uuid4(), uuid.uuid4()
        with engine.begin() as connection:
            user = new_user(connection, marker)
            connection.execute(
                text("INSERT INTO organizations (id, name, slug) VALUES (:id, :name, :name)"),
                {"id": str(organization), "name": marker},
            )
            connection.execute(
                text("INSERT INTO organization_members (organization_id, user_id, role) VALUES (:org, :user, 'owner')"),
                {"org": str(organization), "user": str(user)},
            )
            values = {"id": str(competitor), "name": marker, "domain": marker + ".example"}
            columns, holders = "id, competitor_name, domain, last_analyzed", ":id, :name, :domain, NOW()"
            # Without the column, before migration 017, the rows have no owner at all.
            if connection.execute(
                text("SELECT 1 FROM information_schema.columns WHERE table_name = 'competitors' AND column_name = 'organization_id'")
            ).scalar():
                values["org"] = str(organization)
                columns, holders = columns + ", organization_id", holders + ", :org"
            connection.execute(text(f"INSERT INTO competitors ({columns}) VALUES ({holders})"), values)
        return SimpleNamespace(marker=marker, organization=organization, competitor=competitor, headers=bearer(user))

    return create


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
