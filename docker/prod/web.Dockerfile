# Next.js web. Build context: the repository root, for packages/shared.
FROM node:22-alpine@sha256:83d923b3c7447fd998cbada9d918d67f64efc7375a104f4ce681f0e8cd496400 AS builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY packages/shared /src/packages/shared
COPY web/ ./
ARG NEXT_PUBLIC_API_GO_URL
ARG NEXT_PUBLIC_API_PYTHON_URL
ENV NEXT_TELEMETRY_DISABLED=1
RUN npm run build

FROM node:22-alpine@sha256:83d923b3c7447fd998cbada9d918d67f64efc7375a104f4ce681f0e8cd496400
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3000 HOSTNAME=0.0.0.0
COPY --from=builder --chown=node:node /src/web/.next/standalone ./
COPY --from=builder --chown=node:node /src/web/.next/static ./.next/static
COPY --from=builder --chown=node:node /src/web/public ./public
USER node
EXPOSE 3000
CMD ["node", "server.js"]
