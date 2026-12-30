#!/usr/bin/env bash
# Generate app/grpc_client from packages/grpc-protos/marketing.proto. The API imports it when it
# starts, and it is not in git. Works from any folder; PYTHON picks the interpreter with grpcio-tools.
set -euo pipefail

api=$(cd "$(dirname "$0")/.." && pwd)
protos="$api/../packages/grpc-protos"
output="$api/app/grpc_client"

mkdir -p "$output"
"${PYTHON:-python3}" -m grpc_tools.protoc -I"$protos" --python_out="$output" --grpc_python_out="$output" "$protos/marketing.proto"

# protoc writes "import marketing_pb2", which only works for a module at the top level.
sed -i.bak 's/^import marketing_pb2 /from app.grpc_client import marketing_pb2 /' "$output/marketing_pb2_grpc.py"
rm -f "$output/marketing_pb2_grpc.py.bak"

# One proto file holds every service, while the API imports one module per area.
: >"$output/__init__.py"
for area in campaign analytics competitor; do
  echo "from app.grpc_client.marketing_pb2 import *  # noqa: F401,F403" >"$output/${area}_pb2.py"
  echo "from app.grpc_client.marketing_pb2_grpc import *  # noqa: F401,F403" >"$output/${area}_pb2_grpc.py"
done
echo "generated $output"
