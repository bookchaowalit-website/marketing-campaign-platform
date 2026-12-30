# Python API. Build context: the repository root, for the shared protobuf file.
FROM python:3.11-slim@sha256:460ebf263e489b10d56154d7e3f4380623a3dbbb28c1c71d49a0a9766864801d AS builder
WORKDIR /src/api-python
RUN python -m venv /venv
COPY api-python/requirements.txt ./
RUN /venv/bin/pip install --no-cache-dir -r requirements.txt
COPY packages/grpc-protos/marketing.proto /src/packages/grpc-protos/
COPY api-python/scripts ./scripts
COPY api-python/app ./app
RUN PYTHON=/venv/bin/python bash scripts/generate_grpc.sh

FROM python:3.11-slim@sha256:460ebf263e489b10d56154d7e3f4380623a3dbbb28c1c71d49a0a9766864801d
WORKDIR /app
RUN useradd --no-create-home --uid 10001 app
COPY --from=builder /venv /venv
COPY --from=builder /src/api-python/app ./app
ENV PATH=/venv/bin:$PATH PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1
USER 10001
EXPOSE 8081
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8081"]
