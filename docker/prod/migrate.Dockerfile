# One-shot migration job. Build context: the repository root.
FROM postgres:16-alpine@sha256:e7642ac3e515e24afb33f63eb6a21f3326e4c0ae6110129f5ef206ee48502c93
COPY api-go/migrations /migrations
COPY docker/scripts/migrate.sh /usr/local/bin/migrate.sh
USER postgres
ENTRYPOINT ["/bin/sh", "/usr/local/bin/migrate.sh"]
