"""A throwaway PostgreSQL server with the migrations of the Go API, which own the schema."""
import glob
import os
import re
import secrets
import shutil
import subprocess
import tempfile
from pathlib import Path

import psycopg2
import pytest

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
