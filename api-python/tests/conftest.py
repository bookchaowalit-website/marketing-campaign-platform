"""A throwaway PostgreSQL server with the migrations of the Go API, which own the schema."""
import glob
import os
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
import uuid
from pathlib import Path
from types import ModuleType, SimpleNamespace
from unittest import mock

import jwt
import psycopg2
import pytest
from fastapi.testclient import TestClient
from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker

os.environ["JWT_SECRET"] = secrets.token_hex(32)  # before any test module imports the settings

MIGRATIONS = Path(__file__).resolve().parents[2] / "api-go" / "migrations"


def _binaries():
    found = shutil.which("initdb")
    candidates = [os.environ.get("TEST_POSTGRES_BIN"), found and os.path.dirname(found)]
    candidates += sorted(glob.glob("/usr/lib/postgresql/*/bin"), reverse=True)
    for directory in filter(None, candidates):
        if os.path.exists(os.path.join(directory, "initdb")):
            return directory
    message = "no PostgreSQL server binaries (set TEST_POSTGRES_BIN to the directory with initdb)"
    if os.environ.get("CI"):
        pytest.fail(message)  # a silent skip in CI would look like a pass
    pytest.skip(message)


@pytest.fixture(scope="session")
def postgres():
    """URL of a server that listens on a private socket only."""
    binaries = _binaries()
    directory = tempfile.mkdtemp(prefix="pg")  # socket paths are limited to about 100 bytes
    data = os.path.join(directory, "data")

    def run(name, *args):
        with open(os.path.join(directory, "output"), "w+") as output:
            if subprocess.run([os.path.join(binaries, name), *args], stdout=output, stderr=output).returncode:
                output.seek(0)
                pytest.fail(f"{name}: {output.read()}")

    try:
        run("initdb", "-D", data, "-U", "postgres", "-A", "trust", "-E", "UTF8", "--no-sync")
        options = f"-k {directory} -c listen_addresses='' -c fsync=off"
        run("pg_ctl", "-D", data, "-w", "-l", os.path.join(directory, "log"), "-o", options, "start")
        try:
            connection = psycopg2.connect(host=directory, user="postgres", dbname="postgres")
            with connection, connection.cursor() as cursor:
                cursor.execute("SELECT 1 FROM pg_available_extensions WHERE name = 'uuid-ossp'")
                bundled = cursor.fetchone()
                if not bundled:  # a PostgreSQL without the contrib modules
                    cursor.execute("CREATE FUNCTION uuid_generate_v4() RETURNS uuid LANGUAGE sql AS 'SELECT gen_random_uuid()'")
                for migration in sorted(MIGRATIONS.glob("*.up.sql")):
                    statements = migration.read_text()
                    if not bundled:
                        statements = re.sub(r'CREATE EXTENSION IF NOT EXISTS "uuid-ossp";', "", statements)
                    cursor.execute(statements)
            connection.close()
            yield f"postgresql+psycopg2://postgres@/postgres?host={directory}"
        finally:
            run("pg_ctl", "-D", data, "-m", "immediate", "-w", "stop")
    finally:
        shutil.rmtree(directory, ignore_errors=True)


@pytest.fixture(scope="session")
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


@pytest.fixture(scope="session")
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

    from app.core.database import get_db

    app.dependency_overrides[get_db] = database
    with TestClient(app, raise_server_exceptions=False) as client:
        yield client
    app.dependency_overrides.clear()


def bearer(user_id):
    from app.core.config import settings  # after JWT_SECRET is set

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
